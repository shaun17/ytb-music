package app

import (
	"fmt"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"ytb-music/internal/ytm"
)

// homeShelf is a row of home, of playlists or, its kind 专辑, of albums,
// each opening its own page.
type homeShelf struct {
	id, title, kind string
	lists           []ytm.Playlist
	albums          []ytm.AlbumProfile
}

const albumKind = "专辑"

func (a *app) homeShelves() []homeShelf {
	featured := homeShelf{id: "featured", title: "为你推荐", kind: "歌单", lists: a.featured}
	albums := homeShelf{id: "albums", title: "推荐专辑", kind: albumKind, albums: a.homeAlbums}
	discovery := homeShelf{id: "discover", title: "发现好音乐", kind: "歌单", lists: a.discover}
	mood := homeShelf{id: "mood", title: "此刻适合听", kind: "歌单", lists: a.moods}
	if a.profile == nil {
		// The anonymous feed tends to cover a single market. Lead with
		// the mixed selection, keeping the full YouTube feed one row below.
		discovery.title, featured.title = "今日精选", "更多精选"
		return []homeShelf{discovery, featured, albums, mood}
	}
	return []homeShelf{featured, albums, discovery, mood}
}

func (s homeShelf) len() int { return len(s.lists) + len(s.albums) }

// take is the shelf with its first n cards: of playlists, those no shelf
// above it showed (seen).
func (s homeShelf) take(seen map[string]bool, n int) homeShelf {
	if s.kind == albumKind {
		s.albums = s.albums[:min(n, len(s.albums))]
	} else {
		s.lists = takePlaylists(s.lists, seen, n)
	}
	return s
}

func (s homeShelf) ids() []string {
	ids := playlistIDs(s.lists)
	for _, al := range s.albums {
		ids = append(ids, al.ID)
	}
	return ids
}

func playlistIDs(lists []ytm.Playlist) []string {
	ids := make([]string, len(lists))
	for i := range lists {
		ids[i] = lists[i].ID
	}
	return ids
}

// shelfGrid lays out the cards of a shelf in columns, rising into its
// page (r) as riseCells says.
func (a *app) shelfGrid(c *ui.Context, r *rising, s homeShelf, columns int) {
	if s.kind == albumKind {
		a.riseCells(c, r, s.id, s.ids(), columns, 28, func(c *ui.Context, i int) { a.albumCard(c, &s.albums[i]) })
		return
	}
	a.riseGrid(c, r, s.id, s.lists, columns, 28, a.playlistCard)
}

func (a *app) moreLink(c *ui.Context, label, action string, open func()) {
	b := ui.ButtonBase(c).Label(label).Gap(2).AlignItems(ui.Center).Height(26)
	ink := a.pal.muted
	if b.Hovered() {
		ink = a.pal.text
	}
	b.TextColor(ink).Children(func() {
		ui.Text(c, action).FontSize(13).FontWeight(500)
		ui.Icon(c, iconForward).Size(13, 13)
	})
	b.OnClick(open)
}

// shelfHeading is the title over a row of home, with a link to the page
// of all of it. The title of a shelf (shelf, or chartsShelf) goes into
// that page's heading as it opens (shelfTitle).
func (a *app) shelfHeading(c *ui.Context, title, action string, to route, shelf string) {
	ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Margin(34, 0, 14, 0).Children(func() {
		t := ui.Text(c, title).FontSize(19).FontWeight(700).LetterSpacing(-0.3)
		if shelf != "" {
			shelfTitle(t, shelf)
		}
		if action != "" {
			a.moreLink(c, action+" "+title, action, func() { a.open(to) })
		}
	})
}

// A shelf of home opens into its own page, and closes back into home, as
// Keynote's Magic Move goes from slide to slide: the one page fades into
// the other, while the shelf's title goes into the page's heading and the
// covers on home fly to their places in the page. Those home did not show
// rise into it after them, row by row (rising). The charts on home open
// into the charts page so too.

// chartsShelf is the shelf of the charts on home, as shelfMatch has it.
const chartsShelf = "charts"

// shelfMorph is how the title and the covers fly.
var shelfMorph = ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.1}}

// shelfRise is how the other covers rise into the page, each riseStep
// after the one before it along the rows and the columns.
var shelfRise = ui.Animation{Spring: ui.SpringOptions{Duration: 560 * time.Millisecond, Bounce: 0.12}}

const riseStep = 35 * time.Millisecond

// shelfMatch is a shelf's title on home and on the shelf's page, or one
// of its playlists (playlist): the one flies into the other.
type shelfMatch struct{ shelf, playlist string }

func shelfFlight(m shelfMatch) ui.ElementTransition {
	// The title scales as it grows rather than laying its line out anew
	// at each size; a cover keeps its size.
	return ui.ElementTransition{Animation: &shelfMorph, Match: m, Fly: true, ScaleContent: m.playlist == ""}
}

