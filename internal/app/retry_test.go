package app

import (
	"errors"
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"ytb-music/internal/ytm"
)

// A cover the network failed loads again after a while, and one that is not
// there does not. It stayed blank until the app started again.
func TestFailedCoverLoadsAgain(t *testing.T) {
	was := fetchArt
	defer func() { fetchArt = was }()
	for _, tt := range []struct {
		err   error
		asked int
	}{{ytm.ErrTryAgain, 2}, {errors.New("not a picture"), 1}} {
		asked := 0
		fetchArt = func(string) (*ui.Bitmap, image.Image, int, error) { asked++; return nil, nil, 0, tt.err }
		done := make(chan func(), 4)
		now := time.Unix(1e9, 0)
		c := newArtCache(func(fn func()) { done <- fn })
		c.now = func() time.Time { return now }
		ask := func() {
			c.get("cover", false)
			if c.busy["cover"] {
				(<-done)()
			}
		}
		ask()
		ask() // too soon
		if asked != 1 {
			t.Errorf("%v: asked %d times at once", tt.err, asked)
		}
		now = now.Add(artRetry)
		ask()
		if asked != tt.asked {
			t.Errorf("%v: asked %d times, want %d", tt.err, asked, tt.asked)
		}
	}
}

// Asking who is signed in goes on until YouTube answers. One failure as the
// app started left the listener signed out.
func TestSignInLate(t *testing.T) {
	was, wait := accountOf, lateSignIn
	defer func() {
		accountOf, lateSignIn = was, wait
		ytm.ClearSession()
	}()
	lateSignIn = time.Millisecond
	if !ytm.SetCookies("SAPISID=test; __Secure-3PAPISID=test; LOGIN_INFO=test") {
		t.Fatal("no cookies taken")
	}
	asked := 0
	accountOf = func() (*ytm.Profile, error) {
		if asked++; asked < 3 {
			return nil, ytm.ErrTryAgain
		}
		return &ytm.Profile{UserID: "1"}, nil
	}
	newTestApp().signInLate()
	if asked != 3 {
		t.Errorf("asked %d times", asked)
	}
}

// The rest of a long playlist that did not load is offered again at its
// end, and goes on from where it broke off. It was missing without a word.
func TestPlaylistRestAgain(t *testing.T) {
	was := playlistMore
	defer func() { playlistMore = was }()
	from := make(chan string, 1)
	playlistMore = func(token string) ([]ytm.Track, string, error) {
		from <- token
		return nil, "", nil
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.route = route{page: pagePlaylist, id: "A"}
	a.playlists["A"] = &ytm.Playlist{ID: "A", Name: "晚风", Tracks: []ytm.Track{{ID: "1", Name: "一"}}}
	a.plRest = map[string]string{"A": "page 2"}
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	tt.Frame()
	if err := tt.Click("重试"); err != nil {
		t.Fatal(err)
	}
	if got := <-from; got != "page 2" || !a.loadingPl["A"] || a.plRest["A"] != "" {
		t.Errorf("went on from %q, loading %v", got, a.loadingPl["A"])
	}
}

// Lyrics that did not load can be asked for again, beside the cover and on
// the stage.
func TestLyricsAgain(t *testing.T) {
	for _, pane := range []int{paneLyrics, paneStage} {
		a := newTestApp()
		a.settings = defaultSettings()
		// With no ID or artist, there is nothing to ask the network for.
		a.pl.Cue([]ytm.Track{{Name: "晚风"}})
		a.pl.FailLyrics()
		a.nowPlaying, a.npPane = true, pane
		tt := ui.NewTester(a.view, 1200, 800)
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		if err := tt.Click("重试"); err != nil {
			t.Fatalf("pane %d: %v", pane, err)
		}
		if a.pl.LyricsFailed() {
			t.Errorf("pane %d: not asked for again", pane)
		}
	}
}

// Captions that failed as the episode's sound broke off go on once it loads
// again, or when asked. One failure ended them for the episode.
func TestCaptionsAgain(t *testing.T) {
	podcastsShown = true
	defer func() { podcastsShown = false }()
	a := captionsTestApp(t, true)
	broken := &ytm.Stream{}
	fail := func() {
		a.pl.SetStream(broken)
		a.captions = captionState{program: "42", tr: &transcript{}, failed: "42", failedOn: broken, model: modelState{checked: true, installed: true}}
	}
	fail()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("重试"); err != nil {
		t.Fatal(err)
	}
	if a.captionsFailed() {
		t.Error("asked again, still failed")
	}
	fail()
	a.pl.SetStream(&ytm.Stream{})
	if a.captionsFailed() {
		t.Error("the sound loaded again, still failed")
	}
}
