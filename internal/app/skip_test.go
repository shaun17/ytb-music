package app

import (
	"runtime"
	"testing"

	"github.com/egoist/mygo/ui"

	"ytb-music/internal/ytm"
)

// ⌘← and ⌘→ play the songs either side, but take the search field's caret
// to the start and the end of the query while it has the focus. As the
// menu's keys, they came before the field and changed songs instead.
func TestCmdArrowsInTheSearchField(t *testing.T) {
	searchSuggest = func(string) (ytm.Suggestions, error) { return ytm.Suggestions{}, nil }
	defer func() { searchSuggest = ytm.SearchSuggest }()
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]ytm.Track{{ID: "1", Name: "一"}, {ID: "2", Name: "二"}, {ID: "3", Name: "三"}})
	a.pl.SetLyrics(nil)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyRight)
	tt.Frame()
	if id := a.pl.Current().ID; id != "2" {
		t.Fatalf("⌘→ left song %s playing, not the next", id)
	}
	tt.Key(ui.Cmd, ui.KeyLeft)
	tt.Frame()
	if id := a.pl.Current().ID; id != "1" {
		t.Fatalf("⌘← left song %s playing, not the one before", id)
	}

	if err := tt.Click("搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Type("晴天")
	tt.Key(ui.Cmd, ui.KeyLeft)
	tt.Type("周杰伦 ")
	tt.Key(ui.Cmd, ui.KeyRight)
	tt.Type("!")
	tt.Frame()
	// Elsewhere they are Ctrl+← and Ctrl+→, which move by a word.
	if runtime.GOOS == "darwin" && a.query != "周杰伦 晴天!" {
		t.Errorf("typed %q", a.query)
	}
	if id := a.pl.Current().ID; id != "1" {
		t.Errorf("the keys in the search field played song %s", id)
	}
	a.dismissSuggestions()
}
