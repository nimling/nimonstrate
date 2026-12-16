package nimonstrate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nimling/nimbody/cli"
)

const playwrightBody = `import { test, expect } from '@playwright/test'

test.use({ baseURL: 'http://localhost:5173' })

test.describe('Pages', () => {
  test.beforeEach(async ({ page }) => {
    await page.goto('/')
  })

  test('the breadcrumb opens the list', async ({ page }) => {
    const crumb = page.locator('nav').getByRole('link', { name: 'Pages', exact: true })
    await crumb.click()
    await page.getByPlaceholder('Search pages').fill('Home')
    await page.getByLabel("Live").check()
    await page.getByTestId('search').press('Enter')
    await expect(page).toHaveURL(/\/pages$/)
    await expect(page.getByRole('row').filter({ hasText: 'Home' }).first()).toBeVisible()
    await expect(
      page.getByRole('heading', { level: 2 }),
    ).toHaveText('Pages', { timeout: 5000 })
    await expect(page.getByText('Error')).not.toBeVisible()
    await expect(page.locator('li.row')).toHaveCount(3)
    await expect(await page.evaluate(() => document.title.length > 0)).toBeTruthy()
  })

  test.skip('later', async ({ page }) => {
    await page.goto('/later')
  })
})

test('outside', async ({ page }) => {
  await page.goto('/x')
  await page.mouse.click(1, 2)
  if (true) { await page.goto('/y') }
})
`

