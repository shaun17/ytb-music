package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"

	"ytb-music/internal/player"
	"ytb-music/internal/ytm"
	"ytb-music/locales"
)

const pagePad = 40

// columns returns how many cards of at least min DIPs fit across the page.
func (a *app) columns(c *ui.Context, min float32) int {
	return max(2, int((a.innerWidth(c)+20)/(min+20)))
}

// innerWidth is how wide the page's content is, inside its padding.
func (a *app) innerWidth(c *ui.Context) float32 {
	w, _ := c.Size()
	return w - sidebarWidth - 2*pagePad
}

func (a *app) heading(c *ui.Context, title, sub string) {
	ui.Column(c).Gap(4).Margin(0, 0, 18, 0).Children(func() {
		if sub != "" {
			ui.Text(c, sub).FontSize(12).FontWeight(600).TextColor(a.pal.muted).LetterSpacing(0.4)
		}
		ui.Text(c, title).FontSize(30).FontWeight(700).LetterSpacing(-0.6)
	})
}

func (a *app) section(c *ui.Context, title string) ui.Element {
	return ui.Text(c, title).FontSize(19).FontWeight(700).LetterSpacing(-0.3).Margin(34, 0, 14, 0)
}

// playlistCard is a square cover with the playlist's name below: it lifts
// under the pointer, and frosts over with a play button (coverPlay).
func (a *app) playlistCard(c *ui.Context, pl *ytm.Playlist) {
	if a.coverCard(c, pl.ID, pl.Name, pl.Cover(), pl.PlayCount, pl.UpdateFreq, func() { a.loadPlaylist(pl.ID, true) }) {
		a.open(route{page: pagePlaylist, id: pl.ID})
	}
}

// coverCard is a playlist's card, or a podcast's: its cover, with how many
// times it was played on it, over its name and a line under that. The
// button in the cover's frost calls play; it reports whether the rest was
// clicked.
func (a *app) coverCard(c *ui.Context, id, name, cover string, playCount float64, sub string, play func()) bool {
	p := a.pal
	// From the top: a grid stretches the cards of a row as tall as the
	// tallest, whose name or line under it takes two lines.
	card := ui.ButtonBase(c).Column().Gap(10).AlignItems(ui.Stretch).Justify(ui.Start).FocusRing(false).Label(name)
	hovered := card.Hovered()
	card.Children(func() {
		art := ui.Box(c).AspectRatio(1).Radius(10)
		lift := ui.Pose{}
		if hovered {
			lift = ui.Pose{Y: -3}
			art.Shadow(0, 12, 28, -6, p.cardShade)
		} else {
			art.Shadow(0, 2, 8, -2, p.cardShade)
		}
		art.AnimatePose(lift, ui.Snappy)
		art.Children(func() {
			a.coverFill(c, cover, 400, 10)
			a.coverPlay(c, id, name, 10, 52, hovered, play)
			if playCount > 0 {
				// Over the frost, which would smudge it.
				ui.Row(c).Absolute().Top(8).Right(8).Padding(2, 7).Radius(999).Gap(3).AlignItems(ui.Center).PassThrough().
					Background(ui.RGBA(0, 0, 0, 0.35)).TextColor(ui.RGB(255, 255, 255)).Children(func() {
					ui.Icon(c, iconHeadset).Size(10, 10)
					ui.Text(c, plays(playCount)).FontSize(10.5).FontWeight(600)
				})
			}
		})
		ui.Text(c, name).FontSize(13).FontWeight(500).MaxLines(2).LineHeight(1.35)
		if sub != "" {
			ui.Text(c, sub).FontSize(12).TextColor(p.muted).SingleLine().Margin(-6, 0, 0, 0)
		}
	})
	return card.Clicked()
}

// coverFill fills its parent with a cover, its corners rounded by radius.
// The cover rounds itself rather than its parent clipping it: a clip moved
// by a transform, as a card lifting under the pointer, is drawn on the CPU.
func (a *app) coverFill(c *ui.Context, url string, px int, radius float32) {
	bmp := bitmap(a.art.get(ytm.Sized(url, px), false))
	box := ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(radius)
	in := artIn(box, bmp)
	if in < 1 {
		box.Background(a.pal.hover)
	}
	box.Children(func() { artImage(c, bmp, radius, in) })
}

