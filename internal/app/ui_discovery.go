package app

import (
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"ytb-music/internal/ytm"
	"ytb-music/locales"
)

// homeShelf is a row of home, of playlists or, as its kind says, of
// albums (专辑), artists (歌手) or radios (电台), each opening its own
// page, or playing.
type homeShelf struct {
	id, title, kind string
	lists           []ytm.Playlist
	albums          []ytm.AlbumProfile
	artists         []ytm.ChartArtist
	radios          []artistRadio
}

const (
	albumKind    = "album"
	artistKind   = "artist"
	radioKind    = "radio"
	playlistKind = "playlist"
)

// homeShelves are the rows of home, from the top: the charts go in above
// the second (homePage), leading the popular rows, as Spotify's home has
// them.
func (a *app) homeShelves() []homeShelf {
	shelves := a.allHomeShelves()
	if words := hiddenWords(a.settings.HomeHidden); len(words) > 0 {
		for i := range shelves {
			shelves[i] = shelves[i].hide(words)
		}
	}
	return shelves
}

// allHomeShelves are homeShelves with what the listener hides.
func (a *app) allHomeShelves() []homeShelf {
	featured := homeShelf{id: "featured", title: locales.HomeForYou(), kind: playlistKind, lists: a.featured}
	albums := homeShelf{id: "albums", title: locales.HomeAlbums(), kind: albumKind, albums: a.homeAlbums}
	discovery := homeShelf{id: "discover", title: locales.HomeDiscover(), kind: playlistKind, lists: a.discover}
	mood := homeShelf{id: "mood", title: locales.HomeMood(), kind: playlistKind, lists: a.moods}
	artists := homeShelf{id: "artists", title: locales.HomeArtists(), kind: artistKind, artists: a.topArtists}
	releases := homeShelf{id: "releases", title: locales.HomeReleases(), kind: albumKind, albums: a.releases}
	radios := homeShelf{id: "radios", title: locales.HomeRadios(), kind: radioKind, radios: a.radios}
	if a.profile == nil {
		// The anonymous feed tends to cover a single market. Lead with
		// the mixed selection, keeping the full YouTube feed below.
		discovery.title, featured.title = locales.HomeToday(), locales.HomeMorePicks()
		return []homeShelf{discovery, artists, releases, radios, featured, albums, mood}
	}
	return []homeShelf{featured, artists, releases, radios, albums, discovery, mood}
}

func (s homeShelf) len() int { return len(s.lists) + len(s.albums) + len(s.artists) + len(s.radios) }

// take is the shelf with its first n cards: of playlists, those no shelf
// above it showed (seen).
func (s homeShelf) take(seen map[string]bool, n int) homeShelf {
	s.lists = takePlaylists(s.lists, seen, n)
	s.albums = s.albums[:min(n, len(s.albums))]
	s.artists = s.artists[:min(n, len(s.artists))]
	s.radios = s.radios[:min(n, len(s.radios))]
	return s
}