func TestParsePlaywright(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pages"+playSuffix)
	if err := os.WriteFile(path, []byte(playwrightBody), 0o644); err != nil {
		t.Fatal(err)
	}
	sc, missed, err := parsePlaywright(path)
	if err != nil {
		t.Fatal(err)
	}
	if sc.BaseURL != "http://localhost:5173" || len(sc.Tests) != 2 || sc.Tests[0].Name != "Pages › the breadcrumb opens the list" || sc.Tests[1].Name != "outside" {
		t.Fatalf("the structure is wrong: %+v", sc)
	}
	if hook := sc.Hooks["before each"]; len(hook) != 1 || hook[0].Commands[0] != "go /" {
		t.Fatalf("beforeEach is not a hook: %+v", sc.Hooks)
	}
	var lines []string
	for _, step := range sc.Tests[0].Steps {
		lines = append(lines, step.Commands...)
	}
	want := []string{
		`click 'css=nav >> role=link[name="Pages"][exact]'`,
		`fill 'placeholder="Search pages"' Home`,
		`check 'label="Live"i'`,
		`click 'testid="search"'`,
		`press Enter`,
		`expect page 'url:/\/pages$/'`,
		`expect 'role=row >> has-text=Home >> first' visible`,
		`expect --timeout 5000ms role=heading[level=2] exact:Pages`,
		`expect --not 'text="Error"i' visible`,
		`expect css=li.row count=3`,
		`expect page 'js:document.title.length > 0'`,
	}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Fatalf("the lines are\n%s\nnot\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
	if len(missed) != 2 || missed[0].Line != 33 || !strings.Contains(missed[0].Code, "page.mouse.click") || missed[1].Line != 34 {
		t.Fatalf("the unmapped lines are wrong: %+v", missed)
	}
	if _, err := parseSpec(path); cli.ExitCode(err) != cli.ExitRejected || !strings.Contains(err.Error(), "line 33") {
		t.Fatalf("a file with unmapped lines runs: %v", err)
	}
}

const playwrightRolesBody = "import { test, expect } from '@playwright/test'\n\ntest('roles and text', async ({ page }) => {\n  await page.getByRole('checkbox', { name: 'Terms', checked: true }).uncheck()\n  await page.getByRole('button', { pressed: true, expanded: false, disabled: false }).click()\n  await page.getByRole('tab', { selected: true, includeHidden: true }).click()\n  await page.getByText('Save', { exact: true }).click()\n  await page.getByLabel('Email').fill('a')\n  await page.getByText(/Draft/i).click()\n})\n"

func TestPlaywrightRoleOptionsAndTextExactness(t *testing.T) {
	path := filepath.Join(t.TempDir(), "roles"+playSuffix)
	if err := os.WriteFile(path, []byte(playwrightRolesBody), 0o644); err != nil {
		t.Fatal(err)
	}
	sc, missed, err := parsePlaywright(path)
	if err != nil || len(missed) != 0 {
		t.Fatalf("the roles file does not read: %v %+v", err, missed)
	}
	var lines []string
	for _, step := range sc.Tests[0].Steps {
		lines = append(lines, step.Commands...)
	}
	want := []string{
		`uncheck 'role=checkbox[name="Terms"][checked=true]'`,
		`click role=button[pressed=true][expanded=false][disabled=false]`,
		`click role=tab[selected=true][include-hidden=true]`,
		`click 'text="Save"'`,
		`fill 'label="Email"i' a`,
		`click 'text="Draft"i'`,
	}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Fatalf("the lines are\n%s\nnot\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
	written := map[string]string{
		`role=checkbox[name="Terms"][checked=true][include-hidden]`: `page.getByRole('checkbox', { name: 'Terms', checked: true, includeHidden: true })`,
		`text="Save"`:    `page.getByText('Save', { exact: true })`,
		`text="Save"i`:   `page.getByText('Save')`,
		`label="Email"s`: `page.getByLabel('Email', { exact: true })`,
		`label=Email`:    `page.getByLabel('Email')`,
		`text=/Draft/i`:  `page.getByText(/Draft/i)`,
		`"Save"`:         `page.getByText('Save', { exact: true })`,
		`Save`:           `page.getByText('Save')`,
	}
	for target, source := range written {
		if got, ok := locatorSource(target); !ok || got != source {
			t.Errorf("locatorSource(%q) = %q, %v; want %q", target, got, ok, source)
		}
	}
	if _, ok := locatorSource(`role=button[pressed=mixed]`); ok {
		t.Error("a mixed pressed state has no getByRole option and must not be written")
	}
}

func TestImportWritesNimonMarkdown(t *testing.T) {
	pinHome(t)
	spec := filepath.Join(workDir(), "e2e", "pages.spec.ts")
	if err := os.MkdirAll(filepath.Dir(spec), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(spec, []byte(playwrightBody), 0o644); err != nil {
		t.Fatal(err)
	}
	var rows []importRow
	jsonCLI(t, &rows, "tests", "import", "e2e", "--out", "tests")
	if len(rows) != 1 || rows[0].Tests != 2 || len(rows[0].Unmapped) != 2 {
		t.Fatalf("import printed %+v", rows)
	}
	sc, err := parseStory(filepath.Join(workDir(), "tests", "pages"+specSuffix))
	if err != nil || len(sc.Tests) != 2 || len(sc.Tests[0].Steps) != 1 || len(sc.Tests[0].Steps[0].Commands) != 11 {
		t.Fatalf("the imported file reads back wrong: %v %+v", err, sc)
	}
	if raw, _ := os.ReadFile(sc.Path); !strings.Contains(string(raw), "- line 33: `await page.mouse.click(1, 2)`") {
		t.Fatalf("the unmapped lines are not kept in the file: %s", raw)
	}
}

func TestHistoryRecordsMasksAndExports(t *testing.T) {
	pinHome(t)
	root, err := historyRoot()
	if err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	for _, step := range []historyStep{
		{Args: []string{"open", "http://localhost:5173/"}, OK: true},
		{Args: []string{"look"}, OK: true},
		{Args: []string{"click", `css=nav >> role=link[name="Pages"]`}, OK: true},
		{Args: maskSecrets([]string{"fill", "label=Password", "hunter2"}, false), OK: true},
		{Args: []string{"fill", "placeholder=Search", "Home"}, OK: true, Secret: true},
		{Args: []string{"expect", "page", "url:/pages"}, OK: true},
		{Args: []string{"expect", "text=Missing"}, OK: false},
		{Args: []string{"drag", "css=a", "css=b"}, OK: true},
	} {
		if step.Secret {
			step.Args = maskSecrets(step.Args, true)
		}
		step.At, step.Session, step.Project, step.Base = started, "proof", "work", "http://localhost:5173"
		if err := appendHistory(root, step); err != nil {
			t.Fatal(err)
		}
	}
	id := started.Format("2006-01-02") + "/proof"
	steps, err := historySteps(id)
	if err != nil || len(steps) != 8 || steps[3].Args[2] != secretValue || steps[4].Args[2] != secretValue {
		t.Fatalf("history did not keep or mask the steps: %v %+v", err, steps)
	}
	reply, body, err := exportSteps(steps, "proof", exportNimonMD)
	if err != nil || reply.Steps != 6 || len(reply.Skipped) != 3 || !strings.Contains(body, "base_url: \"http://localhost:5173\"") || !strings.Contains(body, "go \"http://localhost:5173/\"") && !strings.Contains(body, "go http://localhost:5173/") {
		t.Fatalf("the nimon.md export is wrong: %v %+v\n%s", err, reply, body)
	}
	reply, body, err = exportSteps(steps, "proof", exportPW)
	if err != nil || len(reply.Unmapped) != 1 || !strings.Contains(body, "await page.locator('nav').getByRole('link', { name: 'Pages' }).click()") || !strings.Contains(body, "await expect(page).toHaveURL(/\\/pages/)") {
		t.Fatalf("the playwright export is wrong: %v %+v\n%s", err, reply, body)
	}
	path := filepath.Join(t.TempDir(), "proof"+playSuffix)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	sc, missed, err := parsePlaywright(path)
	if err != nil || len(missed) != 0 || len(sc.Tests) != 1 || len(sc.Tests[0].Steps) != 5 {
		t.Fatalf("an exported test does not read back: %v %+v %+v", err, missed, sc)
	}
	if _, _, err := exportSteps(steps, "proof", "yaml"); cli.ExitCode(err) != cli.ExitRejected {
		t.Fatalf("an unknown --as is not rejected: %v", err)
	}
	var rows []historyRow
	jsonCLI(t, &rows, "history", "list", "--session", "proof")
	if len(rows) != 1 || rows[0].ID != id || rows[0].Steps != 8 || rows[0].Failed != 1 {
		t.Fatalf("history list printed %+v", rows)
	}
}

func TestPaceIsFastByDefault(t *testing.T) {
	pinHome(t)
	okCLI(t, "config", "get")
	if Setting("NIMON_PACE") != paceFast {
		t.Fatalf("the default pace is %s", Setting("NIMON_PACE"))
	}
	if code, _, _ := runCLI(t, "config", "get", "--pace", "slow"); code != cli.ExitRejected {
		t.Fatalf("an unknown --pace exits %d, not 2", code)
	}
	if !recordable(clickCmd) || recordable(configCmd) || recordable(historyListCmd) {
		t.Fatal("the wrong commands are recorded")
	}
}
