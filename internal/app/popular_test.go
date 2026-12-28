package app

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"ytb-music/internal/ytm"
)

func charted(id string) ytm.ChartArtist {
	return ytm.ChartArtist{ArtistProfile: ytm.ArtistProfile{Artist: ytm.Artist{ID: id, Name: id}, Avatar: "photo of " + id}}
}

// The regions' charts of artists take turns, the first of each before the
// second of any, each artist once, so that every region's first leads.
func TestMixArtists(t *testing.T) {
	pools := [][]ytm.ChartArtist{
		{charted("A"), charted("B"), charted("C")},
		nil,
		{charted("B"), charted("D")},
		{charted("E")},
	}
	var got []string
	for _, ar := range mixArtists(pools) {
		got = append(got, ar.ID)
	}
	if want := []string{"A", "B", "E", "D", "C"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// Of each artist leading the charts, home offers their radio, if their
// page has one, and their newest release, if it came out this year or
// the last and no artist before them had it, credited by the chart's
// name for them.
func TestPopularOf(t *testing.T) {
	release := func(id string, year int) ytm.AlbumProfile {
		return ytm.AlbumProfile{Album: ytm.Album{ID: id}, PublishTime: time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli()}
	}
	with := func(al ytm.AlbumProfile, id, name string) ytm.AlbumProfile {
		al.Artists = []ytm.Artist{{ID: id, Name: name}, {ID: "UCguest", Name: "Guest"}}
		return al
	}
	picks := []ytm.ChartArtist{charted("A"), charted("B"), charted("C")}
	releases, radios := popularOf(picks, []ytm.Highlights{
		{Radio: "RDEMa", Releases: []ytm.AlbumProfile{with(release("together", 2026), "A", "Jay"), release("older", 2020)}},
		{Releases: []ytm.AlbumProfile{release("together", 2026), release("last year", 2025)}},
		{Radio: "RDEMc", Releases: []ytm.AlbumProfile{release("long ago", 2023)}},
	}, 2026)
	var got []string
	for _, al := range releases {
		got = append(got, al.ID)
	}
	if want := []string{"together", "last year"}; !slices.Equal(got, want) {
		t.Errorf("releases %v, want %v", got, want)
	}
	// Their page may name them in another language than the chart.
	if credits := releases[0].ArtistNames(); credits != "A, Guest" {
		t.Errorf("credits %q", credits)
	}
	if len(radios) != 2 || radios[0].ID != "RDEMa" || radios[0].Artist.Name != "A" || radios[0].Photo != "photo of A" || radios[1].ID != "RDEMc" {
		t.Errorf("radios %+v", radios)
	}
}

// A radio's card plays the mix of the artist's radio; while it plays, the
// card opens Now Playing rather than starting it again.
func TestRadioCard(t *testing.T) {
	asked := make(chan string, 4)
	mixRadioFor = func(id, token string) ([]ytm.Track, string, error) {
		asked <- id
		return nil, "", errors.New("offline")
	}
	defer func() { mixRadioFor = ytm.MixRadio }()
	a := newTestApp()
	radio := artistRadio{ID: "RDEMjay", Artist: ytm.Artist{ID: "UCjay", Name: "周杰倫"}}
	a.radios = []artistRadio{radio}
	tt := ui.NewTester(a.view, 1180, 780)
	tt.Frame()
	card, ok := tt.Find("周杰倫 电台")
	if !ok {
		t.Fatal("missing card")
	}
	// Its title, below the tile: the rest of the card, not its button.
	x, y := card.X+card.W/2, card.Y+card.W+16
	tt.ClickAt(x, y)
	tt.Frame()
	select {
	case id := <-asked:
		if id != radio.ID {
			t.Fatalf("asked for %q", id)
		}
	case <-time.After(time.Second):
		t.Fatal("did not ask for the radio")
	}
	name := mixRadio(&radio)
	if a.radioStarting != name || a.route.page != pageHome {
		t.Fatalf("starting %q on %+v", a.radioStarting, a.route)
	}

	a.radioStarting = ""
	a.pl.Cue([]ytm.Track{{ID: "1", Name: "以父之名"}})
	a.pl.AttachRadio(name, func(func([]ytm.Track, error)) {})
	tt.Frame()
	tt.ClickAt(x, y)
	tt.Frame()
	if !a.nowPlaying || len(asked) != 0 || a.pl.Radio() != name {
		t.Fatalf("now playing %v, asked again %d, radio %q", a.nowPlaying, len(asked), a.pl.Radio())
	}
}