func (s homeShelf) ids() []string {
	ids := playlistIDs(s.lists)
	for _, al := range s.albums {
		ids = append(ids, al.ID)
	}
	for _, ar := range s.artists {
		ids = append(ids, ar.ID)
	}
	for _, r := range s.radios {
		ids = append(ids, r.ID)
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

// card returns what shows the i-th card of s.
func (a *app) card(s homeShelf) func(*ui.Context, int) {
	switch s.kind {
	case albumKind:
		return func(c *ui.Context, i int) { a.albumCard(c, &s.albums[i]) }
	case artistKind:
		return func(c *ui.Context, i int) { a.artistCard(c, &s.artists[i].ArtistProfile) }
	case radioKind:
		return func(c *ui.Context, i int) { a.radioCard(c, &s.radios[i]) }
	}
	return func(c *ui.Context, i int) { a.playlistCard(c, &s.lists[i]) }
}

// shelfGrid lays out the cards of a shelf in columns, rising into its
// page (r) as riseCells says.
func (a *app) shelfGrid(c *ui.Context, r *rising, s homeShelf, columns int) {
	a.riseCells(c, r, s.id, s.ids(), columns, 28, a.card(s))
}

// rowLimit is how many cards a row of home holds: its page holds all.
const rowLimit = 20

// rowGap is the room between the cards of a row of home.
const rowGap = 20

// rowPager is a row of home, which scrolls sideways (shelfRow): where it
// is scrolled (st), how far a card and the gap after it take (step), how
// many cards show across the page (n), how far it scrolls (max), its
// title, and how tall its cards' covers are (art), its arrows level with
// their middle.
type rowPager struct {
	st    *ui.ScrollState
	step  float32
	n     int
	max   float32
	title string
	art   float32
}

// rowPager is the pager of the row of shelf, of count cards, n of them
// across the page, their covers square. Where it is scrolled is kept, as
// the page's place is, for home to show it there again.
func (a *app) rowPager(c *ui.Context, shelf, title string, count, n int) rowPager {
	if a.rowScroll == nil {
		a.rowScroll = map[string]*ui.ScrollState{}
	}
	st := a.rowScroll[shelf]
	if st == nil {
		st = &ui.ScrollState{}
		a.rowScroll[shelf] = st
	}
	inner := a.innerWidth(c)
	step := (inner + rowGap) / float32(n)
	return rowPager{st: st, step: step, n: n, max: max(0, float32(count)*step-rowGap-inner), title: title, art: step - rowGap}
}

// page scrolls the row by the cards across the page, forward if dir is 1
// and back if -1, to the card that then shows first.
func (pg rowPager) page(dir int) {
	at := int(pg.st.X/pg.step+0.5) + dir*pg.n
	pg.st.ScrollTo(min(pg.max, max(0, float32(at)*pg.step)), 0, ui.Smooth)
}

// shelfRow lays out the cards (card) of what ids are in a row that
// scrolls sideways (pg), from the start of the page to the end of the
// window, as Spotify's home does, coming to rest at a card. Under the
// pointer, an arrow over either end of it pages it, where it goes on that
// way. It builds only the cards about to show, a page ahead, and returns
// their IDs: those of a shelf fly between it and the page it opens into.
func (a *app) shelfRow(c *ui.Context, shelf string, ids []string, pg rowPager, card func(*ui.Context, int)) []string {
	// The card it shows first, or partly: resting at a card, its X is a
	// step's multiple but for rounding.
	at := int(pg.st.X/pg.step + 0.01)
	from := min(len(ids), max(0, at-1))
	to := min(len(ids), at+2*pg.n+1)
	// Room under the cards for them to lift and cast their shadow, which
	// the row clips: it takes the room around it, the page's beside it.
	const top, bottom = 14, 30
	wrap := ui.Box(c).Margin(-top, -pagePad, -bottom, -pagePad)
	hovered := wrap.Hovered()
	wrap.Children(func() {
		// From the top, for the covers to be level: a card whose name takes
		// two lines is taller than those beside it.
		ui.ScrollHorizontal(c).TrackScroll(pg.st).ScrollSnap(ui.SnapMandatory).Scrollbars(false).Gap(rowGap).AlignItems(ui.Start).
			Padding(top, pagePad, bottom, pagePad).HandleInput(a.rowInput(pg)).Children(func() {
			if from > 0 {
				ui.Box(c.Key("before")).Width(float32(from)*pg.step - rowGap).Shrink(0)
			}
			for i := from; i < to; i++ {
				cell := ui.Box(c.Key(ids[i])).Width(pg.step - rowGap).Shrink(0).SnapAlign(ui.Start)
				if shelf != "" {
					cell.Transition(shelfFlight(shelfMatch{shelf, ids[i]}))
				}
				cell.Children(func() { card(c, i) })
			}
			if to < len(ids) {
				ui.Box(c.Key("after")).Width(float32(len(ids)-to)*pg.step - rowGap).Shrink(0)
			}
		})
		// Each centered on the edge of the page, over the card it goes
		// toward.
		y := top + pg.art/2 - arrowSize/2
		if hovered && pg.st.X > 0.5 {
			a.rowArrow(c.Key("back"), pg, -1).Absolute().Left(pagePad - arrowSize/2).Top(y)
		}
		if hovered && pg.st.X < pg.max-0.5 {
			a.rowArrow(c.Key("next"), pg, 1).Absolute().Right(pagePad - arrowSize/2).Top(y)
		}
	})
	return ids[from:to]
}

// arrowSize is how wide the arrows over a row of home are.
const arrowSize = 36

// arrowFade is how an arrow over a row of home comes and goes.
var arrowFade = ui.ElementTransition{
	Enter: &ui.Motion{Opacity: 0, Scale: 0.85}, Duration: 180 * time.Millisecond,
	Exit: &ui.Motion{Opacity: 0, Scale: 0.85}, ExitDuration: 140 * time.Millisecond,
}

// rowArrow pages the row (pg) back if dir is -1 and on if 1: a round
// button, raised over the covers.
func (a *app) rowArrow(c *ui.Context, pg rowPager, dir int) ui.Element {
	p := a.pal
	icon, label := iconForward, locales.HomeScrollRight(pg.title)
	if dir < 0 {
		icon, label = iconBack, locales.HomeScrollLeft(pg.title)
	}
	b := ui.ButtonBase(c).Size(arrowSize, arrowSize).Center().Radius(999).Label(label).TextColor(p.text).Transition(arrowFade)
	fill := ui.RGBA(255, 255, 255, 0.94)
	if p.dark {
		fill = ui.RGBA(58, 58, 62, 0.94)
	}
	b.Background(fill).Shadow(0, 4, 14, -2, ui.RGBA(0, 0, 0, 0.24))
	pose := ui.Pose{}
	switch {
	case b.Pressed():
		pose.Scale = 0.92
	case b.Hovered():
		pose.Scale = 1.08
	}
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() { ui.Icon(c, icon).Size(16, 16) })
	if b.Clicked() {
		pg.page(dir)
	}
	return b
}

// scrollLock is the way a touchpad's scrolling over the rows of home
// goes, as it began: sideways, or up and down. Taken from how far it went
// either way over its first lockAfter DIPs, it holds until the scrolling,
// and the fling after it, rest for lockGap. Without it, the fingers going
// up and down drifted sideways enough to scroll a row under them, which
// took the scrolling from home: home stalled, and the row shook as it
// came to rest at a card again.
type scrollLock struct {
	axis   int     // lockNone, lockSideways or lockUpDown
	dx, dy float32 // how far it went each way before the axis was known
	last   time.Time
}

const (
	lockNone = iota
	lockSideways
	lockUpDown
)

const (
	lockAfter = 4
	lockGap   = 250 * time.Millisecond
)

// rowInput keeps the scrolling of a touchpad over the row (pg) to the way
// it began (scrollLock): sideways, the row scrolls, and stops at its ends;
// up and down, home scrolls, and the row stays. A mouse's wheel, which
// goes one way, scrolls as it would.
func (a *app) rowInput(pg rowPager) func(ui.InputEvent) bool {
	return func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputScroll || !ev.Precise {
			return false
		}
		l := &a.scrollLock
		if ev.Time.Sub(l.last) > lockGap {
			*l = scrollLock{}
		}
		l.last = ev.Time
		if l.axis == lockNone {
			l.dx += abs32(ev.DX)
			l.dy += abs32(ev.DY)
			if l.dx+l.dy >= lockAfter {
				l.axis = lockUpDown
				if l.dx > l.dy {
					l.axis = lockSideways
				}
			}
		}
		if l.axis == lockSideways {
			moves := ev.DX < 0 && pg.st.X > 0 || ev.DX > 0 && pg.st.X < pg.max
			return !moves
		}
		a.pageScroll.Y = max(0, min(a.pageScroll.Y+ev.DY, a.pageScroll.MaxY))
		return true
	}
}

