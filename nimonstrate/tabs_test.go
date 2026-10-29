package nimonstrate

import "testing"

func TestATabIsPickedByNumberIdPrefixOrPartOfItsUrl(t *testing.T) {
	tabs := []tab{
		{Index: 1, ID: "AB12CD", URL: "http://127.0.0.1:5180/"},
		{Index: 2, ID: "EF34GH", URL: "https://accounts.spotify.com/authorize"},
		{Index: 3, ID: "AB99ZZ", URL: "http://127.0.0.1:5180/settings"},
	}
	for wanted, id := range map[string]string{"2": "EF34GH", "EF3": "EF34GH", "spotify": "EF34GH", "settings": "AB99ZZ"} {
		chosen, err := pickTab(tabs, wanted)
		if err != nil || chosen.ID != id {
			t.Errorf("pickTab(%q) = %+v, %v; want %s", wanted, chosen, err, id)
		}
	}
	for _, wanted := range []string{"AB", "127.0.0.1", "nothing", "9"} {
		if _, err := pickTab(tabs, wanted); err == nil {
			t.Errorf("pickTab(%q) chose a tab although it matches none or several", wanted)
		}
	}
}
