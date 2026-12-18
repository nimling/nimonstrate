package nimonstrate

import (
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSource(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func writePicture(t *testing.T, file string, list []noteTarget) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(out, image.NewRGBA(image.Rect(0, 0, 400, 200))); err != nil {
		t.Fatal(err)
	}
	_ = out.Close()
	if err := writeJSON(mapFile(file), list); err != nil {
		t.Fatal(err)
	}
}

func TestTheSourceSearchRanksHtmlByTheValuesThatAgree(t *testing.T) {
	root := t.TempDir()
	writeSource(t, root, map[string]string{
		"src/Editor.vue":          "<template>\n  <button id=\"save\" aria-label=\"Save draft\">Save</button>\n</template>\n",
		"src/Other.vue":           "<template><p>Save the world, saved</p></template>\n",
		"src/save.ts":             "export const role = 'button'\nconst saveable = 1\n",
		"node_modules/x/index.js": "<button id=\"save\" aria-label=\"Save draft\">Save</button>\n",
		".nimon/a.html":           "<button id=\"save\" aria-label=\"Save draft\">Save</button>\n",
	})
	entry := noteTarget{Text: "Save", Attrs: map[string]string{"id": "save", "aria-label": "Save draft", "role": "button"}}
	values := matchValues(entry)
	if values["id"] != "save" || values["aria-label"] != "Save draft" || values["role"] != "button" || values["text"] != "Save" {
		t.Fatalf("the values are %v", values)
	}
	matches := searchSource(root, values)
	if len(matches) != 2 {
		t.Fatalf("the matches are %+v", matches)
	}
	if matches[0].File != "src/Editor.vue" || matches[0].Line != 2 || matches[0].Score != 4 || strings.Join(matches[0].Agrees, ",") != "aria-label,id,role,text" {
		t.Fatalf("the best match is %+v", matches[0])
	}
	if matches[1].File != "src/Other.vue" || matches[1].Score != 1 {
		t.Fatalf("the second match is %+v", matches[1])
	}
	if searchSource(root, map[string]string{"role": "button"}) != nil {
		t.Fatal("a role alone matched")
	}
}

func TestTheSourceSearchFindsNativeIdentifiersAcrossToolkits(t *testing.T) {
	root := t.TempDir()
	writeSource(t, root, map[string]string{
		"App/Toolbar.swift":           "Button(\"Publish\") { publish() }\n    .accessibilityIdentifier(\"publish-button\")\n",
		"App/Legacy.swift":            "button.setAccessibilityIdentifier(\"publish-button\")\n",
		"android/Toolbar.kt":          "Button(modifier = Modifier.testTag(\"publish-button\")) { Text(\"Publish\") }\n",
		"lib/toolbar.dart":            "ElevatedButton(key: const Key('publish-button'), child: Text('Publish'))\n",
		"qt/toolbar.cpp":              "publish->setObjectName(\"publish-button\");\n",
		"gtk/toolbar.ui":              "<object class=\"GtkButton\" id=\"publish-button\"><property name=\"label\">Publish</property></object>\n",
		"App/Unrelated.swift":         "let publishing = true\n",
		"DerivedData/Build/Out.swift": ".accessibilityIdentifier(\"publish-button\")\n",
	})
	window := desktopFixture(desktopElement{Role: "AXGroup", Frame: box{X: 110, Y: 110, W: 300, H: 40}, Children: []desktopElement{
		{Role: "AXButton", Identifier: "publish-button", Title: "Publish", Frame: box{X: 120, Y: 120, W: 80, H: 28}, Enabled: true},
	}})
	list, at := desktopTargets(window, window.Frame)
	button := list[at["0.0"]]
	if button.Selector != "AXButton:Publish" || button.Rect != (box{X: 20, Y: 20, W: 80, H: 28}) || button.Attrs["identifier"] != "publish-button" {
		t.Fatalf("the button maps to %+v", button)
	}
	if strings.Join(button.Ancestors, " > ") != `AXWindow "Fixture" > AXGroup` {
		t.Fatalf("the ancestors are %v", button.Ancestors)
	}
	matches := searchSource(root, matchValues(button))
	files := map[string]int{}
	for _, match := range matches {
		files[match.File] = match.Score
	}
	if len(matches) != 7 || matches[0].File != "android/Toolbar.kt" || matches[0].Score != 3 {
		t.Fatalf("the matches are %+v", matches)
	}
	for _, file := range []string{"App/Toolbar.swift", "App/Legacy.swift", "android/Toolbar.kt", "lib/toolbar.dart", "qt/toolbar.cpp", "gtk/toolbar.ui"} {
		if files[file] == 0 {
			t.Fatalf("%s is not matched: %+v", file, matches)
		}
	}
	if files["App/Unrelated.swift"] != 0 || files["DerivedData/Build/Out.swift"] != 0 {
		t.Fatalf("an unrelated or built file matched: %+v", matches)
	}
}

func TestAPointOnAPictureResolvesThroughItsMap(t *testing.T) {
	list := []noteTarget{
		{Label: "body", Rect: box{X: 0, Y: 0, W: 400, H: 200}},
		{Label: "button#save", Rect: box{X: 100, Y: 50, W: 60, H: 20}},
		{Label: "p", Rect: box{X: 300, Y: 150, W: 90, H: 30}},
	}
	if found := targetAt(list, 110, 60); found == nil || found.Label != "button#save" {
		t.Fatalf("the point resolved to %+v", found)
	}
	if found := targetAt(list, 10, 10); found == nil || found.Label != "body" {
		t.Fatalf("the point resolved to %+v", found)
	}
	picks := picksIn(list, box{X: 90, Y: 40, W: 100, H: 50})
	if len(picks) != 2 || picks[0].Kind != "region" || picks[1].Label != "button#save" {
		t.Fatalf("the picks are %+v", picks)
	}
	clipped := clipTargets(list, &box{X: 100, Y: 50, W: 100, H: 50})
	if len(clipped) != 2 || clipped[1].Rect != (box{X: 0, Y: 0, W: 60, H: 20}) {
		t.Fatalf("the clipped map is %+v", clipped)
	}
	if mapFile("/a/frames/000001.jpg") != "/a/frames/000001.json" {
		t.Fatal(mapFile("/a/frames/000001.jpg"))
	}
}

func TestACommentOnAPictureIsStoredPostedListedAndDeleted(t *testing.T) {
	pinHome(t)
	root := workDir()
	writeSource(t, root, map[string]string{"src/Editor.vue": "<template>\n  <button id=\"save\" aria-label=\"Save draft\">Save</button>\n</template>\n"})
	picture := filepath.Join(root, storeDirName, "localhost-5173", "shots", "20261216-101500.000.png")
	writePicture(t, picture, []noteTarget{
		{Selector: "body", Label: "body", Rect: box{X: 0, Y: 0, W: 200, H: 100}},
		{Selector: "#save", Label: "button#save", Text: "Save", Rect: box{X: 10, Y: 10, W: 40, H: 20}, Attrs: map[string]string{"id": "save", "aria-label": "Save draft"}},
	})

	var posted map[string]any
	var path string
	runner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/__lcp/repos":
			_ = json.NewEncoder(w).Encode([]lcpRepo{{Name: "other", Root: "/elsewhere"}, {Name: "work", Root: root}})
		case r.Method == http.MethodPost:
			path = r.URL.Path
			_ = json.NewDecoder(r.Body).Decode(&posted)
			_, _ = w.Write([]byte(`{"id":"n1","status":"open"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer runner.Close()

	var made note
	jsonCLI(t, &made, "comment", "create", "@20,15", "the label should say Publish", "--image", picture, "--runner", runner.URL)
	if made.Kind != "element" || made.Type != "fix" || made.Target == nil || made.Target.Selector != "#save" || made.Rect == nil || *made.Rect != made.Target.Rect {
		t.Fatalf("the note is %+v", made)
	}
	if made.Posted != "n1" || made.Unposted != "" || path != "/r/work/__lcp/notes" {
		t.Fatalf("posted %q to %s: %s", made.Posted, path, made.Unposted)
	}
	if len(made.Matches) == 0 || made.Matches[0].File != "src/Editor.vue" || made.Matches[0].Line != 2 {
		t.Fatalf("the matches are %+v", made.Matches)
	}
	for _, key := range []string{"id", "at", "posted"} {
		if _, found := posted[key]; found {
			t.Fatalf("the runner got %s: %v", key, posted)
		}
	}
	images, _ := posted["images"].([]any)
	if posted["kind"] != "element" || posted["text"] != "the label should say Publish" || len(images) != 1 || !strings.HasPrefix(images[0].(string), "data:image/png;base64,") {
		t.Fatalf("the runner got %v", posted)
	}

	stored := filepath.Join(root, storeDirName, "localhost-5173", "comments", "home", made.ID+".md")
	head := frontmatter(stored)
	if head["comment"] != "the label should say Publish" || head["kind"] != "element" || head["target"] != "#save" || head["source"] != "src/Editor.vue:2" || head["posted"] != "n1" {
		t.Fatalf("the stored frontmatter is %v", head)
	}

	var listed []note
	jsonCLI(t, &listed, "comment", "list")
	if len(listed) != 1 || listed[0].ID != made.ID || listed[0].Target.Selector != "#save" {
		t.Fatalf("the list is %+v", listed)
	}
	var got note
	jsonCLI(t, &got, "comment", "get", made.ID)
	if got.ID != made.ID || got.Posted != "n1" || got.Text != made.Text {
		t.Fatalf("get printed %+v", got)
	}
	okCLI(t, "comment", "delete", made.ID)
	if fileExists(stored) {
		t.Fatal("the comment is still on record")
	}
	if code, _, _ := runCLI(t, "comment", "get", made.ID); code == 0 {
		t.Fatal("a deleted comment was found")
	}
}

func TestACommentIsStoredWhenTheRunnerRefuses(t *testing.T) {
	pinHome(t)
	picture := filepath.Join(workDir(), "board.png")
	writePicture(t, picture, []noteTarget{{Selector: "body", Label: "body", Rect: box{X: 0, Y: 0, W: 200, H: 100}}})
	runner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer runner.Close()

	var made note
	jsonCLI(t, &made, "comment", "create", "10,10,50,40", "too crowded", "--image", picture, "--type", "task", "--runner", runner.URL)
	if made.Kind != "region" || made.Type != "task" || made.Target != nil || made.Rect == nil || len(made.Picks) != 1 {
		t.Fatalf("the note is %+v", made)
	}
	if made.Posted != "" || !strings.Contains(made.Unposted, "signed out") {
		t.Fatalf("posted %q, unposted %q", made.Posted, made.Unposted)
	}
	if !fileExists(filepath.Join(workDir(), storeDirName, "local", "comments", "home", made.ID+".md")) {
		t.Fatal("the comment was not stored")
	}
	if code, _, _ := runCLI(t, "comment", "create", "@1,1", "x", "--image", picture, "--type", "later"); code == 0 {
		t.Fatal("an unknown type was taken")
	}
}
