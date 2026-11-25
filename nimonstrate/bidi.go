package nimonstrate

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gobwas/ws"
	"github.com/gobwas/ws/wsutil"
	"github.com/nimling/nimbody/cli"
)

type bidiMessage struct {
	Type    string          `json:"type"`
	ID      int64           `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   string          `json:"error,omitempty"`
	Message string          `json:"message,omitempty"`
}

type bidiCommand struct {
	ID     int64  `json:"id"`
	Method string `json:"method"`
	Params any    `json:"params"`
}

type bidiError struct {
	Code    string
	Message string
}

func (e *bidiError) Error() string {
	return e.Code + ": " + e.Message
}

type bidi struct {
	conn    net.Conn
	recv    func() ([]byte, error)
	emit    func(raw []byte) error
	write   sync.Mutex
	mu      sync.Mutex
	next    int64
	pending map[int64]chan bidiMessage
	handler func(method string, params json.RawMessage)
	relays  map[net.Conn]*sync.Mutex
	shared  net.Listener
	closed  chan struct{}
	once    sync.Once
}

const bidiEndPatience = 3 * time.Second

type bidiEmpty struct{}

type bidiPrompt struct {
	Default string `json:"default"`
}

type bidiMatch struct {
	UnhandledPromptBehavior bidiPrompt `json:"unhandledPromptBehavior"`
}

type bidiCapabilities struct {
	AlwaysMatch bidiMatch `json:"alwaysMatch"`
}

type bidiSessionNew struct {
	Capabilities bidiCapabilities `json:"capabilities"`
}

func bidiRelayPath(wsURL string) (string, error) {
	dir, err := runDir()
	if err != nil {
		return "", err
	}
	port := "0"
	if parsed, err := url.Parse(wsURL); err == nil && parsed.Port() != "" {
		port = parsed.Port()
	}
	return filepath.Join(dir, "bidi-"+port+".sock"), nil
}

func lineTransport(conn net.Conn) (func() ([]byte, error), func(raw []byte) error) {
	reader := bufio.NewReaderSize(conn, 1<<20)
	recv := func() ([]byte, error) {
		return reader.ReadBytes('\n')
	}
	emit := func(raw []byte) error {
		_, err := conn.Write(append(raw, '\n'))
		return err
	}
	return recv, emit
}

func dialBidi(ctx context.Context, wsURL string) (*bidi, error) {
	relay, err := bidiRelayPath(wsURL)
	if err != nil {
		return nil, err
	}
	if conn, err := net.DialTimeout("unix", relay, time.Second); err == nil {
		connection := &bidi{conn: conn, pending: map[int64]chan bidiMessage{}, closed: make(chan struct{})}
		connection.recv, connection.emit = lineTransport(conn)
		go connection.read()
		return connection, nil
	}
	dialer := ws.Dialer{Timeout: 10 * time.Second}
	conn, _, _, err := dialer.Dial(ctx, strings.TrimRight(wsURL, "/")+"/session")
	if err != nil {
		return nil, &cli.Error{Code: cli.ExitFailure, Message: "could not reach the browser", Cause: err}
	}
	connection := &bidi{conn: conn, pending: map[int64]chan bidiMessage{}, relays: map[net.Conn]*sync.Mutex{}, closed: make(chan struct{})}
	connection.recv = func() ([]byte, error) {
		raw, _, err := wsutil.ReadServerData(conn)
		return raw, err
	}
	connection.emit = func(raw []byte) error {
		return wsutil.WriteClientMessage(conn, ws.OpText, raw)
	}
	go connection.read()
	if err := connection.send("session.new", bidiSessionNew{Capabilities: bidiCapabilities{AlwaysMatch: bidiMatch{UnhandledPromptBehavior: bidiPrompt{Default: "ignore"}}}}, nil); err != nil {
		connection.shut()
		var refused *bidiError
		if errors.As(err, &refused) && refused.Code == "session not created" {
			return nil, cli.Refused("the browser at "+wsURL+" has a remote port and already serves an automation session that nimon did not start, and it takes one at a time", "Close the other automation client, or quit and start the browser again to clear a session left behind, then run this again.")
		}
		return nil, &cli.Error{Code: cli.ExitFailure, Message: "could not start a session in the browser", Cause: err}
	}
	return connection, nil
}

func (b *bidi) share(wsURL string) error {
	relay, err := bidiRelayPath(wsURL)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(relay), 0o700); err != nil {
		return err
	}
	_ = os.Remove(relay)
	listener, err := net.Listen("unix", relay)
	if err != nil {
		return err
	}
	b.mu.Lock()
	b.shared = listener
	b.mu.Unlock()
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go b.relay(conn)
		}
	}()
	return nil
}

func (b *bidi) relay(conn net.Conn) {
	lock := &sync.Mutex{}
	b.mu.Lock()
	b.relays[conn] = lock
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		delete(b.relays, conn)
		b.mu.Unlock()
		_ = conn.Close()
	}()
	recv, emit := lineTransport(conn)
	for {
		raw, err := recv()
		if err != nil {
			return
		}
		var command bidiMessage
		if json.Unmarshal(raw, &command) != nil {
			continue
		}
		go func() {
			reply, err := b.exchange(command.Method, command.Params)
			if err != nil {
				reply = bidiMessage{Type: "error", Error: "unknown error", Message: err.Error()}
			}
			reply.ID = command.ID
			answer, err := json.Marshal(reply)
			if err != nil {
				return
			}
			lock.Lock()
			_ = emit(answer)
			lock.Unlock()
		}()
	}
}

func (b *bidi) read() {
	defer b.shut()
	for {
		raw, err := b.recv()
		if err != nil {
			return
		}
		var message bidiMessage
		if json.Unmarshal(raw, &message) != nil {
			continue
		}
		if message.Type == "event" {
			b.mu.Lock()
			handler := b.handler
			relays := make(map[net.Conn]*sync.Mutex, len(b.relays))
			for conn, lock := range b.relays {
				relays[conn] = lock
			}
			b.mu.Unlock()
			line := append(append([]byte{}, raw...), '\n')
			for conn, lock := range relays {
				go func() {
					lock.Lock()
					_, _ = conn.Write(line)
					lock.Unlock()
				}()
			}
			if handler != nil {
				handler(message.Method, message.Params)
			}
			continue
		}
		b.mu.Lock()
		waiting, found := b.pending[message.ID]
		delete(b.pending, message.ID)
		b.mu.Unlock()
		if found {
			waiting <- message
		}
	}
}

func (b *bidi) shut() {
	b.once.Do(func() {
		close(b.closed)
		_ = b.conn.Close()
		b.mu.Lock()
		shared := b.shared
		relays := b.relays
		b.relays = nil
		b.mu.Unlock()
		if shared != nil {
			_ = shared.Close()
			_ = os.Remove(shared.Addr().String())
		}
		for conn := range relays {
			_ = conn.Close()
		}
	})
}

func (b *bidi) close() {
	b.mu.Lock()
	own := b.relays != nil
	b.mu.Unlock()
	if own {
		ended := make(chan struct{})
		go func() {
			_ = b.send("session.end", nil, nil)
			close(ended)
		}()
		select {
		case <-ended:
		case <-time.After(bidiEndPatience):
		}
	}
	b.shut()
}

func (b *bidi) dependents() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.relays)
}

func (b *bidi) listen(handler func(method string, params json.RawMessage)) {
	b.mu.Lock()
	b.handler = handler
	b.mu.Unlock()
}

func (b *bidi) exchange(method string, params any) (bidiMessage, error) {
	if params == nil {
		params = bidiEmpty{}
	}
	if raw, ok := params.(json.RawMessage); ok && len(raw) == 0 {
		params = bidiEmpty{}
	}
	b.mu.Lock()
	b.next++
	id := b.next
	waiting := make(chan bidiMessage, 1)
	b.pending[id] = waiting
	b.mu.Unlock()
	forget := func() {
		b.mu.Lock()
		delete(b.pending, id)
		b.mu.Unlock()
	}
	raw, err := json.Marshal(bidiCommand{ID: id, Method: method, Params: params})
	if err != nil {
		forget()
		return bidiMessage{}, err
	}
	b.write.Lock()
	err = b.emit(raw)
	b.write.Unlock()
	if err != nil {
		forget()
		return bidiMessage{}, err
	}
	select {
	case message := <-waiting:
		return message, nil
	case <-b.closed:
		return bidiMessage{}, errors.New("the browser closed the connection")
	case <-time.After(90 * time.Second):
		forget()
		return bidiMessage{}, errors.New(method + " got no answer from the browser in 90s")
	}
}

func (b *bidi) send(method string, params any, result any) error {
	message, err := b.exchange(method, params)
	if err != nil {
		return err
	}
	if message.Type == "error" {
		return &bidiError{Code: message.Error, Message: message.Message}
	}
	if result == nil || len(message.Result) == 0 {
		return nil
	}
	return json.Unmarshal(message.Result, result)
}
