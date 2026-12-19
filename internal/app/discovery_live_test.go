package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"ytb-music/internal/ytm"
)

// Each market has a browsable chart with a preview and a separate selection
// of editorial playlists. Save their actual layouts when NM_FRAMES is set.
func TestLiveDiscovery(t *testing.T) {
	if os.Getenv("LIVE") == "" {
		t.Skip("needs LIVE")
	}
	a := newTestApp()
	a.regions = map[string]*regionData{}
	for _, region := range regions {
		code := region.code
		charts, err := ytm.ChartsFor(code, false)
		if err != nil || len(charts) == 0 {
			t.Errorf("%s: missing charts", code)
			continue
		}
		picks := editorialMix(regionSources(code), 0)
		if len(picks) == 0 {
			t.Errorf("%s: no editorial playlists", code)
		}
		a.regions[code] = &regionData{charts: charts, playlists: picks[:min(len(picks), 20)], chartsAt: time.Now(), playlistsAt: time.Now()}
		preview, err := ytm.ChartsFor(code, true)
		if err != nil || len(preview) != 1 || len(preview[0].Preview) == 0 {
			t.Errorf("%s: missing home preview", code)
			continue
		}
		t.Logf("%s: %d charts, %d playlists, %s", code, len(charts), len(picks), preview[0].Name)
		if code != "US" {
			a.charts = append(a.charts, preview[0])
		}
	}
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		return
	}
	a.daily, _ = ytm.DailySongs()
	a.featured, _ = ytm.FeaturedPlaylists(30)
	a.discover = editorialMix([]editorialSource{jpop, canto, mando, jrock}, 2026353)
	a.moods = editorialMix([]editorialSource{{"专注", "Focus"}}, 0)
	posts := make(chan func(), 128)
	a.art = newArtCache(func(f func()) { posts <- f })
	save := func(name string, w, h int, dark bool) {
		tt := ui.NewTester(a.view, w, h)
		tt.SetDark(dark)
		tt.Frame()
		for len(a.art.busy) > 0 {
			select {
			case f := <-posts:
				f()
			case <-time.After(30 * time.Second):
				t.Fatal("cover timeout")
			}
		}
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, fmt.Sprintf("%s-%d-%t.png", name, w, dark)))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	save("home", 1180, 780, false)
	save("home", 880, 580, true)
	save("full", 1180, 1640, true)
	if len(a.discover) > 0 {
		id := a.discover[0].ID
		a.loadingPl[id] = true
		a.loadPlaylist(id, true)
		save("loading", 1180, 780, false)
		a.pl.CuePlaylist(id, []ytm.Track{{ID: "sample", Name: "示例曲目"}})
		a.pl.Hold(time.Minute)
		save("playing", 1180, 780, true)
	}
	a.route = route{page: pageCharts}
	for i, r := range regions {
		a.settings.ChartsRegion = r.code
		save(r.code, 1180, 780, i%2 == 1)
	}
}