// playState is how what a cover plays plays: whether the player plays it
// (active), whether it is on its way (loading), and whether it is playing.
type playState struct{ active, loading, playing bool }

// playlistPlay is the playState of the playlist id.
func (a *app) playlistPlay(id string) playState {
	active := id != "" && a.pl.PlaylistID() == id && a.pl.Current() != nil && a.pl.Err() == ""
	return playState{
		active:  active,
		loading: a.waitingFor(id) || active && a.pl.Loading() && a.pl.Playing(),
		playing: active && a.pl.Playing(),
	}
}

// coverPlay frosts a playlist's cover, or a podcast's, under the pointer,
// and while it plays, the cover showing through, with a button in the
// middle that plays it without opening it: the rest of the frost lets
// clicks through to the card. The button's glyph is glyph DIPs, and the
// frost as round as a cover of radius DIPs.
func (a *app) coverPlay(c *ui.Context, id, name string, radius, glyph float32, shown bool, play func()) {
	a.coverPlayAs(c, a.playlistPlay(id), name, radius, glyph, shown, play)
}

// coverPlayAs is coverPlay for what plays as st says.
func (a *app) coverPlayAs(c *ui.Context, st playState, name string, radius, glyph float32, shown bool, play func()) {
	active, loading, playing := st.active, st.loading, st.playing
	label := locales.Play()
	switch {
	case loading:
		label = locales.Loading()
	case playing:
		label = locales.Pause()
	case active:
		label = locales.Resume()
	}
	veil := ui.Box(c.Key("veil")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(radius).PassThrough().Center()
	if c.Preferences().ReduceTransparency {
		veil.Background(ui.RGBA(0, 0, 0, 0.45))
	} else {
		// A light frost, the cover still showing through, darkened a
		// little for the white to read.
		veil.Material(glass.Blur{Radius: 4}).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, ui.RGBA(0, 0, 0, 0.12), radius)
		})
	}
	// The veil shows with its button, which is inside it and so built in
	// it: its pose follows once the button says whether it has the focus.
	on, clicked := shown || active || loading, false
	veil.Children(func() {
		// The glyph alone, with a little room around it to take the
		// pointer: past that, the frost opens the card, as nothing shows
		// where the button ends.
		b := ui.ButtonBase(c.Key("play")).Size(glyph*1.25, glyph*1.25).Center().
			TextColor(white).Label(label + " " + name)
		on = on || b.Focused()
		pose := ui.Pose{Scale: 0.82}
		if on {
			pose.Scale = 1
			switch {
			case b.Pressed():
				pose.Scale = 0.9
			case b.Hovered():
				pose.Scale = 1.08
			}
		}
		b.AnimatePose(pose, ui.Snappy)
		still := c.Preferences().ReduceMotion
		b.Children(func() {
			switch {
			case loading:
				ui.Spinner(c).Size(glyph*0.7, glyph*0.7).TextColor(white)
			case playing && !b.Hovered() && !still && a.pl.Ready():
				ui.Box(c).Size(glyph*1.05, glyph*0.9).Draw(func(p *ui.Painter, r ui.Rect) {
					lv, live := a.pl.Levels()
					a.cardBars.step(p.Now(), lv, live)
					minH := r.W * 0.1
					eachBar(r, &a.cardBars, 4, minH, func(bar ui.Rect) {
						p.Shadow(bar, bar.W/2, 0, 1, 6, 0, glyphShade)
						p.Fill(bar, white, bar.W/2)
					})
					if live || a.cardBars.group(0, player.Bands) > 0.01 {
						p.AnimationFrameRate(dailyRate)
					}
				})
			case playing:
				veilIcon(c, iconPause, glyph, 0)
			default:
				// The triangle's middle is left of its box's.
				veilIcon(c, iconPlay, glyph, glyph/12)
			}
		})
		clicked = b.Clicked()
	})
	fade := float32(1)
	if on {
		fade = 0
	}
	veil.AnimatePose(ui.Pose{Fade: fade}, ui.Smooth)
	if clicked && !loading {
		play()
	}
}

// glyphShade is the shadow under what shows white over a cover, for it to
// stand out on a light one.
var glyphShade = ui.RGBA(0, 0, 0, 0.32)

