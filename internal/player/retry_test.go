package player

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"ytb-music/internal/ytm"
	"ytb-music/locales"
)

// hurry shortens the waits for the network until the test ends.
func hurry(t *testing.T, forPatience time.Duration) {
	wait, was := retryWait, patience
	retryWait, patience = 5*time.Millisecond, forPatience
	t.Cleanup(func() { retryWait, patience = wait, was })
}

// loading returns a player with two songs queued, silent, the first about
// to load from where find says.
func loading(t *testing.T, find func(id, level string) (*ytm.Stream, error)) (chan func(), *Player) {
	t.Helper()
	was := songURL
	songURL = find
	ch := make(chan func(), 16)
	p := New(func(fn func()) { ch <- fn })
	p.SetVolume(0)
	p.Cue([]ytm.Track{{ID: "1", Duration: 4000}, {ID: "2", Duration: 4000}})
	p.playing = true
	t.Cleanup(func() {
		p.stop()
		songURL = was
	})
	return ch, p
}

// A download outlasts more failures in a row than the three tries it had,
// and one the server refuses ends at once.
func TestDownloadOutlastsOutage(t *testing.T) {
	hurry(t, 10*time.Second)
	b := make([]byte, firstRange+rangeSize+12345)
	for i := range b {
		b[i] = byte(i * 7)
	}
	failures, asked := 6, 0
	status := http.StatusServiceUnavailable
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		from, to, _ := strings.Cut(r.URL.Query().Get("range"), "-")
		f, _ := strconv.Atoi(from)
		e, _ := strconv.Atoi(to)
		if f > 0 && failures > 0 {
			failures--
			http.Error(w, "", status)
			return
		}
		w.Write(b[f : e+1])
	}))
	defer srv.Close()
	fetch := func() (*download, error) {
		d := &download{size: int64(len(b))}
		d.cond.L = &d.mu
		return d, d.fetchRanges(t.Context(), srv.URL+"/videoplayback?x=1")
	}
	if d, err := fetch(); err != nil || string(d.data) != string(b) {
		t.Errorf("after an outage: %d of %d bytes, %v", len(d.data), len(b), err)
	}
	failures, asked, status = 6, 0, http.StatusForbidden
	if _, err := fetch(); !refused(err) || asked != 2 {
		t.Errorf("refused: %v after asking %d times", err, asked)
	}
}

// A song whose download breaks off plays on from there once it has loaded
// again. It went on to the next song instead, as if this one had ended.
func TestBrokenSongPlaysOn(t *testing.T) {
	hurry(t, 10*time.Second)
	b, err := os.ReadFile("testdata/seek.m4a")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(b)))
		if r.URL.Path == "/cut" {
			w.Write(b[:len(b)/2])
			return
		}
		w.Write(b)
	}))
	defer srv.Close()
	path := "/cut"
	ch, p := loading(t, func(id, level string) (*ytm.Stream, error) {
		st := &ytm.Stream{URL: srv.URL + path, Size: int64(len(b)), Type: "m4a", Level: "standard"}
		path = "/whole"
		return st, nil
	})
	p.pending = 1500 * time.Millisecond // shortly before it breaks off
	p.loadSound(0)
	next(t, ch)
	first := p.out
	if first == nil || first.Volume() != 0 {
		t.Fatalf("not loaded, or not silent: %s", p.Err())
	}
	next(t, ch) // it breaks off
	if p.at != 0 || !p.Playing() || !p.Loading() {
		t.Fatalf("broken off: song %d, playing %v, loading %v", p.at, p.Playing(), p.Loading())
	}
	broke := p.Position()
	if broke < 1500*time.Millisecond {
		t.Fatalf("broke off at %v", broke)
	}
	next(t, ch)
	if p.out == nil || p.out == first || !p.out.Playing() || p.Position() < broke {
		t.Errorf("does not play on from %v: at %v, %q", broke, p.Position(), p.Err())
	}
}

// A stream refused, as once the listener's address changed, is asked for
// anew, rather than the song skipped, or its refused URL tried again.
func TestRefusedStreamIsAskedForAnew(t *testing.T) {
	hurry(t, 10*time.Second)
	b, err := os.ReadFile("testdata/seek.m4a")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/old" {
			http.Error(w, "", http.StatusForbidden)
			return
		}
		w.Write(b)
	}))
	defer srv.Close()
	path, was := "/old", forgetStream
	forgetStream = func(id string) { path = "/new" }
	defer func() { forgetStream = was }()
	ch, p := loading(t, func(id, level string) (*ytm.Stream, error) {
		return &ytm.Stream{URL: srv.URL + path, Size: int64(len(b)), Type: "m4a", Level: "standard"}, nil
	})
	p.playing = false
	p.loadSound(0)
	next(t, ch)
	if p.at != 0 || !p.Ready() {
		t.Errorf("refused: song %d, ready %v, %q", p.at, p.Ready(), p.Err())
	}
}

