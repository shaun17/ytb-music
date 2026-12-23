package app

import (
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/i18n"

	"ytb-music/internal/ytm"
	"ytb-music/locales"
)

var regions = []struct {
	code  string
	title func() string
}{
	{"JP", locales.RegionJapan}, {"HK", locales.RegionHongKong}, {"TW", locales.RegionTaiwan}, {"US", locales.RegionUnitedStates}, {"ZZ", locales.RegionGlobal},
}

func (a *app) selectedRegion() int {
	for i, r := range regions {
		if r.code == a.settings.ChartsRegion {
			return i
		}
	}
	return 0
}

// editorialSource is where editorial playlists come from: a genre, by its
// title in Chinese (ytm.EditorialPlaylists), or else a search.
type editorialSource struct{ genre, query string }

var (
	jpop  = editorialSource{"日本流行音乐", "J-Pop"}
	canto = editorialSource{"", "Cantopop"}
	mando = editorialSource{"", "Mandopop"}
	jrock = editorialSource{"", "J-Rock"}
)

func regionSources(code string) []editorialSource {
	switch code {
	case "JP":
		return []editorialSource{jpop, jrock, {"", "Anime"}}
	case "HK":
		return []editorialSource{canto, {"", "粤语"}}
	case "TW":
		return []editorialSource{mando, {"", "华语流行"}}
	case "US":
		return []editorialSource{{"", "American Pop"}, {"", "American Country"}, {"", "American Rock"}}
	default:
		return []editorialSource{{"", "Global Hits"}, {"", "Global Pop"}}
	}
}

func moodSource(at time.Time) editorialSource {
	switch h := at.Hour(); {
	case h >= 6 && h < 10:
		return editorialSource{"通勤", "Morning music"}
	case h >= 10 && h < 18:
		return editorialSource{"专注", "Focus"}
	case h >= 18 && h < 23:
		return editorialSource{"放松", "Chill"}
	default:
		return editorialSource{"助眠", "Sleep"}
	}
}

// Search returns adjacent genres and artist collections even in the
// editorial stream. Only label a list with a language its title supports.
func (src editorialSource) relevant(title string) bool {
	var terms []string
	switch src.query {
	case "Cantopop", "粤语":
		terms = []string{"canto", "粤语", "粵語", "广东歌", "廣東歌", "カントポップ", "香港ポップ"}
	case "Mandopop", "华语流行":
		terms = []string{"mando", "华语", "華語", "国语", "國語", "マンドポップ"}
	case "J-Rock":
		terms = []string{"j-rock", "japanese rock", "日本摇滚", "日本搖滾", "邦ロック"}
	case "Anime":
		terms = []string{"anime", "anison", "动漫", "動漫", "動畫", "アニメ"}
	case "American Country":
		terms = []string{"country", "乡村", "鄉村", "カントリー", "美国", "美國"}
	case "American Rock":
		terms = []string{"rock", "摇滚", "搖滾", "ロック", "美国", "美國"}
	case "American Pop":
		terms = []string{"pop", "流行", "ポップ", "美国", "美國"}
	default:
		return true
	}
	title = strings.ToLower(title)
	for _, term := range terms {
		if strings.Contains(title, term) {
			return true
		}
	}
	return false
}

// hiddenWords are the words of text, which the listener separates with
// commas, in lower case.
func hiddenWords(text string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return strings.ContainsRune(",，、;；\n", r) }) {
		if w = strings.TrimSpace(w); w != "" {
			out = append(out, w)
		}
	}
	return out
}

// hasWord reports whether title has one of words, whatever its case. A
// word in Latin letters is not found within a longer one: "pop" is in
// "J-Pop" but not in "Popular".
func hasWord(title string, words []string) bool {
	title = strings.ToLower(title)
	letter := func(b byte) bool { return b >= 'a' && b <= 'z' }
	for _, w := range words {
		for from := 0; ; {
			i := strings.Index(title[from:], w)
			if i < 0 {
				break
			}
			start, end := from+i, from+i+len(w)
			if !(start > 0 && letter(title[start-1]) && letter(w[0])) &&
				!(end < len(title) && letter(title[end]) && letter(w[len(w)-1])) {
				return true
			}
			from = end
		}
	}
	return false
}

// without returns the items whose name has none of words.
func without[T any](items []T, words []string, name func(*T) string) []T {
	if len(words) == 0 {
		return items
	}
	var out []T
	for i := range items {
		if !hasWord(name(&items[i]), words) {
			out = append(out, items[i])
		}
	}
	return out
}

// hide leaves out of a shelf what its names say the listener chose not to
// see on home (settings.HomeHidden).
func (s homeShelf) hide(words []string) homeShelf {
	s.lists = without(s.lists, words, func(pl *ytm.Playlist) string { return pl.Name })
	s.albums = without(s.albums, words, func(al *ytm.AlbumProfile) string {
		name := al.Name
		for _, ar := range al.Artists {
			name += "\n" + ar.Name
		}
		return name
	})
	s.artists = without(s.artists, words, func(ar *ytm.ChartArtist) string { return ar.Name })
	s.radios = without(s.radios, words, func(r *artistRadio) string { return r.Artist.Name })
	return s
}