// veilIcon is icon, size DIPs and white, moved right by nudge, over its
// own shadow.
func veilIcon(c *ui.Context, icon *ui.SVG, size, nudge float32) {
	ui.Box(c).Size(size, size).Margin(0, 0, 0, nudge).Children(func() {
		ui.Icon(c, icon).Absolute().Top(1).Left(0).Size(size, size).TextColor(glyphShade).Blur(size / 12)
		ui.Icon(c, icon).Absolute().Top(0).Left(0).Size(size, size)
	})
}

// chartCardHeight is how tall a chart's card is: its cover, and the
// padding around it.
const chartCardHeight = 84 + 2*12

// chartCard shows a chart with its top three songs beside its cover.
func (a *app) chartCard(c *ui.Context, pl *ytm.Playlist) {
	p := a.pal
	card := ui.ButtonBase(c).Gap(14).Padding(12).Radius(14).AlignItems(ui.Center).FocusRing(false).Label(pl.Name)
	hovered := card.Hovered()
	bg := p.hover
	if hovered {
		bg = p.press
	}
	card.Background(card.AnimateColor("bg", bg, ui.Animation{Duration: 140 * time.Millisecond}))
	card.Children(func() {
		ui.Box(c).Size(84, 84).Radius(9).Shadow(0, 3, 10, -2, p.cardShade).Children(func() {
			a.coverFill(c, pl.Cover(), 200, 9)
			a.coverPlay(c, pl.ID, pl.Name, 9, 30, hovered, func() { a.loadPlaylist(pl.ID, true) })
		})
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(5).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Baseline).Children(func() {
				ui.Text(c, pl.Name).FontSize(14).FontWeight(700).SingleLine()
				ui.Text(c, pl.UpdateFreq).FontSize(11).TextColor(p.faint).SingleLine()
			})
			for i, line := range pl.Preview {
				ui.Row(c).Gap(7).Children(func() {
					ui.Textf(c, "%d", i+1).FontSize(12).FontWeight(700).Width(10).FontFeatures("tnum").TextColor(p.muted)
					ui.RichText(c,
						ui.Span{Text: line.First, Weight: 500},
						ui.Span{Text: "  " + line.Second, Color: p.muted},
					).FontSize(12).SingleLine().Shrink(1).MinWidth(0)
				})
			}
		})
	})
	if card.Clicked() {
		a.open(route{page: pagePlaylist, id: pl.ID})
	}
}

func (a *app) playlistPage(c *ui.Context) {
	id := a.route.id
	pl := a.playlists[id]
	if pl == nil {
		if !a.loadingPl[id] {
			a.centered(c, a.plErr[id], func() { a.loadPlaylist(id, false) })
			return
		}
		s := a.pageShimmer(c)
		a.trackSkeleton(c, s, true, func(c *ui.Context) { a.playlistHeaderSkeleton(c, s) })
		return
	}
	var foot []func(*ui.Context)
	if a.loadingPl[id] {
		// The rest of a long playlist, on its way.
		foot = append(foot, func(c *ui.Context) {
			ui.Text(c, locales.LoadingSongs()).FontSize(12).TextColor(a.pal.muted).Padding(16, 0)
		})
	} else if a.plRest[id] != "" {
		foot = append(foot, func(c *ui.Context) {
			ui.Row(c).Gap(12).AlignItems(ui.Center).Padding(16, 0).Children(func() {
				ui.Text(c, locales.PlaylistRestFailed()).FontSize(12).TextColor(a.pal.muted)
				if ui.Button(c.Key("retry-rest"), locales.Retry()).Clicked() {
					a.retryPlaylistRest(id)
				}
			})
		})
	}
	a.trackRows(c, pl.Tracks, true, func(c *ui.Context) { a.playlistHeader(c, pl) }, foot...)
}

