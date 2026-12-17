package nimonstrate

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestTicksAreMillisecondsOrClockStrings(t *testing.T) {
	for given, want := range map[string]int64{`500`: 500, `"01:30"`: 90000, `"01:00:00"`: 3600000, `"10"`: 10000} {
		got, err := parseTicks(json.RawMessage(given))
		if err != nil || got != want {
			t.Fatalf("%s gave %d, %v, want %d", given, got, err, want)
		}
	}
	for _, bad := range []string{`"1:2:3:4"`, `"90:00"`, `"abc"`} {
		if _, err := parseTicks(json.RawMessage(bad)); err == nil {
			t.Fatalf("%s was taken", bad)
		}
	}
}

func TestATimeIsMillisecondsOrADate(t *testing.T) {
	for given, want := range map[string]int64{`1700000000000`: 1700000000000, `"2024-02-02T08:00:00Z"`: 1706860800000, `"2024-02-02"`: 1706832000000, `"1706860800000"`: 1706860800000} {
		got, err := parseTime(json.RawMessage(given))
		if err != nil || got != want {
			t.Fatalf("%s gave %d, %v, want %d", given, got, err, want)
		}
	}
	if _, err := parseTime(json.RawMessage(`"yesterday-ish"`)); err == nil || !strings.Contains(said(err), "Invalid date") {
		t.Fatalf("got %v", err)
	}
}

func TestTheClockIsInstalledOnceAndEveryCallIsLoggedForTheNextPage(t *testing.T) {
	tape := &tapeDriver{}
	s := &Session{driver: tape, browser: "chromium"}
	if _, err := s.clock(clockRequest{Action: "install", Value: json.RawMessage(`1706860800000`)}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.clock(clockRequest{Action: "fastForward", Value: json.RawMessage(`"00:30"`)}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.clock(clockRequest{Action: "pauseAt", Value: json.RawMessage(`"2024-02-02T10:00:00Z"`)}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.clock(clockRequest{Action: "resume"}); err != nil {
		t.Fatal(err)
	}
	installs := 0
	for _, script := range tape.scripts {
		if strings.Contains(script, "globalThis.__pwClock = (module.exports.inject())(globalThis, \"chromium\")") {
			installs++
		}
	}
	if installs != 1 || len(tape.scripts) != 5 {
		t.Fatalf("one install script and a log line each, got %d installs in %d scripts", installs, len(tape.scripts))
	}
	for _, want := range []string{"controller.install(1706860800000)", "controller.fastForward(30000)", "controller.pauseAt(1706868000000)", "controller.resume()"} {
		found := false
		for _, run := range tape.evaluated {
			found = found || strings.HasSuffix(run, want)
		}
		if !found {
			t.Fatalf("%s was not run in the page", want)
		}
	}
	if !strings.Contains(strings.Join(tape.scripts, "\n"), "controller.log('fastForward', ") {
		t.Fatal("the call is not logged for the pages that follow")
	}
	if _, err := s.clock(clockRequest{Action: "uninstall"}); err != nil || len(tape.removed) != 5 || len(s.clockScripts) != 0 {
		t.Fatalf("uninstall removes every script, got %v, %v", tape.removed, err)
	}
	if _, err := s.clock(clockRequest{Action: "tickle"}); err == nil {
		t.Fatal("an unknown action was taken")
	}
}

func TestTheClockSourceCarriesPlaywrightsController(t *testing.T) {
	for _, want := range []string{"fastForward", "runFor", "pauseAt", "setFixedTime", "setSystemTime", "inject"} {
		if !strings.Contains(clockSource, want) {
			t.Fatalf("clock.js lacks %s", want)
		}
	}
}
