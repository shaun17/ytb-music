package app

import (
	"context"
	"runtime"
	"slices"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"

	"ytb-music/internal/ytm"
	"ytb-music/locales"
)

const sidebarWidth = 232

func (a *app) view(c *ui.Context) {
	t := *c.Theme()
	a.pal = paletteFor(&t)
	p := a.pal
	t.Accent, t.AccentText = p.accent, p.onAccent
	t.Selection = p.accent.Alpha(0.3)
	c.SetTheme(&t)

	a.shortcuts(c)

	if c.Vibrancy() {
		c.Root().Background(ui.Transparent)
	}
	root := ui.Box(c).Fill()
	if !c.Focused(a.searchBox) {
		// Space plays and pauses wherever the focus is, as in Music. On
		// the container around everything, it comes before a button the
		// pointer focused, which would take Space as a click; on the
		// window, it would come after.
		root.OnShortcut(0, ui.KeySpace, a.pl.TogglePlay)
		// And where nothing has the focus, as once Now Playing covers the
		// button that had it.
		c.OnShortcut(0, ui.KeySpace, a.pl.TogglePlay)
	}
	npOpen, npSettled := a.npState(c)
	root.Children(func() {
		page := ui.Row(c).Fill().AlignItems(ui.Stretch)
		page.Children(func() {
			if npOpen && npSettled {
				// Covered by Now Playing: not built, which would cost each
				// of its frames as much again as the stage itself. Where
				// it is scrolled is the app's (pageScroll, navScroll,
				// trackList), so it shows again as it was.
				return
			}
			side := ui.Column(c).Width(sidebarWidth)
			if !c.Vibrancy() {
				side.Background(p.sidebar)
			}
			side.Children(func() { a.sidebar(c) })
			// Keyed, so that a popover of the sidebar opening or closing
			// keeps what the page and its bars hold, their edges' fades.
			ui.Box(c.Key("main")).Grow(1).Background(p.bg).BorderWidth(0, 0, 0, 1).BorderColor(p.hairline).Children(func() {
				a.content(c)
				// The bars float over the page, which scrolls under them:
				// positioned, they paint over it.
				a.pageTop(c)
				a.playerBar(c)
			})
		})
		a.nowPlayingLayer(c, npOpen, npSettled)
	})
	a.loginDialog(c)
	a.playlistNameDialog(c)
	a.deletePlaylistDialog(c)
	// The video view goes once nothing shows it.
	if a.video.view != nil && !a.videoOnScreen() {
		a.closeVideo()
	}
	if a.toast != "" {
		c.Toast(a.toast)
		a.toast = ""
	}
	a.syncWindows()
}

func (a *app) shortcuts(c *ui.Context) {
	// The side buttons of a mouse, the keys of keyboards that have them
	// and swipes between pages, and the keys of Music.
	c.OnShortcut(0, ui.KeyBack, a.back)
	c.OnShortcut(0, ui.KeyForward, a.goForward)
	c.OnShortcut(ui.Cmd, ui.KeyBracketLeft, a.back)
	c.OnShortcut(ui.Cmd, ui.KeyBracketRight, a.goForward)
	// The songs either side, as in Music, but for a focused text field,
	// whose caret they take to the start or the end of the line.
	c.OnShortcut(ui.Cmd, ui.KeyLeft, a.pl.Prev)
	c.OnShortcut(ui.Cmd, ui.KeyRight, a.pl.Next)
	c.OnShortcut(ui.Cmd, ui.KeyF, func() {
		a.nowPlaying = false
		a.searchBox.Focus(c)
	})
	if a.nowPlaying {
		// Esc puts the theater's video back in the cover's place, and
		// closes Now Playing.
		c.OnShortcut(0, ui.KeyEscape, func() {
			if a.npTheater {
				a.npTheater = false
				return
			}
			a.nowPlaying = false
		})
		// ⌘ and a number choose Now Playing's tab of that place.
		if a.pl.Current() != nil {
			for i, t := range a.npTabs() {
				c.OnShortcut(ui.Cmd, ui.Key1+ui.Key(i), func() { a.choosePane(t.pane) })
			}
		}
	}
}

// go opens a page, remembering the one before for the back button, and
// closes Now Playing over it, though it is the page open.
func (a *app) open(r route) {
	a.nowPlaying = false
	if r == a.route {
		return
	}
	a.history, a.forward = append(a.history, a.route), nil
	a.show(r)
}

