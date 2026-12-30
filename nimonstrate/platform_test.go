package nimonstrate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nimling/nimbody/v2/cli"
)

func TestTheBuiltInPlatformsHoldAndEveryReaderIsBesideItsPage(t *testing.T) {
	pinHome(t)

	platforms, err := readPlatforms()
	if err != nil {
		t.Fatal(err)
	}
	if platformNames(platforms) != "facebook, linkedin, reddit, x" {
		t.Fatalf("got %s", platformNames(platforms))
	}
	for _, held := range platforms {
		if held.Source != platformBuiltIn || len(held.Pages) == 0 || len(held.Operations) == 0 {
			t.Fatalf("got %+v", held)
		}
		for _, operation := range held.Operations {
			if operation.Goal != "" && operation.Mode == modeRead {
				t.Fatalf("%s %s acts on the page in read mode", held.Name, operation.Name)
			}
			if operation.Goal == "" && operation.Mode != modeRead {
				t.Fatalf("%s %s only reads and asks for %s", held.Name, operation.Name, operation.Mode)
			}
		}
	}
}

func TestAPageIsFoundByTheUrlItMatches(t *testing.T) {
	pinHome(t)

	for pageURL, want := range map[string]string{
		"https://www.reddit.com/r/golang/":                           "reddit listing",
		"https://www.reddit.com/r/golang/new/":                       "reddit listing",
		"https://www.reddit.com/r/golang/comments/1abc/a_title/":     "reddit thread",
		"https://www.reddit.com/search/?q=go&sort=new":               "reddit search",
		"https://www.reddit.com/r/golang/search/?q=go&restrict_sr=1": "reddit search",
		"https://www.reddit.com/r/golang/about/":                     "reddit about",
		"https://www.reddit.com/user/someone/":                       "reddit user",
		"https://www.reddit.com/message/inbox/":                      "reddit inbox",
		"https://www.linkedin.com/company/acme/about/":               "linkedin company",
		"https://www.linkedin.com/company/acme/people/?keywords=cto": "linkedin company-people",
		"https://www.linkedin.com/company/acme/posts/?feedView=all":  "linkedin company-posts",
		"https://www.linkedin.com/company/acme/jobs/":                "linkedin company-jobs",
		"https://www.linkedin.com/in/someone/":                       "linkedin profile",
		"https://www.linkedin.com/in/someone/recent-activity/all/":   "linkedin profile-activity",
		"https://www.linkedin.com/search/results/people/?keywords=a": "linkedin search",
		"https://www.linkedin.com/jobs/view/123/":                    "linkedin job",
		"https://www.linkedin.com/feed/":                             "linkedin feed",
		"https://x.com/someone":                                      "x profile",
		"https://x.com/someone/with_replies":                         "x profile",
		"https://x.com/someone/status/1234567890":                    "x post",
		"https://x.com/search?q=go&src=typed_query&f=live":           "x search",
		"https://x.com/someone/followers":                            "x follows",
		"https://x.com/home":                                         "x home",
		"https://www.facebook.com/acme/":                             "facebook page",
		"https://www.facebook.com/acme/about":                        "facebook about",
		"https://www.facebook.com/groups/123456/":                    "facebook group",
		"https://www.facebook.com/acme/posts/pfbid0abc":              "facebook post",
		"https://www.facebook.com/search/pages/?q=acme":              "facebook search",
		"https://www.facebook.com/":                                  "facebook feed",
	} {
		held, err := platformOf(pageURL)
		if err != nil {
			t.Fatalf("%s: %v", pageURL, err)
		}
		page, found := held.pageAt(pageURL)
		if !found || held.Name+" "+page.Name != want {
			t.Fatalf("%s is read as %s %s, want %s", pageURL, held.Name, page.Name, want)
		}
	}
	if _, err := platformOf("https://example.test/"); cli.ExitCode(err) != cli.ExitRefused {
		t.Fatalf("a host no platform covers gave %v", err)
	}
}

