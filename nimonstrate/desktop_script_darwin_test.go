//go:build darwin

package nimonstrate

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const calculatorSpec = `import { test, expect } from '@playwright/test'

test('adds two numbers in Calculator', async ({ desktop }) => {
  const calc = desktop.window('Calculator')
  await expect(calc.getByRole('button', { name: 'Equals' })).toBeEnabled()
  await calc.press('Escape')
  await calc.press('Escape')
  await calc.press('7')
  await calc.press('Shift+=')
  await calc.press('5')
  await calc.press('Enter')
  await expect(calc.getByRole('statictext', { name: '12' })).toBeVisible()
  await expect(calc.getByRole('statictext', { name: '12' })).toHaveText(/12$/)
  await expect(calc.getByRole('window', { name: 'Calculator' })).toHaveText('Calculator')
  await expect(calc.getByRole('window', { name: 'Calculator' })).not.toHaveText('Calc')
  await expect(calc.getByRole('window', { name: 'Calculator' })).toContainText('Calc')
})
`

const calculatorStory = "---\nstory: Calculator\n---\n\n# Calculator\n\n## Adds in a story\n\n1. Press the keys.\n   ```\n   desktop type Calculator 2+4=\n   desktop expect Calculator statictext:6 --visible\n   ```\n"

func TestDesktopLinesRunAsStepsOfATest(t *testing.T) {
	w := &worker{session: "desk"}
	args, _, err := w.line("desktop click Calculator button:7", &story{})
	if err != nil {
		t.Fatal(err)
	}
	command, rest, err := rootCmd.Find(args)
	if err != nil || command.Name() != "click" || command.Parent().Name() != "desktop" {
		t.Fatalf("a desktop line does not reach its command: %v %v", err, args)
	}
	if err := command.ParseFlags(rest); err != nil {
		t.Fatalf("the flags a step adds are refused by a desktop command: %v", err)
	}
}

func TestScriptAndStoryDriveACalculatorWindow(t *testing.T) {
	binary := buildBinary(t)
	browserFor(t, binary)
	if exec.Command("pgrep", "-x", "Calculator").Run() != nil {
		t.Cleanup(func() { _ = exec.Command("osascript", "-e", `tell application "Calculator" to quit`).Run() })
	}
	if out, err := exec.Command("open", "-g", "-a", "Calculator").CombinedOutput(); err != nil {
		t.Skipf("Calculator does not open: %v %s", err, out)
	}
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		if _, err := desktopExpect(desktopRequest{App: "Calculator", Target: "button:Equals", Enabled: true}); err == nil {
			break
		}
	}
	project := t.TempDir()
	if err := os.MkdirAll(filepath.Join(project, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"calc.spec.ts": calculatorSpec, "calc.nimon.md": calculatorStory} {
		if err := os.WriteFile(filepath.Join(project, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	output := t.TempDir()
	code, out := nimon(t, binary, project, nil, "tests", "run", "--reporter", "json", "--output", output, "--workers", "1")
	if code != 0 && strings.Contains(out, "the display is asleep") {
		t.Skip("the display is asleep, a native window is not driven while it is")
	}
	if code != 0 && strings.Contains(out, "Accessibility permission") {
		t.Skip("Accessibility permission is missing for the test host")
	}
	summary := summaryOf(t, output, out)
	if code != 0 || summary.Passed != 2 || summary.Failed != 0 {
		t.Fatalf("Calculator is not driven: exit %d, %+v\n%s", code, summary, out)
	}
}