// show shows the page of r.
func (a *app) show(r route) {
	a.route = r
	if r.page == pageSearch {
		a.query, a.searched = r.query, r
	}
	a.load(r)
}

// load loads what the page of r shows, unless it has.
func (a *app) load(r route) {
	switch r.page {
	case pageHome:
		a.freshenHome()
	case pageCharts:
		a.loadRegion(regions[a.selectedRegion()].code)
	case pagePlaylist:
		a.loadPlaylist(r.id, false)
	case pageSearch:
		a.loadSearch(r, false)
	case pageArtist:
		a.loadArtist(r.id)
	case pageAlbum:
		a.loadAlbum(r.id)
	case pageUser:
		a.loadUser(r.id)
	case pagePodcast:
		a.loadPodcast(r.id)
	case pagePodcasts:
		a.loadPodcastTab()
	}
}

// back goes to the page before, as the back button of a mouse does, or
// closes Now Playing, which covers the pages.
func (a *app) back() {
	if a.nowPlaying {
		a.nowPlaying = false
		return
	}
	if len(a.history) == 0 {
		return
	}
	a.forward = append(a.forward, a.route)
	r := a.history[len(a.history)-1]
	a.history = a.history[:len(a.history)-1]
	a.show(r)
}

// goForward goes to the page back left, as the forward button of a mouse
// does.
func (a *app) goForward() {
	if len(a.forward) == 0 {
		return
	}
	a.history = append(a.history, a.route)
	r := a.forward[len(a.forward)-1]
	a.forward = a.forward[:len(a.forward)-1]
	a.nowPlaying = false
	a.show(r)
}

func (a *app) sidebar(c *ui.Context) {
	// Under the window buttons where they sit over the sidebar, as the
	// traffic lights do; elsewhere, as close to the top as to the sides.
	top := float32(14)
	if c.TitleBar().Left > 0 {
		top = topBar(c) + 4
	}
	// Where nothing in it takes the press, the sidebar moves the window, as
	// the title bar it reaches up into would.
	ui.Column(c).Fill().Padding(top, 14, 14, 14).Gap(4).DragWindow().Children(func() {
		a.searchField(c)

		ui.Scroll(c.Key("nav")).TrackScroll(&a.navScroll).Grow(1).Margin(0, -6).Padding(0, 6).Gap(4).Children(func() {
			a.navItem(c, iconHome, locales.HomeForYou(), route{page: pageHome})
			a.navItem(c, iconDaily, locales.Daily(), route{page: pageDaily})
			a.navItem(c, iconCharts, locales.Charts(), route{page: pageCharts})
			if a.searched.query != "" {
				a.navItem(c, iconSearch, locales.NavSearch(), a.searched)
			}
			a.myPlaylists(c, locales.NavMyPlaylists(), a.mine, true, &a.mineCollapsed)
			a.myPlaylists(c, locales.NavSavedPlaylists(), a.saved, false, &a.savedCollapsed)
		})

		// Who listens, level with the player bar, which shows what plays.
		a.accountRow(c)
	})
}

func (a *app) navItem(c *ui.Context, icon *ui.SVG, label string, r route) {
	p := a.pal
	selected := (a.route.page == r.page || a.route.page == pageShelf && r.page == pageHome) && !a.nowPlaying
	b := ui.ButtonBase(c.Key(label)).Height(34).PaddingX(10).Gap(10).Radius(8).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false)
	bg := ui.Transparent
	switch {
	case selected:
		bg = p.press
	case b.Hovered():
		bg = p.hover
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	color := p.text
	if selected {
		color = p.accent
	}
	b.Children(func() {
		ui.Icon(c, icon).Size(17, 17).TextColor(color)
		ui.Text(c, label).FontSize(13.5).FontWeight(500).TextColor(p.text)
	})
	if b.Clicked() {
		a.open(r)
	}
}

// playerBarHeight is the height of the player along the foot of the pages.
const playerBarHeight = 84

// pageGap is the room between the bar over a page and its content.
const pageGap = 12

// insets returns the room the bars over a page take at its top and its
// bottom: pages pad their content by it, and scroll under the bars.
func (a *app) insets(c *ui.Context) (top, bottom float32) {
	top = topBar(c)
	if runtime.GOOS == "darwin" {
		// The edge reaches a little below the traffic lights' strip.
		top += topEdgePad
	}
	return top, playerBarHeight
}

// topEdgePad is the room the edge over a page leaves below the strip, on
// macOS.
const topEdgePad = 6

// buttonsHeight is the height of the window buttons off macOS, which fill
// the edge over a page.
const buttonsHeight = topBarHeight + topEdgePad