func TestAnOperationFillsItsUrlFromItsArguments(t *testing.T) {
	pinHome(t)

	reddit, err := findPlatform("reddit")
	if err != nil {
		t.Fatal(err)
	}
	search, _ := reddit.operation("search")
	values, err := search.values([]string{"query=go generics & more", "sort=new"})
	if err != nil {
		t.Fatal(err)
	}
	if got := fillURL(search.URL, values); got != "https://www.reddit.com/search/?q=go+generics+%26+more&sort=new&t=all" {
		t.Fatalf("got %s", got)
	}
	subreddit, _ := reddit.operation("subreddit")
	values, _ = subreddit.values([]string{"name=a b"})
	if got := fillURL(subreddit.URL, values); got != "https://www.reddit.com/r/a%20b/hot/?t=day" {
		t.Fatalf("got %s", got)
	}
	thread, _ := reddit.operation("thread")
	values, _ = thread.values([]string{"url=https://www.reddit.com/r/x/comments/1/y/?sort=top"})
	if got := fillURL(thread.URL, values); got != "https://www.reddit.com/r/x/comments/1/y/?sort=top" {
		t.Fatalf("a url given whole is opened as given, got %s", got)
	}
	if _, err := search.values(nil); cli.ExitCode(err) != cli.ExitRejected || !strings.Contains(err.Error(), "needs query=") {
		t.Fatalf("a missing argument gave %v", err)
	}
	if _, err := search.values([]string{"query=go", "depth=3"}); cli.ExitCode(err) != cli.ExitRejected {
		t.Fatalf("an unknown argument gave %v", err)
	}
	comment, _ := reddit.operation("comment")
	if got := fillGoal(comment.Goal, map[string]string{"text": "well said"}); !strings.HasSuffix(got, "submit it: well said") {
		t.Fatalf("got %s", got)
	}
}

func TestAPlatformOfYourOwnIsAFolderAndABrokenOneIsNamed(t *testing.T) {
	pinHome(t)

	dir := filepath.Join(".nimon", platformsDirName, "intranet")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	definition := "name: intranet\nabout: ours\nhosts: [intra.example.test]\nhome: https://intra.example.test/\nlogin:\n  url: https://intra.example.test/login\nsigned_in: \"!!document.querySelector('#me')\"\npages:\n  - {name: people, about: who is here, match: \"^/people\", read: people.js}\noperations:\n  - {name: people, about: who is here, url: \"https://intra.example.test/people?team=${team}\", page: people, args: [{name: team, about: a team}]}\n"
	if err := os.WriteFile(filepath.Join(dir, platformFileName), []byte(definition), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := runCLI(t, "platform", "list"); code != cli.ExitRejected || !strings.Contains(errOut, "people.js") {
		t.Fatalf("a page with no reader beside it exited %d: %s", code, errOut)
	}
	if err := os.WriteFile(filepath.Join(dir, "people.js"), []byte("({items: []})"), 0o644); err != nil {
		t.Fatal(err)
	}
	var shown platform
	jsonCLI(t, &shown, "platform", "show", "intranet")
	if shown.Name != "intranet" || len(shown.Operations) != 1 || shown.Operations[0].Mode != modeRead || !strings.HasSuffix(shown.Source, "intranet") {
		t.Fatalf("got %+v", shown)
	}
	pinKeychain(t, memoryKeychain{})
	okCLI(t, "account", "add", "work", "--platform", "intranet", "--local")
}

func TestWhatAReaderGivesIsCountedAndWrittenAsData(t *testing.T) {
	pinHome(t)

	if itemCount(json.RawMessage(`{"items":[1,2,3]}`)) != 3 || itemCount(json.RawMessage(`[1,2]`)) != 2 || itemCount(json.RawMessage(`{"name":"a"}`)) != 1 {
		t.Fatal("the count is the items of a list, else one")
	}
	result := indexed{Platform: "reddit", Page: "listing", URL: "https://www.reddit.com/r/golang/new/", Count: 2, Data: json.RawMessage(`{"items":[{"title":"a <b>"},{"title":"c"}]}`)}
	file, err := result.write()
	if err != nil {
		t.Fatal(err)
	}
	head := frontmatter(file)
	if head["data"] != "reddit listing" || head["kind"] != indexKind || head["count"] != "2" || head["route"] != "/r/golang/new/" || head["component"] != "listing" {
		t.Fatalf("got %v", head)
	}
	body, _ := os.ReadFile(file)
	if !strings.Contains(string(body), `"title": "a <b>"`) {
		t.Fatalf("the data is not in the file as it was read: %s", body)
	}
	var rows []map[string]string
	jsonCLI(t, &rows, "data", "list")
	if len(rows) != 1 || rows[0]["data"] != "reddit listing" {
		t.Fatalf("data list gives %v", rows)
	}
}
