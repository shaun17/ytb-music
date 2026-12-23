package ytm

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// discoveryLanguage is what the titles of charts and editorial playlists
// are asked for in, apart from Language: the app shows them as they come.
var discoveryLanguage atomic.Value

// SetDiscoveryLanguage has charts and editorial playlists come in language
// ("en", "zh-CN"), English unless set.
func SetDiscoveryLanguage(language string) { discoveryLanguage.Store(language) }

func titleLanguage() string {
	if l, ok := discoveryLanguage.Load().(string); ok {
		return l
	}
	return "en"
}

// genreLanguage is what genres are named in here. Their params are the same
// in every language, so what they lead to can be asked for in another.
const genreLanguage = "zh-CN"

// trendingTitles and topTitles are parts of the titles of a region's
// trending chart and of its Top 100 of music videos, in the languages of
// the app.
var (
	trendingTitles  = []string{"Trending", "时下流行", "發燒影片", "人気上昇中"}
	topTitles       = []string{"Top 100 Music Videos", "百佳", "百大熱門音樂影片", "ミュージック ビデオ トップ 100"}
	communityTitles = []string{"community", "社区", "社群", "コミュニティ"}
)

func containsAny(s string, parts []string) bool {
	return slices.ContainsFunc(parts, func(p string) bool { return strings.Contains(s, p) })
}

// ChartsFor returns the region's charts, or just its trending chart for
// home. Global charts have no trending list, so prefer the weekly Top 100.
func ChartsFor(region string, home bool) ([]Playlist, error) {
	list, err := chartListFor(titleLanguage(), region, false)
	if err != nil {
		return nil, err
	}
	if home {
		chosen := list[0]
		for _, p := range list {
			if containsAny(p.Name, trendingTitles) {
				chosen = p
				break
			}
			if containsAny(p.Name, topTitles) {
				chosen = p
			}
		}
		list = []Playlist{chosen}
	}
	return withPreviews(list, 4), nil
}

var (
	genreCache     = newCache[map[string]string](6*time.Hour, 2)
	editorialCache = newCache[[]Playlist](30*time.Minute, 32)
	errNoEditorial = errors.New("ytm: no editorial playlists")
)

func genres() (map[string]string, error) {
	return genreCache.get(Region, func() (map[string]string, error) {
		resp, err := callLocalized("browse", map[string]any{"browseId": "FEmusic_moods_and_genres"}, genreLanguage)
		if err != nil {
			return nil, err
		}
		out := map[string]string{}
		for _, b := range findAll(resp, "musicNavigationButtonRenderer", nil) {
			if params := str(b, "clickCommand", "browseEndpoint", "params"); params != "" {
				out[text(dig(b, "buttonText"))] = params
			}
		}
		if len(out) == 0 {
			return nil, errNoEditorial
		}
		return out, nil
	})
}

// EditorialPlaylists prefers a genre, by its title in genreLanguage, when
// one is available. Search only
// the editorial stream if the category disappears or has no usable lists.
func EditorialPlaylists(genre, query string) ([]Playlist, error) {
	language := titleLanguage()
	return editorialCache.get(language+"/"+Region+"/"+genre+"/"+query, func() ([]Playlist, error) {
		if genre != "" {
			catalogue, _ := genres()
			if params := catalogue[genre]; params != "" {
				resp, err := callLocalized("browse", map[string]any{"browseId": "FEmusic_moods_and_genres_category", "params": params}, language)
				if err == nil {
					tab, _ := sectionContents(resp)
					if lists := editorialShelves(shelves(tab)); len(lists) > 0 {
						return lists, nil
					}
				}
			}
		}
		resp, err := callLocalized("search", map[string]any{"query": query, "params": searchParams[SearchPlaylists][0]}, language)
		if err != nil {
			return nil, err
		}
		items, _ := searchShelf(resp)
		s := search{seen: map[string]bool{}}
		s.add(SearchPlaylists, items)
		var out []Playlist
		for _, p := range s.res.Playlists {
			if p.Creator.Nickname == "YouTube Music" && browsablePlaylist(p.ID) {
				out = append(out, p)
			}
		}
		if len(out) == 0 {
			return nil, errNoEditorial
		}
		return out, nil
	})
}

