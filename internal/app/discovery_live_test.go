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
		artists, err := ytm.ChartArtists(code)
		if err != nil || artists[0].Rank != 1 || artists[0].Avatar == "" {
			t.Errorf("%s: no chart of artists", code)
		}
		t.Logf("%s: %d charts, %d playlists, %d artists, %s", code, len(charts), len(picks), len(artists), preview[0].Name)
		if code != "ZZ" {
			a.charts = append(a.charts, preview[0])
		}
	}
	// The artists leading the charts have a radio, and some a release of
	// this year or the last.
	pools := make([][]ytm.ChartArtist, len(homeRegions))
	for i, code := range homeRegions {
		pools[i], _ = ytm.ChartArtists(code)
	}
	a.topArtists = mixArtists(pools)
	a.releases, a.radios = popular(time.Now())
	if len(a.radios) < popularArtists/2 || len(a.releases) == 0 {
		t.Errorf("%d radios, %d releases", len(a.radios), len(a.releases))
	}
	t.Logf("%d artists, %d releases, %d radios", len(a.topArtists), len(a.releases), len(a.radios))
	if len(a.radios) > 0 {
		tracks, next, err := ytm.MixRadio(a.radios[0].ID, "")
		if err != nil || len(tracks) < 10 || next == "" {
			t.Errorf("%s radio: %d tracks, %v", a.radios[0].Artist.Name, len(tracks), err)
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
	save := func(name string, w, h int, dark bool, prep ...func(*ui.Tester)) {
		tt := ui.NewTester(a.view, w, h)
		tt.SetDark(dark)
		tt.Frame()
		for _, f := range prep {
			f(tt)
		}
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
	save("popular", 1180, 2600, false)
	// A row scrolled sideways, part of a card past the page's start, with
	// the pointer over it, which shows its arrows.
	if st := a.rowScroll["artists"]; st != nil && len(a.topArtists) > 2 {
		st.X = 300
		over := func(tt *ui.Tester) {
			card, _ := tt.Find(a.topArtists[2].Name)
			tt.Move(card.X+card.W/2, card.Y+card.W/2)
			tt.Advance(time.Second)
			tt.Frame()
		}
		save("scrolled", 1180, 1640, false, over)
		save("scrolled", 1180, 1640, true, over)
		st.X = 0
	}
	for _, id := range []string{"artists", "radios"} {
		a.route = route{page: pageShelf, id: id}
		save("shelf-"+id, 1180, 780, id == "radios")
	}
	a.route = route{page: pageHome}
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