func (a *app) playlistHeader(c *ui.Context, pl *ytm.Playlist) {
	p := a.pal
	ui.Row(c).Gap(28).AlignItems(ui.End).Padding(0, 0, 26, 0).Children(func() {
		ui.Box(c).Size(212, 212).Radius(14).Shadow(0, 18, 40, -10, p.cardShade).Children(func() {
			a.coverFill(c, pl.Cover(), 600, 14)
		})
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
			kind := locales.Playlist()
			if pl.UpdateFreq != "" {
				kind = locales.PlaylistChart(pl.UpdateFreq)
			}
			ui.Text(c, kind).FontSize(12).FontWeight(600).TextColor(p.accent)
			ui.Text(c, pl.Name).FontSize(30).FontWeight(800).LetterSpacing(-0.6).MaxLines(2).LineHeight(1.2)
			var meta []string
			if pl.Creator.Nickname != "" {
				meta = append(meta, pl.Creator.Nickname)
			}
			meta = append(meta, locales.SongCount(len(pl.Tracks)))
			if pl.PlayCount > 0 {
				meta = append(meta, locales.PlaylistPlays(plays(pl.PlayCount)))
			}
			ui.Text(c, strings.Join(meta, " · ")).FontSize(13).TextColor(p.muted)
			if d := strings.TrimSpace(pl.Description); d != "" {
				ui.Text(c, strings.ReplaceAll(d, "\n", " ")).FontSize(12.5).TextColor(p.muted).MaxLines(2).LineHeight(1.45).Margin(2, 0, 0, 0)
			}
			ui.Row(c).Gap(10).Margin(10, 0, 0, 0).Children(func() {
				if pillButton(c.Key("play"), iconPlay, locales.Play(), p.accent, p.onAccent).Clicked() {
					if a.pl.Shuffle() {
						a.pl.ToggleShuffle()
					}
					a.startPlaylist(pl.ID, pl)
				}
				if pillButton(c.Key("shuffle"), iconShuffle, locales.Shuffle(), p.hover.Over(p.bg), p.text).Clicked() {
					if !a.pl.Shuffle() {
						a.pl.ToggleShuffle()
					}
					a.startPlaylist(pl.ID, pl)
				}
				if a.savable(pl) {
					icon, label := iconPlus, locales.PlaylistSave()
					if a.isSaved(pl) {
						icon, label = iconCheck, locales.PlaylistSaved()
					}
					if pillButton(c.Key("save"), icon, label, p.hover.Over(p.bg), p.text).Clicked() {
						a.toggleSaved(*pl)
					}
				}
				if mine := a.editable(pl.ID); mine != nil {
					more := iconButton(c.Key("more"), iconMore, 18, p.muted, locales.More())
					more.Menu(func(m *ui.Menu) {
						if m.Item(locales.PlaylistRenameMenu()).Chosen() {
							a.startRename(mine)
						}
						m.Separator()
						if m.Item(locales.PlaylistDeleteMenu()).Chosen() {
							a.confirmDelete(mine)
						}
					})
				}
				switch {
				case pl.SpecialType != 5:
				case a.pl.Radio() == heartRadio:
					if pillButton(c.Key("heart"), iconX, locales.HeartExit(), p.hover.Over(p.bg), p.text).Clicked() {
						a.exitRadio()
					}
				default:
					label := locales.Heart()
					if a.selection == a.pl.Selection() && a.radioStarting == heartRadio {
						label = locales.HeartStarting()
					}
					if pillButton(c.Key("heart"), iconHeartFill, label, p.hover.Over(p.bg), p.text).Clicked() {
						a.startHeartMode()
					}
				}
			})
		})
	})
}