// Preserve the order within each source regardless of network completion.
// Keep the pools separate until rotation so a large source cannot crowd
// the others out of the first row.
func editorialMix(sources []editorialSource, day int) []ytm.Playlist {
	pools := make([][]ytm.Playlist, len(sources))
	var wg sync.WaitGroup
	for i, src := range sources {
		wg.Go(func() {
			lists, _ := ytm.EditorialPlaylists(src.genre, src.query)
			for _, pl := range lists {
				if src.relevant(pl.Name) {
					pools[i] = append(pools[i], pl)
				}
			}
		})
	}
	wg.Wait()
	return mixPlaylists(pools, day)
}

func mixPlaylists(pools [][]ytm.Playlist, day int) []ytm.Playlist {
	var result []ytm.Playlist
	seen := map[string]bool{}
	for n := 0; ; n++ {
		done := true
		for _, pool := range pools {
			if n >= len(pool) {
				continue
			}
			done = false
			pl := pool[(n+day)%len(pool)]
			if pl.ID != "" && !seen[pl.ID] {
				seen[pl.ID] = true
				result = append(result, pl)
			}
		}
		if done {
			return result
		}
	}
}

// Keep only the items actually visible above a shelf out of its preview.
// The full catalogue remains available from the shelf's own page.
func takePlaylists(lists []ytm.Playlist, seen map[string]bool, limit int) []ytm.Playlist {
	var out []ytm.Playlist
	for _, pl := range lists {
		if len(out) == limit {
			break
		}
		if pl.ID == "" || seen[pl.ID] {
			continue
		}
		seen[pl.ID] = true
		out = append(out, pl)
	}
	return out
}

type regionData struct {
	charts, playlists               []ytm.Playlist
	loadingCharts, loadingPlaylists bool
	chartsAt, playlistsAt           time.Time
}

func (a *app) loadRegion(code string) {
	if a.regions == nil {
		a.regions = make(map[string]*regionData)
	}
	d := a.regions[code]
	if d == nil {
		d = &regionData{}
		a.regions[code] = d
	}
	const lifetime = 30 * time.Minute
	if !d.loadingCharts && time.Since(d.chartsAt) >= lifetime {
		d.loadingCharts = true
		go func() {
			charts, err := ytm.ChartsFor(code, false)
			a.post(func() {
				d.loadingCharts = false
				if err == nil {
					d.charts, d.chartsAt = charts, time.Now()
				}
			})
		}()
	}
	if !d.loadingPlaylists && time.Since(d.playlistsAt) >= lifetime {
		d.loadingPlaylists = true
		go func() {
			lists := editorialMix(regionSources(code), 0)
			a.post(func() {
				d.loadingPlaylists = false
				if len(lists) > 0 {
					d.playlists, d.playlistsAt = lists[:min(20, len(lists))], time.Now()
				}
			})
		}()
	}
}

func (a *app) homeEmpty() bool {
	return len(a.featured)+len(a.homeAlbums)+len(a.daily)+len(a.charts)+len(a.discover)+len(a.moods)+
		len(a.topArtists)+len(a.releases)+len(a.radios) == 0
}

func (a *app) loadHome() {
	a.homeGen++
	gen := a.homeGen
	at := time.Now()
	a.homeAt = at
	a.homeLoading, a.homeErr = true, ""
	a.homeSignedIn = ytm.SignedIn()
	a.homeLanguage = i18n.Locale()
	var pending int
	load := func(fetch func() func()) {
		pending++
		go func() {
			apply := fetch()
			a.post(func() {
				if a.homeGen != gen {
					return
				}
				apply()
				pending--
				if pending > 0 {
					return
				}
				a.homeLoading = false
				if a.homeEmpty() {
					a.homeErr = locales.HomeOffline()
					return
				}
				a.saveHomeCache()
			})
		}()
	}
	load(func() func() {
		if first, err := ytm.FeaturedPlaylistsFirst(30); err == nil && len(first) > 0 {
			a.post(func() {
				if a.homeGen == gen && len(a.featured) == 0 {
					a.featured = first
				}
			})
		}
		lists, _ := ytm.FeaturedPlaylists(30)
		return func() {
			if len(lists) > 0 {
				a.featured = lists
			}
		}
	})
	load(func() func() {
		albums, _ := ytm.FeaturedAlbums(30)
		return func() {
			if len(albums) > 0 {
				a.homeAlbums = albums
			}
		}
	})
	load(func() func() {
		tracks, _ := ytm.DailySongs()
		return func() {
			if len(tracks) > 0 {
				a.daily = tracks
			}
		}
	})
	day := at.Year()*1000 + at.YearDay()
	load(func() func() {
		lists := editorialMix([]editorialSource{jpop, canto, mando, jrock}, day)
		return func() {
			if len(lists) > 0 {
				a.discover = lists
			}
		}
	})
	load(func() func() {
		lists := editorialMix([]editorialSource{moodSource(at)}, day)
		return func() {
			if len(lists) > 0 {
				a.moods = lists
			}
		}
	})
	// A slow region cannot delay the first available Top 3. Its artists
	// come on the same page, but take the place of those home showed
	// last only once every region answered, not to churn the row.
	slots := make([]ytm.Playlist, len(homeRegions))
	pools := make([][]ytm.ChartArtist, len(homeRegions))
	answered := 0
	for i, code := range homeRegions {
		load(func() func() {
			list, _ := ytm.ChartsFor(code, true)
			artists, _ := ytm.ChartArtists(code)
			return func() {
				answered++
				if len(list) > 0 {
					slots[i] = list[0]
					a.charts = takePlaylists(slots, map[string]bool{}, len(slots))
				}
				pools[i] = artists
				if mixed := mixArtists(pools); len(mixed) > 0 && (len(a.topArtists) == 0 || answered == len(pools)) {
					a.topArtists = mixed
				}
			}
		})
	}
	load(func() func() {
		releases, radios := popular(at)
		return func() {
			if len(releases) > 0 {
				a.releases = releases
			}
			if len(radios) > 0 {
				a.radios = radios
			}
		}
	})
}