// shelfTitle has t, the title of a shelf on home or the heading of its
// page, go into the other: its characters move into the other's (Morph),
// growing, as the charts' 正在流行 goes into 排行榜 by their 行.
func shelfTitle(t ui.Element, shelf string) {
	t.ContentTransition(ui.ContentTransition{Morph: true}).Transition(shelfFlight(shelfMatch{shelf: shelf}))
}

// shelfPageHeading is heading for the page a shelf of home (shelf) opens
// into, its title hugging its line as the shelf's does, which it comes
// from.
func (a *app) shelfPageHeading(c *ui.Context, title, sub, shelf string) {
	ui.Column(c).Gap(4).Margin(0, 0, 18, 0).Children(func() {
		ui.Text(c, sub).FontSize(12).FontWeight(600).TextColor(a.pal.muted).LetterSpacing(0.4)
		shelfTitle(ui.Text(c, title).FontSize(30).FontWeight(700).LetterSpacing(-0.6).AlignSelf(ui.Start), shelf)
	})
}

// opensFromHome reports whether home opens into the pages of kind p.
func opensFromHome(p pageKind) bool { return p == pageShelf || p == pageCharts }

// shelfTurning reports whether the page turns in this frame between home
// and a page it opens into.
func (a *app) shelfTurning(c *ui.Context) bool {
	if a.turnedAt != c.Now() {
		return false
	}
	from, to := a.turned.page, a.route.page
	return from == pageHome && opensFromHome(to) || opensFromHome(from) && to == pageHome
}

// shelfScroll is what scrolls of home or a page it opens into, the page
// of r, which fades into the other as one turns into the other: the one
// left fades out under the one shown, which fades in. To any other page
// it goes at once (dropTurned).
func (a *app) shelfScroll(c *ui.Context, r route) ui.Element {
	t := ui.ElementTransition{Duration: 260 * time.Millisecond, Exit: &ui.Motion{Opacity: 0}, ExitDuration: 160 * time.Millisecond}
	if a.shelfTurning(c) {
		t.Enter = &ui.Motion{Opacity: 0}
	}
	return ui.Scroll(c.Key(r)).Transition(t)
}

// dropTurned, in the frame that turned from home or a page it opens into
// to any other page, builds the page left again, hidden: its transition
// is dropped with it, where a copy of it would fade out under the page
// shown.
func (a *app) dropTurned(c *ui.Context) {
	if a.turnedAt != c.Now() || a.shelfTurning(c) {
		return
	}
	if p := a.turned.page; p == pageHome || opensFromHome(p) {
		a.shelfScroll(c, a.turned).Hidden(true)
	}
}

// risenCard is when a card first showed in the page shown, and how long
// it waits to rise into it (rising).
type risenCard struct {
	at    time.Time
	delay time.Duration
}

// rising is what rises into a page home opens into, as the page builds
// from the top: as it first shows, each card or title rises into its
// place, a row after the one above it. That is as the page turns from
// home, but for those flying in from it, and as they load or change, but
// not as the page turns from any other, which shows them at once. row
// counts the rows risen so far.
type rising struct {
	a   *app
	c   *ui.Context
	row int
}

func (a *app) rising(c *ui.Context) *rising {
	if a.risen == nil || a.riseTurn != a.turnedAt {
		a.risen, a.riseTurn = map[string]risenCard{}, a.turnedAt
	}
	return &rising{a: a, c: c}
}

// rise poses e, of id, step more steps along the rows than the rows risen
// before it, unless it flies in from home (flown). It reports whether it
// rises.
func (r *rising) rise(e ui.Element, id string, step int, flown bool) bool {
	a, now := r.a, r.c.Now()
	card, seen := a.risen[id]
	if !seen {
		card = risenCard{now, 80*time.Millisecond + time.Duration(min(r.row+step, 10))*riseStep}
		a.risen[id] = card
	}
	// Posed from the first frame, so that rising is a move: an element
	// shows its first pose at once.
	pose := ui.Pose{}
	up := card.at == now && !flown && (a.turnedAt != now || a.shelfTurning(r.c))
	if up {
		pose = ui.Pose{Y: 28, Scale: 0.96, Fade: 1}
		r.c.Invalidate()
	}
	anim := shelfRise
	anim.Delay = card.delay
	e.AnimatePose(pose, anim)
	return up
}

// title is a section's title, which rises as rise says.
func (r *rising) title(e ui.Element, id string) {
	if r.rise(e.AlignSelf(ui.Start), id, 0, false) {
		r.row++
	}
}

