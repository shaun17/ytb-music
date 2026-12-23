package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"

	"ytb-music/internal/ytm"
)

// The home page shows at once as the app opens: what it showed last time,
// kept in home.json, while what is new loads behind it. Beside it, the
// visitorData YouTube knows the app by, which would otherwise cost a round
// trip before the first request.

// homeVersion is of what home.json keeps: an older one, of other charts, is
// not shown.
const homeVersion = 3

type homeCache struct {
	Version int    `json:"version"`
	Account string `json:"account,omitempty"`
	// Language is the app's as it was kept: its titles are in it.
	Language string             `json:"language"`
	Discover []ytm.Playlist     `json:"discover,omitempty"`
	Moods    []ytm.Playlist     `json:"moods,omitempty"`
	At       time.Time          `json:"at"`
	SignedIn bool               `json:"signedIn"`
	Featured []ytm.Playlist     `json:"featured"`
	Albums   []ytm.AlbumProfile `json:"albums,omitempty"`
	Charts   []cachedChart      `json:"charts"`
	Daily    []ytm.Track        `json:"daily"`
	// The popular shelves, which an older home.json goes without.
	Artists  []ytm.ChartArtist  `json:"artists,omitempty"`
	Releases []ytm.AlbumProfile `json:"releases,omitempty"`
	Radios   []artistRadio      `json:"radios,omitempty"`
	Visitor  string             `json:"visitor,omitempty"`
	// VisitorAt is when the visitorData was fetched.
	VisitorAt time.Time `json:"visitorAt"`
}

// cachedChart is a chart with its preview, which Playlist leaves out of
// its JSON.
type cachedChart struct {
	ytm.Playlist
	Preview []ytm.ChartLine `json:"preview"`
}

// homeCacheLife is how old what the home page showed may be to show again:
// older, the page waits for what is new, as on a first run.
const homeCacheLife = 7 * 24 * time.Hour

func homeCachePath() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "home.json"), nil
}

// loadHomeCache shows what the home page showed last time, for whoever
// listens as it was, and has requests carry the visitorData kept.
func (a *app) loadHomeCache(signedIn bool) {
	path, err := homeCachePath()
	if err != nil {
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var hc homeCache
	if json.Unmarshal(b, &hc) != nil {
		return
	}
	ytm.SetVisitorData(hc.Visitor, hc.VisitorAt)
	if !hc.fits(signedIn) {
		return
	}
	if signedIn {
		// Do not show the last listener's recommendations until the
		// account request confirms who owns the current session.
		a.cachedHome = &hc
		return
	}
	a.restoreHome(&hc)
}

// fits tells whether what was kept may show again: recent, for a listener
// signed in or out as now, and titled in the app's language.
func (hc *homeCache) fits(signedIn bool) bool {
	return hc.Version == homeVersion && time.Since(hc.At) <= homeCacheLife && hc.SignedIn == signedIn && hc.Language == i18n.Locale()
}

func (a *app) restoreHome(hc *homeCache) {
	if hc.SignedIn && (a.profile == nil || hc.Account == "" || hc.Account != a.profile.UserID) {
		return
	}
	if len(a.featured) == 0 {
		a.featured = hc.Featured
	}
	if len(a.homeAlbums) == 0 {
		a.homeAlbums = hc.Albums
	}
	if len(a.daily) == 0 {
		a.daily = hc.Daily
	}
	if len(a.discover) == 0 {
		a.discover = hc.Discover
	}
	if len(a.moods) == 0 {
		a.moods = hc.Moods
	}
	if len(a.topArtists) == 0 {
		a.topArtists = hc.Artists
	}
	if len(a.releases) == 0 {
		a.releases = hc.Releases
	}
	if len(a.radios) == 0 {
		a.radios = hc.Radios
	}
	if len(a.charts) == 0 {
		for _, c := range hc.Charts {
			c.Playlist.Preview = c.Preview
			a.charts = append(a.charts, c.Playlist)
		}
	}
}

// saveHomeCache keeps what the home page shows, on a goroutine.
func (a *app) saveHomeCache() {
	hc := homeCache{Version: homeVersion, Language: a.homeLanguage, At: a.homeAt, SignedIn: a.homeSignedIn, Featured: a.featured, Albums: a.homeAlbums, Daily: a.daily, Discover: a.discover, Moods: a.moods,
		Artists: a.topArtists, Releases: a.releases, Radios: a.radios}
	if hc.SignedIn {
		if a.profile == nil || a.profile.UserID == "" {
			return
		}
		hc.Account = a.profile.UserID
	}
	hc.Visitor, hc.VisitorAt = ytm.VisitorData()
	hc.Charts = make([]cachedChart, len(a.charts))
	for i, c := range a.charts {
		hc.Charts[i] = cachedChart{Playlist: c, Preview: c.Preview}
	}
	go func() {
		b, err := json.Marshal(hc)
		if err != nil {
			return
		}
		path, err := homeCachePath()
		if err != nil {
			return
		}
		if os.WriteFile(path+".part", b, 0o600) == nil {
			os.Rename(path+".part", path)
		}
	}()
}
