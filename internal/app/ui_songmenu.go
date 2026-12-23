package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"ytb-music/internal/ytm"
	"ytb-music/locales"
)

// copyText puts text on the clipboard; tests replace it.
var copyText = func(text string) error { return mygo.Clipboard.Write(transfer.TextData(text)) }

// songMenu is three dots that open the menu of tr.
func (a *app) songMenu(c *ui.Context, tr *ytm.Track, size float32, color ui.Color) ui.Element {
	b := iconButton(c, iconMore, size, color, locales.More())
	b.Menu(a.songItems(tr, ""))
	return b
}

// songItems builds the menu of what can be done with tr, behind its dots
// or a right click on its row: copying its title, its title with its
// artists, or the link to its page, opening its artists' or album's, and,
// signed in, adding it to a playlist or taking it out of pid, the playlist
// it is listed in, if set.
func (a *app) songItems(tr *ytm.Track, pid string) func(m *ui.Menu) {
	return func(m *ui.Menu) {
		if tr.ProgramID != "" {
			a.programItems(m, tr)
			return
		}
		if tr.Playable() && m.Item(locales.RadioStart()).Chosen() {
			a.startSongRadio(tr)
		}
		if tr.HasVideo() && m.Item(locales.PlayVideo()).Chosen() {
			a.playVideoOf(tr)
		}
		m.Separator()
		if m.Item(locales.CopyTitle()).Chosen() {
			copyText(tr.Name)
		}
		if m.Item(locales.CopyTitleArtist()).Chosen() {
			copyText(tr.Name + " - " + tr.ArtistNames())
		}
		m.Separator()
		if m.Item(locales.CopyLink()).Chosen() {
			copyText(tr.URL())
		}
		// Its artists' and album's pages, those YouTube Music has.
		linked := tr.Album.ID != ""
		for _, ar := range tr.Artists {
			linked = linked || ar.ID != ""
		}
		if linked {
			m.Separator()
		}
		for _, ar := range tr.Artists {
			if ar.ID != "" && m.Item(locales.GoToArtist(ar.Name)).Chosen() {
				a.openArtist(ar.ID)
			}
		}
		if tr.Album.ID != "" && m.Item(locales.GoToAlbum(tr.Album.Name)).Chosen() {
			a.openPage(route{page: pageAlbum, id: tr.Album.ID})
		}
		a.playlistItems(m, tr, pid)
	}
}

// programItems builds the menu of an episode: copying its title or the
// link to its page, or opening its podcast's.
func (a *app) programItems(m *ui.Menu, tr *ytm.Track) {
	if m.Item(locales.CopyEpisodeTitle()).Chosen() {
		copyText(tr.Name)
	}
	if m.Item(locales.CopyLink()).Chosen() {
		copyText(tr.URL())
	}
	m.Separator()
	if m.Item(locales.GoToPodcast()).Chosen() {
		a.openPage(route{page: pagePodcast, id: tr.PodcastID})
	}
}