// trackRows lists tracks under a header, which scrolls with them; a click
// plays the list from the track clicked.
func (a *app) trackRows(c *ui.Context, tracks []ytm.Track, covers bool, header func(c *ui.Context), footer ...func(c *ui.Context)) {
	p := a.pal
	cur := a.pl.Current()
	// A song's menu can take it out of the playlist it is listed in.
	var pid string
	if a.route.page == pagePlaylist {
		pid = a.route.id
	}
	w, _ := c.Size()
	// An album's page has no column of the album its songs are on.
	wide := w-sidebarWidth > 820 && a.route.page != pageAlbum
	top, bottom := a.insets(c)
	// Rows out of view are not built, their marks with them: a list
	// scrolled away from its start or end has content under the bars.
	a.underTop, a.underBottom = true, true
	rows := len(tracks) + 1 + len(footer)
	ui.List(c.Key(a.route), &a.trackList, rows, func(i int) {
		if i == 0 {
			ui.Column(c).Children(func() {
				a.startMark(c)
				header(c)
			})
			return
		}
		if i == rows-1 {
			defer a.endMark(c)
		}
		if i > len(tracks) {
			footer[i-len(tracks)-1](c)
			return
		}
		i--
		tr := &tracks[i]
		playing := cur != nil && cur.ID == tr.ID
		row := ui.ButtonBase(c.Key(tr.ID)).Height(54).PaddingX(12).Gap(14).Radius(10).AlignItems(ui.Center).FocusRing(false).Label(tr.Name).
			ContextMenu(a.songItems(tr, pid))
		hovered := row.Hovered()
		bg := ui.Transparent
		switch {
		case playing:
			bg = p.accent.Alpha(0.09)
		case hovered:
			bg = p.hover
		}
		row.Background(row.AnimateColor("bg", bg, ui.Animation{Duration: 100 * time.Millisecond}))
		if !tr.Playable() {
			row.Opacity(0.42)
		}
		row.Children(func() {
			ui.Box(c).Width(26).Center().Children(func() {
				switch {
				case playing:
					a.nowPlayingBars(c)
				case hovered && tr.Playable():
					ui.Icon(c, iconPlay).Size(13, 13).TextColor(p.text)
				default:
					ui.Textf(c, "%d", i+1).FontSize(13).FontFeatures("tnum").TextColor(p.faint)
				}
			})
			if covers {
				a.cover(c, tr.Album.PicURL, 96, 38, 6)
			}
			ui.Column(c).Grow(3).Basis(0).MinWidth(0).Gap(3).Children(func() {
				name := p.text
				if playing {
					name = p.accent
				}
				spans := []ui.Span{{Text: tr.Name, Weight: 500, Color: name}}
				if len(tr.Alias) > 0 {
					spans = append(spans, ui.Span{Text: "（" + tr.Alias[0] + "）", Color: p.faint})
				}
				ui.RichText(c, spans...).FontSize(14).SingleLine()
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					if !tr.Playable() {
						ui.Text(c, locales.TrackUnplayable()).FontSize(9).FontWeight(800).TextColor(p.accent).Padding(0, 4).Radius(3).Border(1, p.accent.Alpha(0.6))
					} else if tr.Video() == tr.ID {
						// A music video, which the video tab shows.
						ui.Text(c, "MV").FontSize(9).FontWeight(800).TextColor(p.muted).Padding(0, 4).Radius(3).Border(1, p.muted.Alpha(0.6))
					}
					a.artistLinks(c, tr, p.muted, p.text).FontSize(12.5).SingleLine().Shrink(1).MinWidth(0)
					if tr.Reason != "" {
						ui.Text(c, tr.Reason).FontSize(10.5).FontWeight(600).TextColor(p.accent).Padding(1, 6).Radius(999).Background(p.accent.Alpha(0.1)).SingleLine()
					}
				})
			})
			if wide {
				album := ui.RichText(c).Grow(2).Basis(0).MinWidth(0).FontSize(12.5).TextColor(p.muted).SingleLine()
				album.Children(func() {
					if tr.Album.ID == "" {
						ui.Text(c, tr.Album.Name)
					} else {
						a.link(c.Key("album"), tr.Album.Name, p.muted, p.text, route{page: pageAlbum, id: tr.Album.ID})
					}
				})
			}
			// A liked song's heart shows; the others' as the pointer is on them.
			ui.Box(c).Size(32, 32).Center().Children(func() {
				if a.liked[tr.ID] || hovered {
					a.likeButton(c.Key("like"), tr, 15, p.muted)
				}
			})
			ui.Text(c, clock(tr.Length())).FontSize(12.5).FontFeatures("tnum").TextColor(p.faint).Width(44).TextAlign(ui.End)
		})
		if row.Clicked() && tr.Playable() {
			a.pl.PlayPlaylist(pid, tracks, i)
		}
	}).Grow(1).Padding(top+pageGap, pagePad-12, bottom+32, pagePad-12).ScrollbarInsets(top, 0, bottom, 0)
}

// nowPlayingBars dance in the row of the track playing.
func (a *app) nowPlayingBars(c *ui.Context) {
	color := a.pal.accent
	ui.Box(c).Size(16, 14).Draw(func(p *ui.Painter, r ui.Rect) {
		lv, live := a.pl.Levels()
		a.rowBars.step(p.Now(), lv, live)
		drawBars(p, r, &a.rowBars, 4, color, 2.5)
		if live || a.rowBars.group(0, player.Bands) > 0.01 {
			p.AnimationFrame()
		}
	})
}
