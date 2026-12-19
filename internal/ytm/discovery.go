package ytm

import (
	"errors"
	"strings"
	"time"
)

const discoveryLanguage = "zh-CN"

// ChartsFor returns the region's charts, or just its trending chart for
// home. Global charts have no trending list, so prefer the weekly Top 100.
func ChartsFor(region string, home bool) ([]Playlist, error) {
	list, err := chartListFor(discoveryLanguage, region, false)
	if err != nil {
		return nil, err
	}
	if home {
		chosen := list[0]
		for _, p := range list {
			if strings.Contains(p.Name, "时下流行") || strings.Contains(p.Name, "Trending") {
				chosen = p
				break
			}
			if strings.Contains(p.Name, "百佳") || strings.Contains(p.Name, "Top 100 Music Videos") {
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
		resp, err := callLocalized("browse", map[string]any{"browseId": "FEmusic_moods_and_genres"}, discoveryLanguage)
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

// EditorialPlaylists prefers a genre when one is available. Search only
// the editorial stream if the category disappears or has no usable lists.
func EditorialPlaylists(genre, query string) ([]Playlist, error) {
	return editorialCache.get(Region+"/"+genre+"/"+query, func() ([]Playlist, error) {
		if genre != "" {
			catalogue, _ := genres()
			if params := catalogue[genre]; params != "" {
				resp, err := callLocalized("browse", map[string]any{"browseId": "FEmusic_moods_and_genres_category", "params": params}, discoveryLanguage)
				if err == nil {
					tab, _ := sectionContents(resp)
					if lists := editorialShelves(shelves(tab)); len(lists) > 0 {
						return lists, nil
					}
				}
			}
		}
		resp, err := callLocalized("search", map[string]any{"query": query, "params": searchParams[SearchPlaylists][0]}, discoveryLanguage)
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
		if strings.Contains(s.Title, "社区") || strings.Contains(strings.ToLower(s.Title), "community") {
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
