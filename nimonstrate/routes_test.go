package nimonstrate

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestRepoRoutes(t *testing.T) {
	root := t.TempDir()
	for _, file := range []string{"index.vue", "about.vue", "users/[id].vue", "users/[id]/edit.vue", "(admin)/settings.vue", "blog/[[page]].vue", "[...all].vue", "_hidden.vue", "components/Card.vue", "notes.ts"} {
		path := filepath.Join(root, "web", "src", "pages", file)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	found, err := repoRoutes(root)
	if err != nil {
		t.Fatal(err)
	}
	var patterns []string
	for _, route := range found {
		patterns = append(patterns, route.Pattern)
	}
	want := []string{"/", "/about", "/blog", "/blog/:page", "/settings", "/users/:id", "/users/:id/edit"}
	if !slices.Equal(patterns, want) {
		t.Fatalf("file router patterns %v, want %v", patterns, want)
	}

	kit := t.TempDir()
	for _, file := range []string{"+page.svelte", "+layout.svelte", "shop/[slug]/+page.svelte", "(app)/account/+page.svelte"} {
		path := filepath.Join(kit, "src", "routes", file)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	found, err = repoRoutes(kit)
	if err != nil {
		t.Fatal(err)
	}
	patterns = nil
	for _, route := range found {
		patterns = append(patterns, route.Pattern)
	}
	if want := []string{"/", "/account", "/shop/:slug"}; !slices.Equal(patterns, want) {
		t.Fatalf("sveltekit patterns %v, want %v", patterns, want)
	}
	if _, err := repoRoutes(t.TempDir()); err == nil {
		t.Fatal("a folder without a file router is not refused")
	}
}

func TestUnionRoutes(t *testing.T) {
	site := []string{"/", "/about", "/users/1", "/users/2", "/pricing"}
	repo := []repoRoute{{Pattern: "/", File: "pages/index.vue"}, {Pattern: "/about", File: "pages/about.vue"}, {Pattern: "/users/:id", File: "pages/users/[id].vue"}, {Pattern: "/orders/:id", File: "pages/orders/[id].vue"}, {Pattern: "/settings", File: "pages/settings.vue"}}
	got := unionRoutes(site, repo)
	by := map[string]routeEntry{}
	for _, entry := range got {
		by[entry.Route] = entry
	}
	if len(got) != 7 {
		t.Fatalf("%d routes, want the 5 walked, one repo only and one unresolved: %+v", len(got), got)
	}
	for _, route := range []string{"/", "/about", "/users/1", "/users/2"} {
		if !slices.Equal(by[route].Sources, []string{"site", "repo"}) {
			t.Fatalf("%s is not marked as found by both: %+v", route, by[route])
		}
	}
	if by["/users/2"].Pattern != "/users/:id" {
		t.Fatalf("a walked route does not carry the pattern that names it: %+v", by["/users/2"])
	}
	if !slices.Equal(by["/pricing"].Sources, []string{"site"}) {
		t.Fatalf("/pricing: %+v", by["/pricing"])
	}
	if entry := by["/settings"]; !slices.Equal(entry.Sources, []string{"repo"}) || entry.Unresolved {
		t.Fatalf("/settings: %+v", entry)
	}
	if entry := by["/orders/:id"]; !entry.Unresolved || entry.File != "pages/orders/[id].vue" {
		t.Fatalf("a pattern no link fills is not unresolved: %+v", entry)
	}
	if !matchPattern("/users/:id", "/users/7?tab=a") || matchPattern("/users/:id", "/users") || matchPattern("/users/:id", "/users/7/edit") {
		t.Fatal("matchPattern")
	}
}

func TestRouteListChange(t *testing.T) {
	pinHome(t)
	list := routeList{Host: "shop.test", Routes: []routeEntry{{Route: "/a", Sources: []string{"site"}, Change: &pageChange{Route: "/a", State: "changed", Changed: []string{"main|"}}}}}
	if _, err := list.write(false, "https://shop.test/a"); err != nil {
		t.Fatal(err)
	}
	stored, err := readRoutes(false, "https://shop.test/")
	if err != nil {
		t.Fatal(err)
	}
	if change := stored.change("/a"); change.State != "changed" || len(change.Changed) != 1 {
		t.Fatalf("the stored change is lost: %+v", change)
	}
	if change := stored.change("/b"); change.State != "new" {
		t.Fatalf("an unknown route is not new: %+v", change)
	}
	if _, err := readRoutes(false, "https://other.test/"); err == nil {
		t.Fatal("a host with no stored list is not refused")
	}
}
