package app

import (
	"strings"
	"sync"
	"time"

	"ytb-music/internal/ytm"
)

var regions = []struct{ code, title string }{
	{"JP", "日本"}, {"HK", "香港"}, {"TW", "台湾"}, {"US", "美国"}, {"ZZ", "全球"},
}

func (a *app) selectedRegion() int {
	for i, r := range regions {
		if r.code == a.settings.ChartsRegion {
			return i
		}
	}
	return 0
}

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
		terms = []string{"canto", "粤语", "粵語", "广东歌", "廣東歌"}
	case "Mandopop", "华语流行":
		terms = []string{"mando", "华语", "華語", "国语", "國語"}
	case "J-Rock":
		terms = []string{"j-rock", "japanese rock", "日本摇滚", "日本搖滾", "邦ロック"}
	case "Anime":
		terms = []string{"anime", "anison", "动漫", "動畫", "アニメ"}
	case "American Country":
		terms = []string{"country", "乡村", "美国"}
	case "American Rock":
		terms = []string{"rock", "摇滚", "美国"}
	case "American Pop":
		terms = []string{"pop", "流行", "美国"}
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
	return len(a.featured)+len(a.homeAlbums)+len(a.daily)+len(a.charts)+len(a.discover)+len(a.moods) == 0
}

func (a *app) loadHome() {
	a.homeGen++
	gen := a.homeGen
	at := time.Now()
	a.homeAt = at
	a.homeLoading, a.homeErr = true, ""
	a.homeSignedIn = ytm.SignedIn()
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
					a.homeErr = "无法连接 YouTube Music，请检查网络"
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
	// A slow region cannot delay the first available Top 3.
	codes := []string{"JP", "HK", "TW", "ZZ"}
	slots := make([]ytm.Playlist, len(codes))
	for i, code := range codes {
		load(func() func() {
			list, _ := ytm.ChartsFor(code, true)
			return func() {
				if len(list) == 0 {
					return
				}
				slots[i] = list[0]
				a.charts = takePlaylists(slots, map[string]bool{}, len(slots))
			}
		})
	}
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