// topBar returns the height of the strip along the top of the window, as
// tall as the window buttons and the room above and below them, which
// what sits in it centers on.
func topBar(c *ui.Context) float32 {
	if runtime.GOOS != "darwin" {
		// The whole edge, which the buttons fill: what sits in the strip
		// centers on their glyphs.
		return buttonsHeight
	}
	return max(c.TitleBar().Height, topBarHeight)
}

// topBarHeight is the least height of the strip along the top.
const topBarHeight = 40

// startMark marks where a page's content starts, first in what scrolls:
// once it has moved up, content is under the bar at the top.
func (a *app) startMark(c *ui.Context) {
	b := ui.Box(c.Key("start-mark")).Height(0).Bounds()
	if b.W > 0 {
		top, _ := a.insets(c)
		a.underTop = b.Y < top+pageGap-0.5
	}
}

// endMark marks where a page's content ends, last in what scrolls: while it
// is below the top of the player, content is under the player.
func (a *app) endMark(c *ui.Context) {
	b := ui.Box(c.Key("end-mark")).Height(0).Bounds()
	if b.W > 0 {
		_, h := c.Size()
		_, bottom := a.insets(c)
		a.underBottom = b.Y > h-bottom+0.5
	}
}

// edgeShown returns how much of a scroll edge shows over el: fully while
// content is under its bar, and none at rest, as AppKit shows its edges.
func edgeShown(el ui.Element, under bool) float32 {
	target := float32(0)
	if under {
		target = 1
	}
	return el.AnimateTo("shown", target, ui.Animation{Duration: 180 * time.Millisecond})
}

// pageTop is the strip over the top of a page, frosting what scrolls under
// it as macOS 26's hard scroll edge does: it drags the window, and holds
// the back button once there is a page to go back to.
func (a *app) pageTop(c *ui.Context) {
	top, _ := a.insets(c)
	edge := ui.Box(c.Key("top-edge")).Absolute().Top(0).Left(0).Right(0).Height(top).DragWindow().
		Material(glass.ScrollEdge{Hard: true, Background: a.pal.bg})
	edge.Opacity(edgeShown(edge, a.underTop))
	if len(a.history) > 0 || len(a.forward) > 0 {
		ui.Row(c).Absolute().Top(0).Left(20).Height(topBar(c)).AlignItems(ui.Center).Children(func() {
			back := iconButton(c.Key("back"), iconBack, 18, a.pal.muted, locales.Back()).Disabled(len(a.history) == 0)
			if len(a.history) == 0 {
				back.Opacity(0.35)
			}
			if back.Clicked() {
				a.back()
			}
			if len(a.forward) > 0 && iconButton(c.Key("forward"), iconForward, 18, a.pal.muted, locales.Forward()).Clicked() {
				a.goForward()
			}
		})
	}
}

func (a *app) content(c *ui.Context) {
	// Save offsets at the page boundary. A button can still be building
	// the previous page when it requests navigation.
	if a.scrolled != a.route {
		if a.scrolled.page == pageHome || a.scrolled.page == pageShelf || a.scrolled.page == pageCharts {
			if a.scrollY == nil {
				a.scrollY = map[route]float32{}
			}
			a.scrollY[a.scrolled] = a.pageScroll.Y
		}
		if a.pageShown {
			a.turned, a.turnedAt = a.scrolled, c.Now()
		}
		a.trackList, a.pageScroll, a.scrolled = ui.ListState{}, ui.ScrollState{Y: a.scrollY[a.route]}, a.route
	}
	a.pageShown = true
	a.dropTurned(c)
	// Pages mark where their content is, as they scroll.
	a.underTop, a.underBottom = false, false
	switch a.route.page {
	case pageHome:
		a.homePage(c)
	case pageShelf:
		a.shelfPage(c)
	case pageDaily:
		a.dailyPage(c)
	case pageCharts:
		a.chartsPage(c)
	case pagePlaylist:
		a.playlistPage(c)
	case pageSearch:
		a.searchPage(c)
	case pageFM:
		a.fmPage(c)
	case pageArtist:
		a.artistPage(c)
	case pageAlbum:
		a.albumPage(c)
	case pageUser:
		a.userPage(c)
	case pagePodcast:
		a.podcastPage(c)
	case pagePodcasts:
		a.podcastsPage(c)
	}
}

