package nimonstrate

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/nimling/nimbody/v2/cli"
)

func TestSchedule(t *testing.T) {
	routes := []string{"/", "/a", "/b", "/c", "/d", "/e", "/f"}
	var running, peak atomic.Int32
	var mu sync.Mutex
	runs := map[string]int{}
	heals := 0
	run := func(slot int, route string) error {
		now := running.Add(1)
		defer running.Add(-1)
		for {
			old := peak.Load()
			if now <= old || peak.CompareAndSwap(old, now) {
				break
			}
		}
		mu.Lock()
		runs[route]++
		count := runs[route]
		mu.Unlock()
		if route == "/b" && count == 1 {
			return errors.New("lost")
		}
		if route == "/d" {
			return errors.New("broken page")
		}
		return nil
	}
	heal := func(slot int) error {
		mu.Lock()
		heals++
		mu.Unlock()
		return nil
	}
	results, fatal := schedule(context.Background(), routes, 3, run, heal)
	if fatal != nil {
		t.Fatal(fatal)
	}
	if peak.Load() > 3 {
		t.Fatalf("%d pages ran at once, want at most 3", peak.Load())
	}
	for index, result := range results {
		if result.Route != routes[index] {
			t.Fatalf("result %d is %s, want %s", index, result.Route, routes[index])
		}
		switch result.Route {
		case "/b":
			if result.Error != "" || result.Attempts != 2 {
				t.Fatalf("/b was not retried after the heal: %+v", result)
			}
		case "/d":
			if result.Error != "broken page" || result.Attempts != 2 {
				t.Fatalf("/d does not carry its failure: %+v", result)
			}
		default:
			if result.Error != "" || result.Attempts != 1 || runs[result.Route] != 1 {
				t.Fatalf("%s ran %d times: %+v", result.Route, runs[result.Route], result)
			}
		}
	}
	if heals != 2 {
		t.Fatalf("%d heals, want one per failed attempt: 2", heals)
	}
	err := stageError(results, nil)
	if err == nil || !strings.Contains(err.Error(), "1 of 7 pages failed: /d (broken page)") {
		t.Fatalf("the stage error does not name the failed page: %v", err)
	}
}

func TestScheduleLostSource(t *testing.T) {
	routes := []string{"/", "/a", "/b", "/c"}
	run := func(slot int, route string) error {
		if route == "/a" {
			return errors.New("no browser session is open here")
		}
		return nil
	}
	heal := func(slot int) error { return errors.New("the browser session t was lost and could not be reopened") }
	results, fatal := schedule(context.Background(), routes, 1, run, heal)
	if fatal == nil {
		t.Fatal("a source that cannot be reopened is not fatal")
	}
	if results[0].Error != "" || results[2].Error != "not run" || results[3].Error != "not run" {
		t.Fatalf("the pages after the loss are not marked: %+v", results)
	}
	err := stageError(results, fatal)
	if err == nil || !strings.Contains(err.Error(), "could not be reopened") || !strings.Contains(err.Error(), "3 of 4 pages not done") {
		t.Fatalf("the run does not fail with the loss: %v", err)
	}
}

func TestScheduleSignedOut(t *testing.T) {
	routes := []string{"/", "/a", "/b", "/c"}
	heals := 0
	run := func(slot int, route string) error {
		if route == "/a" {
			return cli.Unauthenticated("https://app.test/a redirected to https://auth.test/login, off the site: the browser is not signed in", "")
		}
		return nil
	}
	heal := func(slot int) error { heals++; return nil }
	results, fatal := schedule(context.Background(), routes, 1, run, heal)
	if fatal == nil || heals != 0 || results[1].Attempts != 1 {
		t.Fatalf("a signed out page is retried instead of stopping the run: fatal %v, heals %d, %+v", fatal, heals, results[1])
	}
	if results[2].Error != "not run" || results[3].Error != "not run" {
		t.Fatalf("pages after the sign out still ran: %+v", results)
	}
	err := stageError(results, fatal)
	if cli.ExitCode(err) != cli.ExitUnauthenticated || !strings.Contains(err.Error(), "https://app.test/a") {
		t.Fatalf("the run does not exit %d naming the page: %d %v", cli.ExitUnauthenticated, cli.ExitCode(err), err)
	}
}
