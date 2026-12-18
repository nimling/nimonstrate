package nimonstrate

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/nimling/nimbody/v2/cli"
)

type Envelope struct {
	Command string          `json:"command"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

type Reply struct {
	OK      bool            `json:"ok"`
	Error   string          `json:"error,omitempty"`
	Code    int             `json:"code,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

var sessionFlag string

func sessionName() string {
	if sessionFlag != "" {
		return sessionFlag
	}
	root := ProjectRoot()
	if root == "" {
		root, _ = os.Getwd()
	}
	return filepath.Base(root) + "-" + shortHash(root)
}

func runDir() (string, error) {
	dir, err := settings.Home()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "run"), nil
}

func pruneRunLogs(dir string) {
	days, err := strconv.Atoi(Setting("NIMON_HISTORY_DAYS"))
	if err != nil || days <= 0 {
		return
	}
	cutoff := time.Now().AddDate(0, 0, -days)
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		info, err := entry.Info()
		if err == nil && !entry.IsDir() && strings.HasSuffix(entry.Name(), ".log") && info.ModTime().Before(cutoff) {
			_ = os.Remove(filepath.Join(dir, entry.Name()))
		}
	}
}

func socketPath(session string) (string, error) {
	dir, err := runDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, session+".sock"), nil
}

func alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return process.Signal(syscall.Signal(0)) == nil
}

type ipcServer struct {
	listener net.Listener
	handle   func(Envelope) Reply
	mu       sync.Mutex
	closed   bool
	last     time.Time
}

func listenIPC(path string, handle func(Envelope) Reply) (*ipcServer, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if _, statErr := os.Stat(path); statErr == nil {
		if conn, dialErr := net.DialTimeout("unix", path, 300*time.Millisecond); dialErr == nil {
			_ = conn.Close()
			return nil, cli.Refused("a session is already open on "+path, "")
		}
		_ = os.Remove(path)
	}

	listener, err := net.Listen("unix", path)
	if err != nil {
		return nil, &cli.Error{Code: cli.ExitFailure, Message: "could not open " + path, Cause: err}
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = listener.Close()
		return nil, err
	}

	server := &ipcServer{listener: listener, handle: handle, last: time.Now()}
	go server.accept()
	return server, nil
}

func (s *ipcServer) accept() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			s.mu.Lock()
			closed := s.closed
			s.mu.Unlock()
			if closed {
				return
			}
			continue
		}
		go s.serve(conn)
	}
}

func (s *ipcServer) serve(conn net.Conn) {
	defer conn.Close()
	s.mu.Lock()
	s.last = time.Now()
	s.mu.Unlock()

	reader := bufio.NewReaderSize(conn, 1<<20)
	line, err := reader.ReadBytes('\n')
	if err != nil {
		return
	}

	var envelope Envelope
	if err := json.Unmarshal(line, &envelope); err != nil {
		_ = json.NewEncoder(conn).Encode(Reply{Error: "unreadable request", Code: cli.ExitRejected})
		return
	}
	_ = json.NewEncoder(conn).Encode(s.handle(envelope))
}

func (s *ipcServer) idle() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Since(s.last)
}

func (s *ipcServer) close() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	_ = s.listener.Close()
	_ = os.Remove(s.listener.Addr().String())
}

func call(command string, payload any, result any) error {
	return callOn(sessionName(), command, payload, result)
}

func callOn(session string, command string, payload any, result any) error {
	path, err := socketPath(session)
	if err != nil {
		return err
	}
	conn, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		return cli.Refused("no browser session is open here, run nimon open [route]", "")
	}
	defer conn.Close()

	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	line, err := json.Marshal(Envelope{Command: command, Payload: raw})
	if err != nil {
		return err
	}
	if _, err := conn.Write(append(line, '\n')); err != nil {
		return err
	}

	var reply Reply
	if err := json.NewDecoder(bufio.NewReaderSize(conn, 1<<20)).Decode(&reply); err != nil {
		return &cli.Error{Code: cli.ExitFailure, Message: "the session closed while answering " + command, Cause: err}
	}
	if !reply.OK {
		code := reply.Code
		if code == 0 {
			code = cli.ExitFailure
		}
		return &cli.Error{Code: code, Message: reply.Error}
	}
	if result != nil && len(reply.Payload) > 0 {
		return json.Unmarshal(reply.Payload, result)
	}
	return nil
}

func replyError(err error) Reply {
	return Reply{Error: err.Error(), Code: cli.ExitCode(err)}
}

func replyValue(value any) Reply {
	raw, err := json.Marshal(value)
	if err != nil {
		return replyError(err)
	}
	return Reply{OK: true, Payload: raw}
}

func splitKeys(text string) []string {
	var keys []string
	for _, part := range strings.Split(text, "+") {
		if part = strings.TrimSpace(part); part != "" {
			keys = append(keys, part)
		}
	}
	return keys
}