// centered shows a message, with a retry button if retry is set: what a
// page shows in place of what failed to load.
func (a *app) centered(c *ui.Context, err string, retry func()) {
	top, bottom := a.insets(c)
	ui.Column(c).Grow(1).Padding(top, 0, bottom, 0).Center().Gap(12).Children(func() {
		ui.Text(c, err).TextColor(a.pal.muted).FontSize(13)
		if retry != nil && ui.Button(c, locales.Retry()).Clicked() {
			retry()
		}
	})
}

// Loading what the pages show.

func (a *app) waitingFor(id string) bool {
	return id != "" && a.startingPl == id && a.selection == a.pl.Selection()
}

func (a *app) startPlaylist(id string, pl *ytm.Playlist) {
	a.startingPl = ""
	if pl == nil {
		a.toast = locales.PlaylistFailedLater()
		return
	}
	at := firstPlayable(pl.Tracks)
	if len(pl.Tracks) == 0 || !pl.Tracks[at].Playable() {
		a.toast = locales.PlaylistUnplayable()
		return
	}
	a.pl.PlayPlaylist(id, pl.Tracks, at)
}

// The same request can start as a detail view and later become a play
// request. Decide whether to play when the first page arrives.
func (a *app) playlistArrived(id string, pl *ytm.Playlist, err error) {
	if err != nil || pl == nil {
		delete(a.loadingPl, id)
		a.plErr[id] = locales.PlaylistFailed()
		pl = nil
	} else {
		a.playlists[id] = pl
	}
	if a.waitingFor(id) {
		a.startPlaylist(id, pl)
	}
}

func (a *app) loadPlaylist(id string, thenPlay bool) {
	if thenPlay {
		if a.waitingFor(id) {
			return
		}
		if a.pl.PlaylistID() == id && a.pl.Current() != nil && a.pl.Err() == "" {
			a.pl.TogglePlay()
			return
		}
		a.selection, a.startingPl, a.radioStarting = a.pl.BeginSelection(), id, ""
	}
	if pl := a.playlists[id]; pl != nil {
		if thenPlay {
			a.startPlaylist(id, pl)
		}
		return
	}
	if a.loadingPl[id] {
		return
	}
	a.loadingPl[id] = true
	delete(a.plErr, id)
	delete(a.plRest, id)
	gen := a.accountGen
	go func() {
		pl, token, err := playlistStart(id)
		n := 0
		if pl != nil {
			n = len(pl.Tracks)
		}
		a.post(func() {
			if gen == a.accountGen {
				a.playlistArrived(id, pl, err)
			}
		})
		if err != nil || pl == nil {
			return
		}
		a.playlistRest(id, pl, token, n)
	}()
}

// playlistRest loads the rest of pl, the playlist id, from token on, n songs
// in. It comes a page at a time, while the first shows, each page going
// after the last, and into the queue played from them.
func (a *app) playlistRest(id string, pl *ytm.Playlist, token string, n int) {
	for token != "" && n < ytm.PlaylistLimit {
		var next string
		more, err := ytm.Patiently(context.Background(), func() (more []ytm.Track, err error) {
			more, next, err = playlistMore(token)
			return more, err
		})
		if err != nil {
			break
		}
		token = next
		n += len(more)
		a.post(func() {
			if a.playlists[id] != pl {
				return // edited or loaded again since
			}
			from := pl.Tracks
			pl.Tracks = append(slices.Clip(from), more...)
			pl.TrackCount = max(pl.TrackCount, len(pl.Tracks))
			if a.pl.PlaylistID() == id {
				a.pl.Extend(from, more)
			}
		})
	}
	a.post(func() {
		if a.playlists[id] != pl {
			return
		}
		delete(a.loadingPl, id)
		if token != "" && n < ytm.PlaylistLimit {
			if a.plRest == nil {
				a.plRest = map[string]string{}
			}
			a.plRest[id] = token
		}
	})
}

// retryPlaylistRest loads the rest of the playlist id, which failed.
func (a *app) retryPlaylistRest(id string) {
	pl, token := a.playlists[id], a.plRest[id]
	if pl == nil || token == "" || a.loadingPl[id] {
		return
	}
	delete(a.plRest, id)
	a.loadingPl[id] = true
	go a.playlistRest(id, pl, token, len(pl.Tracks))
}

// playlistStart and playlistMore fetch a playlist a page at a time: tests
// replace them.
var (
	playlistStart = ytm.PlaylistStart
	playlistMore  = ytm.PlaylistMore
)

func firstPlayable(tracks []ytm.Track) int {
	for i := range tracks {
		if tracks[i].Playable() {
			return i
		}
	}
	return 0
}
