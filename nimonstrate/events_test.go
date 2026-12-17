package nimonstrate

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"
)

type heard struct {
	mu       sync.Mutex
	messages []channelMessage
}

func (h *heard) write(message channelMessage) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.messages = append(h.messages, message)
	return nil
}

func (h *heard) named(name string) []channelMessage {
	h.mu.Lock()
	defer h.mu.Unlock()
	var found []channelMessage
	for _, message := range h.messages {
		if message.Method == name {
			found = append(found, message)
		}
	}
	return found
}

func listening() (*Session, *tapeDriver, *heard) {
	tape := &tapeDriver{}
	ear := &heard{}
	return &Session{driver: tape, channel: &channel{sockets: map[int]func(channelMessage) error{1: ear.write}}}, tape, ear
}

func TestAPageEventIsPushedOverTheChannelAndKeptForWait(t *testing.T) {
	s, _, ear := listening()
	s.emit("popup", socketEvent{ID: "7", URL: "http://app.test/pop"})
	got := ear.named("popup")
	if len(got) != 1 || got[0].GUID != pageGUID || !strings.Contains(string(got[0].Params), `"url":"http://app.test/pop"`) {
		t.Fatalf("got %+v", got)
	}
	found, err := s.eventWait(eventWaitRequest{Name: "popup", Timeout: "200ms"})
	if err != nil || found.Name != "popup" {
		t.Fatalf("got %+v, %v", found, err)
	}
	s.markAction("click")
	if _, err := s.eventWait(eventWaitRequest{Name: "popup", Timeout: "150ms"}); err == nil || !strings.Contains(said(err), "no popup event since the last action") {
		t.Fatalf("an event before the last action is not waited for, got %v", err)
	}
	go func() {
		time.Sleep(60 * time.Millisecond)
		s.emit("popup", socketEvent{ID: "8"})
	}()
	if found, err := s.eventWait(eventWaitRequest{Name: "popup", Timeout: "2s"}); err != nil || !strings.Contains(string(found.Params), `"8"`) {
		t.Fatalf("got %+v, %v", found, err)
	}
}

func TestADialogArmedAheadAnswersTheNextOneOnce(t *testing.T) {
	s, tape, ear := listening()
	s.dialogPlan = &dialogRequest{Accept: true, Text: "yes"}
	s.dialog = "prompt: name?"
	s.onDialog(dialogEvent{Type: "prompt", Message: "name?", DefaultValue: "x"})
	if len(tape.dialogs) != 1 || !tape.dialogs[0] || tape.accepted != "yes" || s.dialogPlan != nil {
		t.Fatalf("got %v, %q", tape.dialogs, tape.accepted)
	}
	if len(ear.named("dialog")) != 1 {
		t.Fatal("the dialog is pushed to the client too")
	}
	s.onDialog(dialogEvent{Type: "alert", Message: "again"})
	if len(tape.dialogs) != 1 {
		t.Fatal("a plan answers one dialog")
	}
}

func TestUploadWithoutATargetAnswersTheNextFileChooserOrTheOpenOne(t *testing.T) {
	s, tape, ear := listening()
	if err := s.upload("", []string{"/tmp/a.txt"}, nil, ""); err != nil || s.uploadPlan == nil {
		t.Fatalf("with none open the answer waits: %v", err)
	}
	s.onChooser("11", handle{node: 11}, true)
	if len(tape.filled) != 1 || tape.filled[0][0] != "/tmp/a.txt" || s.uploadPlan != nil || tape.released != 1 {
		t.Fatalf("got %v, released %d", tape.filled, tape.released)
	}
	if len(ear.named("filechooser")) != 1 {
		t.Fatal("the chooser is pushed to the client")
	}
	s.onChooser("12", handle{node: 12}, false)
	if err := s.upload("", []string{"/tmp/b.txt"}, nil, ""); err != nil || len(tape.filled) != 2 || tape.filled[1][0] != "/tmp/b.txt" {
		t.Fatalf("an open chooser is answered now, got %v, %v", tape.filled, err)
	}
	if err := s.answerChooser("12", nil, nil); err == nil {
		t.Fatal("a chooser answered twice was taken")
	}
}

func TestAnExposedFunctionIsInstalledOnEveryPageAndAnsweredThroughTheChannel(t *testing.T) {
	s, tape, ear := listening()
	tape.driver = &exposeDriver{}
	if _, err := s.expose(exposeRequest{Name: "sum"}); err != nil {
		t.Fatal(err)
	}
	if len(tape.scripts) != 1 || !strings.Contains(tape.scripts[0], `const name = "sum"`) || !strings.Contains(tape.scripts[0], exposeBinding) || len(s.scripts) != 1 {
		t.Fatalf("got %v", tape.scripts)
	}
	s.onExpose(`{"name":"sum","id":3,"args":[1,2]}`)
	got := ear.named("expose")
	var call exposedCall
	if len(got) != 1 || json.Unmarshal(got[0].Params, &call) != nil || call.ID != 3 || len(call.Args) != 2 {
		t.Fatalf("got %+v", got)
	}
	if err := s.exposeSettle(exposeReply{ID: 3, Value: json.RawMessage(`3`)}); err != nil {
		t.Fatal(err)
	}
	last := tape.evaluated[len(tape.evaluated)-1]
	if last != `globalThis.__nimonSettle(3, "", 3)` {
		t.Fatalf("got %s", last)
	}
	if _, err := s.expose(exposeRequest{}); err == nil {
		t.Fatal("a function without a name was taken")
	}
}

type exposeDriver struct {
	driver
}

func (d *exposeDriver) expose() error {
	return nil
}

func TestInitScriptsAreKeptSoTheyCanBeCleared(t *testing.T) {
	s, tape, _ := listening()
	if _, err := s.initScript("window.a = 1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.initScript("window.b = 2"); err != nil {
		t.Fatal(err)
	}
	reply, err := ops["init-script"](s, json.RawMessage(`{"clear":true}`))
	if err != nil || len(tape.removed) != 2 || len(s.scripts) != 0 {
		t.Fatalf("got %v, %v, %v", reply, tape.removed, err)
	}
}
