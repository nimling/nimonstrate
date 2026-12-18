package nimonstrate

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"

	"github.com/nimling/nimbody/v2/cli"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

const defaultParallel = 3

type pageRun struct {
	Route    string `json:"route"`
	Attempts int    `json:"attempts"`
	Error    string `json:"error,omitempty"`
}

func schedule(ctx context.Context, routes []string, workers int, run func(slot int, route string) error, heal func(slot int) error) ([]pageRun, error) {
	if workers < 1 {
		workers = 1
	}
	if workers > len(routes) {
		workers = len(routes)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make([]pageRun, len(routes))
	for index, route := range routes {
		results[index] = pageRun{Route: route, Error: "not run"}
	}
	jobs := make(chan int)
	var fatal error
	var once sync.Once
	var wait sync.WaitGroup
	for slot := 0; slot < workers; slot++ {
		wait.Add(1)
		go func(slot int) {
			defer wait.Done()
			for index := range jobs {
				if ctx.Err() != nil {
					continue
				}
				result := pageRun{Route: routes[index]}
				for {
					result.Attempts++
					err := run(slot, routes[index])
					if err == nil {
						result.Error = ""
						break
					}
					result.Error = err.Error()
					if cli.ExitCode(err) == cli.ExitUnauthenticated {
						once.Do(func() { fatal = err; cancel() })
						break
					}
					if result.Attempts >= 2 || ctx.Err() != nil {
						break
					}
					if healErr := heal(slot); healErr != nil {
						once.Do(func() { fatal = healErr; cancel() })
						break
					}
				}
				results[index] = result
			}
		}(slot)
	}
feed:
	for index := range routes {
		if ctx.Err() != nil {
			break
		}
		select {
		case jobs <- index:
		case <-ctx.Done():
			break feed
		}
	}
	close(jobs)
	wait.Wait()
	return results, fatal
}

func childFlags(cmd *cobra.Command) []string {
	skip := map[string]bool{"depth": true, "max": true, "parallel": true, "repo": true, "stored": true, "session": true, "json": true, "no-banner": true, "no-color": true, "worker": true}
	var out []string
	cmd.Flags().Visit(func(flag *pflag.Flag) {
		if skip[flag.Name] {
			return
		}
		if values, ok := flag.Value.(pflag.SliceValue); ok {
			for _, value := range values.GetSlice() {
				out = append(out, "--"+flag.Name+"="+value)
			}
			return
		}
		out = append(out, "--"+flag.Name+"="+flag.Value.String())
	})
	return out
}

func stage(cmd *cobra.Command, kind string, urls []string, parallel int) ([]pageRun, error) {
	main, registeredMain := registered(sessionName())
	if parallel > 1 && (!registeredMain || main.Attached) {
		cmd.PrintErrln(style.Warn("the session " + sessionName() + " is not one nimon launched, so its browser takes no extra tabs; testing one page at a time"))
		parallel = 1
	}
	if parallel > len(urls) {
		parallel = len(urls)
	}
	slots := []string{sessionName()}
	tabArgs := func(name string) []string {
		args := []string{"open", "--session", name, "--tab-of", sessionName(), "--viewport", strconv.Itoa(main.Width) + "x" + strconv.Itoa(main.Height), "--headless=" + strconv.FormatBool(main.Headless), "--owner", strconv.Itoa(os.Getpid())}
		if !main.ScaleDefault {
			args = append(args, "--scale", strconv.FormatFloat(main.Scale, 'f', -1, 64))
		}
		return args
	}
	defer func() {
		for _, name := range slots[1:] {
			_, _ = runOwn("close", "--session", name)
		}
	}()
	for slot := 1; slot < parallel; slot++ {
		name := sessionName() + "-tab" + strconv.Itoa(slot)
		if text, err := runOwn(tabArgs(name)...); err != nil {
			cmd.PrintErrln(style.Warn("could not open tab " + name + ": " + text))
			break
		}
		slots = append(slots, name)
	}
	executable, err := cli.Executable()
	if err != nil {
		return nil, err
	}
	passed := childFlags(cmd)
	var printing sync.Mutex
	var healing sync.Mutex
	run := func(slot int, target string) error {
		argv := append([]string{kind, "page", target, "--worker", "--session", slots[slot], "--no-banner", "--no-color"}, passed...)
		child := exec.CommandContext(cmd.Context(), executable, argv...)
		child.Dir = workDir()
		child.Env = os.Environ()
		raw, err := child.CombinedOutput()
		text := strings.TrimSpace(string(raw))
		printing.Lock()
		if text != "" {
			cmd.Println(text)
		}
		printing.Unlock()
		if err != nil {
			lines := strings.Split(text, "\n")
			code := cli.ExitFailure
			if child.ProcessState != nil && child.ProcessState.ExitCode() == cli.ExitUnauthenticated {
				code = cli.ExitUnauthenticated
			}
			return &cli.Error{Code: code, Message: strings.TrimSpace(lines[len(lines)-1])}
		}
		return nil
	}
	heal := func(slot int) error {
		healing.Lock()
		defer healing.Unlock()
		if _, err := runOwn("status", "--session", slots[slot]); err == nil {
			return nil
		}
		printing.Lock()
		cmd.PrintErrln(style.Warn("the session " + slots[slot] + " was lost, reopening it on profile " + main.Profile))
		printing.Unlock()
		if slot == 0 {
			return reopen(main)
		}
		if text, err := runOwn(tabArgs(slots[slot])...); err != nil {
			return &cli.Error{Code: cli.ExitFailure, Message: "the tab " + slots[slot] + " was lost and could not be reopened: " + text}
		}
		return nil
	}
	return schedule(cmd.Context(), urls, len(slots), run, heal)
}

func stageError(results []pageRun, fatal error) error {
	var failed []string
	for _, result := range results {
		if result.Error != "" {
			failed = append(failed, result.Route+" ("+result.Error+")")
		}
	}
	if fatal != nil {
		code := cli.ExitFailure
		if cli.ExitCode(fatal) == cli.ExitUnauthenticated {
			code = cli.ExitUnauthenticated
		}
		return &cli.Error{Code: code, Message: fatal.Error() + "; " + strconv.Itoa(len(failed)) + " of " + strconv.Itoa(len(results)) + " pages not done: " + strings.Join(failed, ", ")}
	}
	if len(failed) > 0 {
		return &cli.Error{Code: cli.ExitFailure, Message: strconv.Itoa(len(failed)) + " of " + strconv.Itoa(len(results)) + " pages failed: " + strings.Join(failed, ", ")}
	}
	return nil
}
