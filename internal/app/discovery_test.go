package app

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"

	"ytb-music/internal/ytm"
)

// Duplicate sources must not push other languages out of the visible row.
func TestDiscoveryRotation(t *testing.T) {
	pools := [][]ytm.Playlist{{{ID: "a"}, {ID: "b"}}, nil, {{ID: "a"}, {ID: "c"}}, {{ID: "d"}}}
	first := mixPlaylists(pools, 0)
	if len(first) != 4 || first[1].ID != "d" || !reflect.DeepEqual(first, mixPlaylists(pools, 0)) || mixPlaylists(pools, 1)[0].ID == first[0].ID {
		t.Fatal("unstable or incomplete rotation")
	}
	seen := map[string]bool{"a": true}
	one := takePlaylists(first, seen, 2)
	two := takePlaylists(first, seen, 3)
	if len(one) != 2 || len(two) != 1 || two[0].ID != "c" {
		t.Fatal("a hidden card was counted as shown")
	}
}

// Home leaves out what has a word the listener hides in its name, whatever
// its case and the commas between the words, but not a longer word.
func TestHomeHidden(t *testing.T) {
	a := newTestApp()
	a.featured = []ytm.Playlist{{ID: "1", Name: "Party REMIX"}, {ID: "2", Name: "Remixed"}, {ID: "3", Name: "晨间健身歌单"}}
	a.homeAlbums = []ytm.AlbumProfile{{ID: "4", Name: "Album", Artists: []ytm.Artist{{Name: "Remix"}}}}
	count := func() (n int) {
		for _, s := range a.homeShelves() {
			n += s.len()
		}
		return n
	}
	for hidden, want := range map[string]int{"": 4, " ，, ": 4, "remix": 2, "健身， remix": 1} {
		a.settings.HomeHidden = hidden
		if got := count(); got != want {
			t.Errorf("hiding %q leaves %d, want %d", hidden, got, want)
		}
	}
}

// The cached recommendations of another signed-in account must stay hidden.
func TestDiscoveryCacheOwner(t *testing.T) {
	a := newTestApp()
	cache := &homeCache{SignedIn: true, Account: "A", Featured: []ytm.Playlist{{ID: "private"}}, Charts: []cachedChart{{Playlist: ytm.Playlist{ID: "chart"}, Preview: []ytm.ChartLine{{First: "song"}}}}}
	a.restoreHome(cache)
	if !a.homeEmpty() {
		t.Fatal("shown before sign-in")
	}
	a.profile = &ytm.Profile{UserID: "B"}
	a.restoreHome(cache)
	if !a.homeEmpty() {
		t.Fatal("shown to another account")
	}
	a.profile.UserID = "A"
	a.restoreHome(cache)
	if len(a.featured) != 1 || len(a.charts) != 1 || len(a.charts[0].Preview) != 1 {
		t.Fatal("owner lost the cached feed")
	}
}