// A genre can begin with songs, and a mood can have several themed
// shelves. Editorial mixes (RDCLAK) often credit artists, not the curator.
func editorialShelves(sections []shelf) []Playlist {
	var keep []shelf
	for _, s := range sections {
		if containsAny(strings.ToLower(s.Title), communityTitles) {
			continue
		}
		keep = append(keep, s)
	}
	var out []Playlist
	for _, p := range playlistsOf(keep, 0) {
		if strings.HasPrefix(p.ID, "RDCLAK") || p.Creator.Nickname == "YouTube Music" {
			out = append(out, p)
		}
	}
	return out
}

// ChartArtist is an artist of a region's chart of artists: their place in
// it, and how that moved since the chart before.
type ChartArtist struct {
	ArtistProfile
	Rank int `json:"rank"`
	// Trend is 1 for up, -1 for down, and 0 for the same place or new.
	Trend int `json:"trend,omitempty"`
}

// ChartArtists returns the region's chart of artists, the first first,
// from the same page as ChartsFor.
func ChartArtists(region string) ([]ChartArtist, error) {
	page, err := chartPageFor(titleLanguage(), region, false)
	if err != nil {
		return nil, err
	}
	if len(page.artists) == 0 {
		return nil, errors.New("ytm: no chart of artists")
	}
	return page.artists, nil
}

// chartArtistsOf reads the chart of artists of a charts page: the shelf
// whose rows are artists with a rank, whatever its title's language.
func chartArtistsOf(resp any) []ChartArtist {
	tab, _ := sectionContents(resp)
	for _, s := range shelves(tab) {
		var out []ChartArtist
		for _, it := range s.Items {
			kind, v := only(it)
			if kind != "musicResponsiveListItemRenderer" {
				continue
			}
			index := dig(v, "customIndexColumn", "musicCustomIndexColumnRenderer")
			rank, err := strconv.Atoi(strings.TrimSpace(text(dig(index, "text"))))
			ar, ok := responsiveArtist(v)
			if !ok || err != nil {
				continue
			}
			if flex, _ := columns(v); len(flex) > 1 {
				ar.Subscribers = text(flex[1])
			}
			c := ChartArtist{ArtistProfile: ar, Rank: rank}
			switch str(index, "icon", "iconType") {
			case "ARROW_DROP_UP":
				c.Trend = 1
			case "ARROW_DROP_DOWN":
				c.Trend = -1
			}
			out = append(out, c)
		}
		if len(out) > 0 {
			return out
		}
	}
	return nil
}

// Highlights are what an artist's page leads with: the mix its radio
// plays (RDEM…, for MixRadio), and their albums, singles and EPs on it,
// the newest first.
type Highlights struct {
	Radio    string
	Releases []AlbumProfile
}

var highlightsCache = newCache[Highlights](6*time.Hour, 64)

// ArtistHighlights returns an artist's Highlights, from their page alone:
// the releases its shelves don't show are left out.
func ArtistHighlights(id string) (Highlights, error) {
	return highlightsCache.get(Language+"/"+Region+"/"+id, func() (Highlights, error) {
		resp, err := artistPage(id)
		if err != nil {
			return Highlights{}, err
		}
		self, parts := albumShelves(resp, id)
		return Highlights{Radio: radioOf(resp), Releases: mergeAlbums(parts, self)}, nil
	})
}

// radioOf returns the mix the radio button of an artist's page plays, or
// empty.
func radioOf(resp any) string {
	_, h := only(dig(resp, "header"))
	b := dig(h, "startRadioButton")
	for _, key := range []string{"watchEndpoint", "watchPlaylistEndpoint"} {
		if id := str(find(b, key), "playlistId"); strings.HasPrefix(id, "RD") {
			return id
		}
	}
	return ""
}