// riseGrid lays out in columns the cards (card) of lists, as riseCells
// says.
func (a *app) riseGrid(c *ui.Context, r *rising, shelf string, lists []ytm.Playlist, columns int, gapY float32, card func(*ui.Context, *ytm.Playlist)) {
	a.riseCells(c, r, shelf, playlistIDs(lists), columns, gapY, func(c *ui.Context, i int) { card(c, &lists[i]) })
}

// riseCells lays out in columns the cards (card) of what ids are, those
// of a shelf of home (shelf) flying between it and the page it opens
// into. On that page (r), they rise into it, but for those home showed.
// Those no longer shown, as another region's charts take their place,
// fade out under those rising.
func (a *app) riseCells(c *ui.Context, r *rising, shelf string, ids []string, columns int, gapY float32, card func(*ui.Context, int)) {
	var flown []string
	if r != nil && shelf != "" && a.shelfTurning(c) {
		flown = a.homeRows[shelf]
	}
	rose := false
	ui.Grid(c).Columns(columns).GapX(20).GapY(gapY).Children(func() {
		for i, id := range ids {
			cell := ui.Box(c.Key(id))
			t := ui.ElementTransition{}
			if shelf != "" {
				t = shelfFlight(shelfMatch{shelf, id})
			}
			t.Exit, t.ExitDuration = &ui.Motion{Opacity: 0}, 180*time.Millisecond
			cell.Transition(t)
			if r != nil {
				rose = r.rise(cell, id, i/columns+i%columns, slices.Contains(flown, id)) || rose
			}
			cell.Children(func() { card(c, i) })
		}
	})
	if rose {
		r.row += (len(ids) + columns - 1) / columns
	}
}

// block is a part of a page home opens into, which slides as what is
// above it loads.
func block(c *ui.Context, key string, children func()) {
	ui.Column(c.Key(key)).Transition(ui.ElementTransition{Animation: &shelfMorph, Position: true}).Children(children)
}

// bones holds a skeleton, which fades out under what it stands for as
// that rises.
func bones(c *ui.Context, skeleton func()) {
	ui.Box(c.Key("bones")).Transition(ui.ElementTransition{Exit: &ui.Motion{Opacity: 0}, ExitDuration: 220 * time.Millisecond}).Children(skeleton)
}

func (a *app) homePage(c *ui.Context) {
	if a.homeEmpty() && !a.homeLoading {
		a.centered(c, a.homeErr, a.loadHome)
		return
	}
	now := c.Now()
	top, bottom := a.insets(c)
	a.shelfScroll(c, a.route).TrackScroll(&a.pageScroll).Grow(1).Padding(top+pageGap, pagePad, bottom+48, pagePad).ScrollbarInsets(top, 0, bottom, 0).Children(func() {
		a.startMark(c)
		defer a.endMark(c)
		hello := greeting(now)
		if a.profile != nil {
			hello += "，" + a.profile.Nickname
		}
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Grow(1).Children(func() { a.heading(c, hello, fmt.Sprintf("%d月%d日 %s", now.Month(), now.Day(), weekday(now))) })
			if tr := a.pl.Current(); tr != nil && !a.pl.Playing() && a.pl.Err() == "" {
				a.moreLink(c.Key("resume"), "继续收听 "+tr.Name, "继续收听", a.pl.TogglePlay)
			}
		})
		s := a.pageShimmer(c)
		if len(a.daily) > 0 {
			a.dailyCard(c, now)
		} else if a.homeLoading {
			s.bone(c.Key("daily"), dailyRadius).Height(dailyHeight)
		}
		n := a.columns(c, 168)
		cols := min(4, a.columns(c, 260))
		seen := map[string]bool{}
		charts := takePlaylists(a.charts, seen, cols)
		if a.homeRows == nil {
			a.homeRows = map[string][]string{}
		}
		a.homeRows[chartsShelf] = playlistIDs(charts)
		for i, section := range a.homeShelves() {
			if i == 1 && (len(charts) > 0 || a.homeLoading) {
				a.shelfHeading(c.Key("top"), "正在流行", "全部榜单", route{page: pageCharts}, chartsShelf)
				if len(charts) > 0 {
					a.chartGrid(c.Key("charts"), nil, charts, cols)
				} else {
					a.chartCardsSkeleton(c, s, cols)
				}
			}
			row := section.take(seen, n)
			a.homeRows[section.id] = row.ids()
			if row.len() == 0 && (!a.homeLoading || section.len() > 0) {
				continue
			}
			action := ""
			if section.len() > row.len() {
				action = "查看全部"
			}
			a.shelfHeading(c.Key("title-"+section.id), section.title, action, route{page: pageShelf, id: section.id}, section.id)
			if row.len() > 0 {
				a.shelfGrid(c.Key(section.id), nil, row, n)
			} else {
				a.playlistCardsSkeleton(c.Key(section.id), s, n, 168, false)
			}
		}
	})
}