// homeRegions are the regions whose charts home mixes. The global chart
// (ZZ) is on the charts page.
var homeRegions = []string{"JP", "HK", "TW", "US"}

// mixArtists takes the artists of the regions' charts in turns, the
// first of each before the second of any, each artist once: home leads
// with every region's first.
func mixArtists(pools [][]ytm.ChartArtist) []ytm.ChartArtist {
	var out []ytm.ChartArtist
	seen := map[string]bool{}
	for n := 0; ; n++ {
		done := true
		for _, pool := range pools {
			if n >= len(pool) {
				continue
			}
			done = false
			if ar := pool[n]; ar.ID != "" && !seen[ar.ID] {
				seen[ar.ID] = true
				out = append(out, ar)
			}
		}
		if done {
			return out
		}
	}
}

// artistRadio is an artist's radio, which home offers: the mix it plays
// (RDEM…), whose it is, and their photo.
type artistRadio struct {
	ID     string     `json:"id"`
	Artist ytm.Artist `json:"artist"`
	Photo  string     `json:"photo"`
}

// popularArtists is how many of the artists leading the charts home
// shows the releases and radios of: a request for each.
const popularArtists = 12

// popular returns the newest releases and the radios of the artists
// leading the charts home mixes, the first of them first.
func popular(at time.Time) ([]ytm.AlbumProfile, []artistRadio) {
	pools := make([][]ytm.ChartArtist, len(homeRegions))
	var wg sync.WaitGroup
	for i, code := range homeRegions {
		wg.Go(func() { pools[i], _ = ytm.ChartArtists(code) })
	}
	wg.Wait()
	picks := mixArtists(pools)
	picks = picks[:min(popularArtists, len(picks))]
	highlights := make([]ytm.Highlights, len(picks))
	for i, ar := range picks {
		wg.Go(func() { highlights[i], _ = ytm.ArtistHighlights(ar.ID) })
	}
	wg.Wait()
	return popularOf(picks, highlights, at.Year())
}

// popularOf returns, for each artist of picks, their newest release, if
// it came out this year or the last, and their radio, by their
// highlights. Their page dates a release by its year alone.
func popularOf(picks []ytm.ChartArtist, highlights []ytm.Highlights, year int) (releases []ytm.AlbumProfile, radios []artistRadio) {
	seen := map[string]bool{}
	for i, ar := range picks {
		h := highlights[i]
		if h.Radio != "" {
			radios = append(radios, artistRadio{ID: h.Radio, Artist: ar.Artist, Photo: ar.Avatar})
		}
		for _, al := range h.Releases {
			if al.PublishTime == 0 || time.UnixMilli(al.PublishTime).UTC().Year() < year-1 {
				break
			}
			if !seen[al.ID] {
				seen[al.ID] = true
				// Named as the chart names them, in the language of home,
				// where their page may name them in the app's.
				al.Artists = slices.Clone(al.Artists)
				for j := range al.Artists {
					if al.Artists[j].ID == ar.ID {
						al.Artists[j].Name = ar.Name
					}
				}
				releases = append(releases, al)
				break
			}
		}
	}
	return releases, radios
}

func (a *app) freshenHome() {
	now := time.Now()
	if !a.homeLoading && !a.homeAt.IsZero() && (dailyRenewed(a.homeAt, now) || moodSource(a.homeAt) != moodSource(now)) {
		a.loadHome()
	}
}

func dailyRenewed(loaded, now time.Time) bool {
	previous := loaded.In(now.Location())
	return previous.Year() != now.Year() || previous.YearDay() != now.YearDay()
}