// Without a network a song waits, then stops where it was, for the
// listener to play again. It was skipped, and so was the rest of the queue.
func TestOfflineSkipsNothing(t *testing.T) {
	hurry(t, 50*time.Millisecond)
	asked := 0
	ch, p := loading(t, func(id, level string) (*ytm.Stream, error) {
		asked++
		return nil, &url.Error{Op: "Post", URL: "https://example.com", Err: errors.New("no route to host")}
	})
	p.pending = 90 * time.Second
	p.loadSound(0)
	next(t, ch)
	if p.at != 0 || p.Playing() || p.Loading() || p.Err() == "" || p.Position() != 90*time.Second {
		t.Errorf("offline: song %d at %v, playing %v, loading %v, %q", p.at, p.Position(), p.Playing(), p.Loading(), p.Err())
	}
	if asked < 2 {
		t.Errorf("asked %d times", asked)
	}
}

// nowhere is a songURL that finds nothing, for tests that load no song.
func nowhere(id, level string) (*ytm.Stream, error) { return nil, ytm.ErrTryAgain }

// Lyrics that fail for good say so, rather than that there are none, and
// load again when asked.
func TestLyricsFail(t *testing.T) {
	was, waits := fetchLyrics, ytm.RetryWaits
	defer func() { fetchLyrics, ytm.RetryWaits = was, waits }()
	ytm.RetryWaits = []time.Duration{time.Millisecond}
	asked := 0
	fetchLyrics = func(*ytm.Track) (string, string, string, error) {
		if asked++; asked <= 2 {
			return "", "", "", ytm.ErrTryAgain
		}
		return "[00:01.00]晚风", "", "", nil
	}
	ch, p := loading(t, nowhere)
	p.LoadLyrics()
	next(t, ch)
	if _, loaded := p.Lyrics(); !loaded || !p.LyricsFailed() || asked != 2 {
		t.Fatalf("failing: loaded %v, failed %v, asked %d times", loaded, p.LyricsFailed(), asked)
	}
	p.LoadLyrics()
	next(t, ch)
	if lines, _ := p.Lyrics(); len(lines) != 1 || p.LyricsFailed() {
		t.Errorf("again: %d lines, failed %v", len(lines), p.LyricsFailed())
	}
}

// A radio whose feed is out of reach at the end of its queue stops for
// that, not as if it had ended, and playing asks it again.
func TestRadioOutOfReach(t *testing.T) {
	_, p := loading(t, nowhere)
	var got func([]ytm.Track, error)
	asked := 0
	p.AttachRadio("fm:DEFAULT", func(g func([]ytm.Track, error)) { asked++; got = g })
	p.at = 1
	p.ended()
	got(nil, ytm.ErrTryAgain)
	if p.Playing() || p.Loading() || p.Err() != locales.ConnectionTrouble() {
		t.Fatalf("out of reach: playing %v, loading %v, %q", p.Playing(), p.Loading(), p.Err())
	}
	was := asked
	p.TogglePlay()
	if !p.Playing() || !p.Loading() || asked != was+1 {
		t.Errorf("played: playing %v, loading %v, asked %d more", p.Playing(), p.Loading(), asked-was)
	}
	got(nil, nil)
	if p.Err() != locales.RadioEnded() {
		t.Errorf("ended: %q", p.Err())
	}
}

// A song that cannot play is passed over, and the listener told which.
func TestSkippedIsTold(t *testing.T) {
	was := fetchLyrics
	defer func() { fetchLyrics = was }()
	fetchLyrics = func(*ytm.Track) (string, string, string, error) { return "", "", "", nil }
	ch, p := loading(t, func(id, level string) (*ytm.Stream, error) { return nil, ytm.ErrUnavailable })
	var told []string
	p.Skipped = func(tr ytm.Track) { told = append(told, tr.ID) }
	p.loadSound(0)
	next(t, ch)
	// The song after it fails too, and its lyrics load.
	next(t, ch)
	next(t, ch)
	if p.at != 1 || len(told) != 1 || told[0] != "1" {
		t.Errorf("at song %d, told of %v", p.at, told)
	}
}