func (a *app) shelfPage(c *ui.Context) {
	for _, section := range a.homeShelves() {
		if section.id != a.route.id {
			continue
		}
		top, bottom := a.insets(c)
		a.shelfScroll(c, a.route).TrackScroll(&a.pageScroll).Grow(1).Padding(top+pageGap, pagePad, bottom+48, pagePad).ScrollbarInsets(top, 0, bottom, 0).Children(func() {
			a.startMark(c)
			defer a.endMark(c)
			a.shelfPageHeading(c, section.title, section.kind, section.id)
			switch {
			case section.len() > 0:
				a.shelfGrid(c, a.rising(c), section, a.columns(c, 168))
			case a.homeLoading:
				bones(c, func() { a.playlistCardsSkeleton(c, a.pageShimmer(c), 2*a.columns(c, 168), 168, false) })
			default:
				a.retrySection(c, section.kind+"暂时无法加载", a.loadHome)
			}
		})
		return
	}
}

// chartGrid lays out the cards of charts, which fly between home and the
// charts page, rising into it (r) as riseGrid says.
func (a *app) chartGrid(c *ui.Context, r *rising, lists []ytm.Playlist, cols int) {
	cols = min(cols, max(2, len(lists)))
	if len(lists) == 4 && cols == 3 {
		cols = 2
	}
	a.riseGrid(c, r, chartsShelf, lists, cols, 20, a.chartCard)
}

func (a *app) retrySection(c *ui.Context, message string, retry func()) {
	ui.Row(c).Gap(12).AlignItems(ui.Center).Padding(16, 0).Children(func() {
		ui.Text(c, message).FontSize(13).TextColor(a.pal.muted)
		ui.Button(c, "重试").OnClick(retry)
	})
}

func (a *app) chartsPage(c *ui.Context) {
	top, bottom := a.insets(c)
	at := a.selectedRegion()
	code := regions[at].code
	d := a.regions[code]
	if d == nil {
		d = &regionData{loadingCharts: true, loadingPlaylists: true}
	}
	a.shelfScroll(c, a.route).TrackScroll(&a.pageScroll).Grow(1).Padding(top+pageGap, pagePad, bottom+48, pagePad).ScrollbarInsets(top, 0, bottom, 0).Children(func() {
		a.startMark(c)
		defer a.endMark(c)
		r := a.rising(c)
		ui.Row(c).AlignItems(ui.End).Children(func() {
			ui.Box(c).Grow(1).Children(func() {
				a.shelfPageHeading(c, "排行榜", "YouTube Music · "+regions[at].title, chartsShelf)
			})
			ui.Box(c).Margin(0, 0, 22, 0).Children(func() {
				labels := make([]string, len(regions))
				for i, r := range regions {
					labels[i] = r.title
				}
				if segmented(c.Key("region"), &at, labels...) {
					a.settings.ChartsRegion = regions[at].code
					_ = a.settings.save()
					a.pageScroll.Y = 0
					a.loadRegion(a.settings.ChartsRegion)
				}
			})
		})
		s := a.pageShimmer(c)
		retry := func() { a.loadRegion(code) }
		cols := min(4, a.columns(c, 260))
		block(c, "top", func() {
			switch {
			case len(d.charts) > 0:
				a.chartGrid(c, r, d.charts[:min(4, len(d.charts))], cols)
			case d.loadingCharts:
				bones(c, func() { a.chartCardsSkeleton(c, s, cols) })
			default:
				a.retrySection(c.Key("chart-error"), "榜单暂时无法加载", retry)
			}
		})
		if len(d.charts) > 4 {
			block(c, "more", func() {
				r.title(a.section(c, "更多榜单"), "§more")
				a.riseGrid(c, r, "", d.charts[4:], a.columns(c, 168), 28, a.playlistCard)
			})
		}
		seen := map[string]bool{}
		for _, pl := range d.charts {
			seen[pl.ID] = true
		}
		lists := takePlaylists(d.playlists, seen, len(d.playlists))
		title := regions[a.selectedRegion()].title + "精选"
		switch code {
		case "HK":
			title = "粤语精选"
		case "TW":
			title = "华语精选"
		}
		block(c, "picks", func() {
			r.title(a.section(c, title), "§picks")
			switch {
			case len(lists) > 0:
				a.riseGrid(c, r, "", lists, a.columns(c, 168), 28, a.playlistCard)
			case d.loadingPlaylists:
				bones(c, func() { a.playlistCardsSkeleton(c, s, 2*a.columns(c, 168), 168, false) })
			default:
				a.retrySection(c.Key("picks-error"), "精选歌单暂时无法加载", retry)
			}
		})
	})
}