// Switching back to a loaded region keeps its cards usable without a reload.
func TestDiscoveryRegions(t *testing.T) {
	a := newTestApp()
	a.route = route{page: pageCharts}
	a.regions = map[string]*regionData{}
	for _, r := range regions {
		list := ytm.Playlist{ID: r.code, Name: r.title() + "热歌"}
		a.playlists[r.code] = &list
		a.regions[r.code] = &regionData{charts: []ytm.Playlist{list}, chartsAt: time.Now(), playlistsAt: time.Now()}
	}
	tt := ui.NewTester(a.view, 880, 580)
	tt.Frame()
	for _, i := range []int{1, 2, 1} {
		r := regions[i]
		if err := tt.Click(r.title()); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		d := a.regions[r.code]
		if a.settings.ChartsRegion != r.code || d.loadingCharts || d.loadingPlaylists {
			t.Fatalf("failed to reuse %s", r.code)
		}
	}
	if err := tt.Click("香港热歌"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route != (route{page: pagePlaylist, id: "HK"}) {
		t.Fatalf("opened %+v", a.route)
	}
}

// Going back from a full shelf restores the home scroll offset.
func TestDiscoveryBack(t *testing.T) {
	a := newTestApp()
	a.profile = &ytm.Profile{UserID: "A"}
	for i := range 12 {
		a.featured = append(a.featured, ytm.Playlist{ID: fmt.Sprint(i), Name: "当季"})
		a.discover = append(a.discover, ytm.Playlist{ID: fmt.Sprint(20 + i), Name: "流行"})
		a.moods = append(a.moods, ytm.Playlist{ID: fmt.Sprint(40 + i), Name: "放松"})
	}
	tt := ui.NewTester(a.view, 880, 580)
	tt.Frame()
	tt.Scroll(600, 350, 0, 200)
	tt.Advance(time.Second)
	tt.Frame()
	before := a.pageScroll.Y
	if before <= 0 {
		t.Fatal("home did not scroll")
	}
	if err := tt.Click("查看全部 发现好音乐"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route != (route{page: pageShelf, id: "discover"}) {
		t.Fatalf("opened %+v", a.route)
	}
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if a.route.page != pageHome || a.pageScroll.Y != before {
		t.Fatalf("returned to %+v at %v, want %v", a.route, a.pageScroll.Y, before)
	}
}

// A play click used to be lost while the playlist detail request was in flight.
func TestDiscoveryPendingPlay(t *testing.T) {
	a := newTestApp()
	a.featured = []ytm.Playlist{{ID: "A", Name: "晨光"}, {ID: "B", Name: "晚风"}}
	a.loadingPl["A"], a.loadingPl["B"] = true, true
	tt := ui.NewTester(a.view, 1180, 780)
	tt.Frame()
	for _, list := range a.featured {
		card, ok := tt.Find(list.Name)
		if !ok {
			t.Fatal("missing card")
		}
		// The play button is in the middle of the square cover.
		x, y := card.X+card.W/2, card.Y+card.W/2
		tt.Move(x, y)
		tt.Advance(time.Second)
		tt.Frame()
		tt.ClickAt(x, y)
		tt.Move(10, 10)
		tt.Frame()
		if !a.waitingFor(list.ID) || a.route.page != pageHome {
			t.Fatalf("did not queue %s on home", list.ID)
		}
	}
	a.playlistArrived("A", &ytm.Playlist{ID: "A", Tracks: []ytm.Track{{ID: "stale"}}}, nil)
	if a.pl.Current() != nil || !a.waitingFor("B") || a.playlists["A"] == nil {
		t.Fatal("earlier response stole playback")
	}
	a.playlistArrived("B", nil, errors.New("offline"))
	if a.toast == "" || a.waitingFor("B") || a.loadingPl["B"] {
		t.Fatal("did not report failure and allow retry")
	}
}

// A cover for the active playlist pauses and resumes without jumping back to its first track.
func TestDiscoveryToggle(t *testing.T) {
	a := newTestApp()
	a.featured = []ytm.Playlist{{ID: "A", Name: "晨光"}}
	a.pl.CuePlaylist("A", []ytm.Track{{ID: "shared"}, {ID: "second"}})
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	out.Play()
	defer out.Close()
	a.pl.Attach(out)
	tt := ui.NewTester(a.view, 1180, 780)
	tt.Frame()
	for _, label := range []string{"暂停 晨光", "继续播放 晨光"} {
		was := a.pl.Playing()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if a.pl.Playing() == was || a.pl.Loading() || a.route.page != pageHome || !a.pl.Ready() {
			t.Fatal("replaced playback instead of toggling")
		}
	}
}

// A later queue starting with the very same track must win over a delayed playlist response.
func TestDiscoveryReplacedQueue(t *testing.T) {
	a := newTestApp()
	a.loadingPl["early"] = true
	a.loadPlaylist("early", true)
	a.pl.CuePlaylist("later", []ytm.Track{{ID: "same"}, {ID: "new"}})
	a.playlistArrived("early", &ytm.Playlist{ID: "early", Tracks: []ytm.Track{{ID: "same"}, {ID: "old"}}}, nil)
	if a.pl.PlaylistID() != "later" || a.pl.Queue()[1].ID != "new" || a.waitingFor("early") {
		t.Fatal("played the wrong list")
	}
	s, ok := a.pl.Session()
	if !ok || s.PlaylistID != "later" {
		t.Fatal("session lost the queue's source")
	}
}

// The official Cantonese results also included Mandarin collections and unrelated artist profiles.
func TestDiscoveryLanguage(t *testing.T) {
	if canto.relevant("Presenting Fish Leong") || canto.relevant("华语金曲重温") || !canto.relevant("Canto Flow") || !canto.relevant("经典粵語情歌") {
		t.Fatal("wrong language in Cantonese picks")
	}
}

// An album on home, from its shelf as from the shelf's page, opens the
// album's page rather than the playlist it plays as.
func TestHomeAlbumOpensAlbum(t *testing.T) {
	defer func(f func(string) (*ytm.AlbumProfile, error)) { albumDetail = f }(albumDetail)
	albumDetail = func(id string) (*ytm.AlbumProfile, error) {
		return &ytm.AlbumProfile{Album: ytm.Album{ID: id, Name: "专辑"}}, nil
	}
	a := newTestApp()
	a.profile = &ytm.Profile{UserID: "A"}
	a.featured = []ytm.Playlist{{ID: "P", Name: "晨光"}}
	for i := range 12 {
		a.homeAlbums = append(a.homeAlbums, ytm.AlbumProfile{Album: ytm.Album{ID: fmt.Sprint("MPREb_", i), Name: fmt.Sprint("专辑 ", i)}})
	}
	tt := ui.NewTester(a.view, 1180, 1100)
	tt.Frame()
	if err := tt.Click("专辑 1"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route != (route{page: pageAlbum, id: "MPREb_1"}) {
		t.Fatalf("opened %+v from home", a.route)
	}
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if err := tt.Click("查看全部 推荐专辑"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if err := tt.Click("专辑 11"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route != (route{page: pageAlbum, id: "MPREb_11"}) {
		t.Fatalf("opened %+v from the shelf", a.route)
	}
}

// A row of home scrolls sideways, under the pointer and a page at a time
// by the arrows that show over it, those that way it goes on, bringing in
// the cards past the page as it goes; up and down over it, the wheel
// scrolls home instead.
func TestHomeRowScrolls(t *testing.T) {
	a := newTestApp()
	a.profile = &ytm.Profile{UserID: "A"}
	for i := range 20 {
		a.featured = append(a.featured, ytm.Playlist{ID: fmt.Sprint(i), Name: fmt.Sprint("歌单 ", i)})
		a.discover = append(a.discover, ytm.Playlist{ID: fmt.Sprint(20 + i), Name: "流行"})
		a.moods = append(a.moods, ytm.Playlist{ID: fmt.Sprint(40 + i), Name: "放松"})
	}
	tt := ui.NewTester(a.view, 1180, 780)
	tt.Frame()
	first, ok := tt.Find("歌单 0")
	if !ok {
		t.Fatal("missing card")
	}
	if _, ok := tt.Find("歌单 9"); ok {
		t.Fatal("built a card far past the page")
	}
	at := func(name string) float32 {
		t.Helper()
		card, ok := tt.Find(name)
		if !ok {
			t.Fatalf("%s not built", name)
		}
		return card.X
	}
	arrows := func() (back, next bool) {
		_, back = tt.Find("向左滚动 为你推荐")
		_, next = tt.Find("向右滚动 为你推荐")
		return back, next
	}
	if back, next := arrows(); back || next {
		t.Fatal("arrows away from the row")
	}
	tt.Move(first.X+first.W/2, first.Y+first.W/2)
	tt.Advance(time.Second)
	tt.Frame()
	if back, next := arrows(); back || !next {
		t.Fatalf("over the row at its start: back %v, next %v", back, next)
	}
	// Four cards across the page: the arrow brings the fifth to the first's place.
	if err := tt.Click("向右滚动 为你推荐"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if x := at("歌单 4"); x < first.X-0.5 || x > first.X+0.5 {
		t.Fatalf("paged to %v, want the fifth card at %v", x, first.X)
	}
	if err := tt.Click("向左滚动 为你推荐"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if x := at("歌单 0"); x < first.X-0.5 || x > first.X+0.5 {
		t.Fatalf("paged back to %v", x)
	}
	tt.Move(first.X+first.W/2, 5)
	tt.Advance(time.Second)
	tt.Frame()
	if back, next := arrows(); back || next {
		t.Fatal("arrows stayed as the pointer left")
	}

	row := a.rowScroll["featured"]
	cx, cy := first.X+first.W/2, first.Y+first.W/2
	tt.Scroll(cx, cy, 0, 200)
	tt.Advance(time.Second)
	tt.Frame()
	if a.pageScroll.Y <= 0 || row.X != 0 {
		t.Fatalf("wheel down: home at %v, row at %v", a.pageScroll.Y, row.X)
	}
	card, _ := tt.Find("歌单 1")
	tt.Scroll(card.X+card.W/2, card.Y+card.W/2, 600, 0)
	tt.Advance(time.Second)
	tt.Frame()
	if row.X <= 0 {
		t.Fatal("did not scroll sideways")
	}
	at("歌单 9")
}

// The covers of a row of home are level, whether the names under them take
// one line or two: the row centered its cards, so the cover over a short
// name sat lower than those beside it.
func TestHomeRowCoversLevel(t *testing.T) {
	a := newTestApp()
	a.profile = &ytm.Profile{UserID: "A"}
	const long = "那些年我们一起听过的经典老歌大合集第一辑完整版收藏"
	a.featured = []ytm.Playlist{{ID: "A", Name: "晨光"}, {ID: "B", Name: "歌单 " + long}}
	a.homeAlbums = []ytm.AlbumProfile{{Album: ytm.Album{ID: "C", Name: "晚风"}}, {Album: ytm.Album{ID: "D", Name: "专辑 " + long}}}
	tt := ui.NewTester(a.view, 1180, 1100)
	tt.Frame()
	for _, row := range [][2]string{{"晨光", "歌单 " + long}, {"晚风", "专辑 " + long}} {
		short, ok := tt.Find(row[0])
		wrapped, found := tt.Find(row[1])
		if !ok || !found {
			t.Fatal("missing card")
		}
		if d := short.Y - wrapped.Y; d < -0.5 || d > 0.5 {
			t.Errorf("%s is at %v, the card beside it at %v", row[0], short.Y, wrapped.Y)
		}
	}
}

// A touchpad's scrolling over a row keeps to the way it began: fingers
// going up and down drifted sideways enough to scroll the row, which took
// the scrolling from home, so home stalled and the row shook.
func TestHomeRowAxisLock(t *testing.T) {
	a := newTestApp()
	a.profile = &ytm.Profile{UserID: "A"}
	for i := range 20 {
		a.featured = append(a.featured, ytm.Playlist{ID: fmt.Sprint(i), Name: fmt.Sprint("歌单 ", i)})
		a.discover = append(a.discover, ytm.Playlist{ID: fmt.Sprint(20 + i), Name: "流行"})
		a.moods = append(a.moods, ytm.Playlist{ID: fmt.Sprint(40 + i), Name: "放松"})
	}
	tt := ui.NewTester(a.view, 1180, 780)
	tt.Frame()
	card, ok := tt.Find("歌单 1")
	if !ok {
		t.Fatal("missing card")
	}
	x, y := card.X+card.W/2, card.Y+card.W/2
	row := a.rowScroll["featured"]
	for range 5 {
		tt.Scroll(x, y, 3, 20)
		tt.Frame()
	}
	if row.X != 0 || a.pageScroll.Y != 100 {
		t.Fatalf("up and down: row at %v, home at %v, want 0 and 100", row.X, a.pageScroll.Y)
	}

	tt.Advance(time.Second)
	tt.Frame()
	card, _ = tt.Find("歌单 1")
	x, y = card.X+card.W/2, card.Y+card.W/2
	for range 5 {
		tt.Scroll(x, y, 40, 3)
		tt.Frame()
	}
	if row.X != 200 || a.pageScroll.Y != 100 {
		t.Fatalf("sideways: row at %v, home at %v, want 200 and 100", row.X, a.pageScroll.Y)
	}
}