// shelfSkeleton is n cards of a shelf of kind while they load, in columns
// at least min DIPs wide: round, for artists.
func (a *app) shelfSkeleton(c *ui.Context, s shimmer, kind string, n int, min float32) {
	if kind == artistKind {
		a.artistCardsSkeleton(c, s, n, min)
		return
	}
	a.playlistCardsSkeleton(c, s, n, min, false)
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
			hello = locales.GreetingNamed(hello, a.profile.Nickname)
		}
		a.heading(c, hello, locales.DateToday(now))
		s := a.pageShimmer(c)
		if len(a.daily) > 0 {
			a.dailyCard(c, now)
		} else if a.homeLoading {
			s.bone(c.Key("daily"), dailyRadius).Height(dailyHeight)
		}
		// Each row scrolls sideways, n cards across the page, and holds
		// rowLimit; its page, all of them. A playlist a row above holds
		// is left out of those below.
		n := a.columns(c, 168)
		seen := map[string]bool{}
		charts := takePlaylists(a.charts, seen, len(a.charts))
		if a.homeRows == nil {
			a.homeRows = map[string][]string{}
		}
		for i, section := range a.homeShelves() {
			if i == 1 && (len(charts) > 0 || a.homeLoading) {
				cols := min(4, a.columns(c, 260), max(2, len(charts)))
				pg := a.rowPager(c, chartsShelf, locales.HomeTrending(), len(charts), cols)
				pg.art = chartCardHeight
				a.shelfHeading(c.Key("top"), locales.HomeTrending(), locales.HomeAllCharts(), route{page: pageCharts}, chartsShelf)
				if len(charts) > 0 {
					a.homeRows[chartsShelf] = a.shelfRow(c.Key("charts"), chartsShelf, playlistIDs(charts), pg, func(c *ui.Context, i int) { a.chartCard(c, &charts[i]) })
				} else {
					a.chartCardsSkeleton(c, s, cols)
				}
			}
			row := section.take(seen, rowLimit)
			if row.len() == 0 && (!a.homeLoading || section.len() > 0) {
				continue
			}
			action := ""
			if section.len() > n {
				action = locales.HomeSeeAll()
			}
			pg := a.rowPager(c, section.id, section.title, row.len(), n)
			a.shelfHeading(c.Key("title-"+section.id), section.title, action, route{page: pageShelf, id: section.id}, section.id)
			if row.len() > 0 {
				a.homeRows[section.id] = a.shelfRow(c.Key(section.id), section.id, row.ids(), pg, a.card(row))
			} else {
				a.shelfSkeleton(c.Key(section.id), s, section.kind, n, 168)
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
			a.shelfPageHeading(c, section.title, locales.ShelfKind(section.kind), section.id)
			switch {
			case section.len() > 0:
				a.shelfGrid(c, a.rising(c), section, a.columns(c, 168))
			case a.homeLoading:
				bones(c, func() { a.shelfSkeleton(c, a.pageShimmer(c), section.kind, 2*a.columns(c, 168), 168) })
			default:
				a.retrySection(c, locales.ShelfFailed(section.kind), a.loadHome)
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
		ui.Button(c, locales.Retry()).OnClick(retry)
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
				a.shelfPageHeading(c, locales.Charts(), "YouTube Music · "+regions[at].title(), chartsShelf)
			})
			ui.Box(c).Margin(0, 0, 22, 0).Children(func() {
				labels := make([]string, len(regions))
				for i, r := range regions {
					labels[i] = r.title()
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
				a.retrySection(c.Key("chart-error"), locales.ChartsFailed(), retry)
			}
		})
		if len(d.charts) > 4 {
			block(c, "more", func() {
				r.title(a.section(c, locales.ChartsMore()), "§more")
				a.riseGrid(c, r, "", d.charts[4:], a.columns(c, 168), 28, a.playlistCard)
			})
		}
		seen := map[string]bool{}
		for _, pl := range d.charts {
			seen[pl.ID] = true
		}
		lists := takePlaylists(d.playlists, seen, len(d.playlists))
		title := locales.ChartsPicks(regions[a.selectedRegion()].title())
		switch code {
		case "HK":
			title = locales.ChartsPicksCantonese()
		case "TW":
			title = locales.ChartsPicksMandarin()
		}
		block(c, "picks", func() {
			r.title(a.section(c, title), "§picks")
			switch {
			case len(lists) > 0:
				a.riseGrid(c, r, "", lists, a.columns(c, 168), 28, a.playlistCard)
			case d.loadingPlaylists:
				bones(c, func() { a.playlistCardsSkeleton(c, s, 2*a.columns(c, 168), 168, false) })
			default:
				a.retrySection(c.Key("picks-error"), locales.ChartsPicksFailed(), retry)
			}
		})
	})
}
