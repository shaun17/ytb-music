package ytm

import (
	"errors"
	"net/url"
	"os"
	"testing"
	"time"
)

// A web client's format plays from its URL with the signature its cipher
// scrambled put back under the name the cipher says, and its n replaced by
// what the player makes of it; a URL with neither is taken as it is.
func TestStreamURL(t *testing.T) {
	solve := func(sig, n string) (string, string, error) { return "un" + sig, "un" + n, nil }
	cipher := url.Values{"s": {"AB=C"}, "sp": {"sig"}, "url": {"https://rr1.googlevideo.com/videoplayback?itag=141&n=xyz&ip=1"}}
	got, err := streamURL(map[string]any{"signatureCipher": cipher.Encode()}, solve)
	if err != nil {
		t.Fatal(err)
	}
	q := mustQuery(t, got)
	if q.Get("sig") != "unAB=C" || q.Get("n") != "unxyz" || q.Get("itag") != "141" || q.Get("ip") != "1" {
		t.Errorf("%s", got)
	}

	got, err = streamURL(map[string]any{"url": "https://rr1.googlevideo.com/videoplayback?itag=141&n=xyz"}, solve)
	if q := mustQuery(t, got); err != nil || q.Get("n") != "unxyz" || q.Has("sig") || q.Has("signature") {
		t.Errorf("%s, %v", got, err)
	}

	plain := "https://rr1.googlevideo.com/videoplayback?itag=140"
	if got, err := streamURL(map[string]any{"url": plain}, solve); err != nil || got != plain {
		t.Errorf("%s, %v", got, err)
	}
}

func mustQuery(t *testing.T, raw string) url.Values {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query()
}

// withSolvers has currentSolver start with no solver, ask version for the
// player's version and make its solver with build, until the test ends.
func withSolvers(t *testing.T, version func() (string, error), build func(string) (*solver, error)) {
	reset := func() {
		solvers.mu.Lock()
		solvers.cur, solvers.checked, solvers.failed, solvers.err = nil, time.Time{}, time.Time{}, nil
		solvers.mu.Unlock()
	}
	reset()
	latestPlayer, makeSolver = version, build
	t.Cleanup(func() {
		latestPlayer, makeSolver = playerVersion, newSolver
		reset()
	})
}

// A solver that could not be made is tried again only after solverRetry.
// It was tried for every song at "exhigh", in seconds and a few hundred MB
// of JavaScriptCore's each, while the solver had fallen behind YouTube's
// player, until the app ran out of memory.
func TestSolverRetry(t *testing.T) {
	made := 0
	withSolvers(t, func() (string, error) { return "e03ac44d", nil }, func(string) (*solver, error) {
		made++
		return nil, errors.New("ytm: the solver fell behind")
	})
	for range 5 {
		if _, err := currentSolver(); err == nil {
			t.Fatal("a solver made of nothing")
		}
	}
	if made != 1 {
		t.Errorf("tried %d times in a row", made)
	}
	solvers.failed = solvers.failed.Add(-solverRetry)
	currentSolver()
	if made != 2 {
		t.Errorf("tried %d times, not again after solverRetry", made)
	}
}

// A new player whose solver cannot be made leaves the solver there is in
// use.
func TestSolverKeptWhenNewFails(t *testing.T) {
	withSolvers(t, func() (string, error) { return "new", nil }, func(string) (*solver, error) {
		return nil, errors.New("ytm: the solver fell behind")
	})
	old := &solver{id: "old"}
	solvers.cur = old
	if s, err := currentSolver(); s != old || err != nil {
		t.Errorf("got %v, %v", s, err)
	}
}

// The solver works out the player YouTube serves now, and unscrambles a
// signature and an n with it. When it fails, a newer release of ejs likely
// doesn't. It runs only when LIVE is set.
func TestLiveSolver(t *testing.T) {
	if os.Getenv("LIVE") == "" {
		t.Skip("set LIVE to call YouTube")
	}
	id, err := playerVersion()
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	s, err := newSolver(id)
	if err != nil {
		t.Fatalf("player %s: %v", id, err)
	}
	defer s.ctx.Close()
	t.Logf("player %s, sts %d, worked out in %v", id, s.sts, time.Since(start))
	const sig, n = "AOq0QJ8wRAIgXmPlOPSBkkUs1bYFYlJCfe29xx8j7v1pDL0QwbdV96sCIEzpWqMGkFR20CFOg51Tp-7vj_EMu-m37KtXJ2OySqa0q", "YaJbqSxs0EY7ZsCpg"
	gotSig, gotN, err := s.solve(sig, n)
	if err != nil || gotSig == "" || gotSig == sig || gotN == "" || gotN == n {
		t.Errorf("sig %q, n %q, %v", gotSig, gotN, err)
	}
}
