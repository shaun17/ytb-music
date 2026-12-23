package app

import (
	"github.com/egoist/mygo/ui"

	"ytb-music/internal/ytm"
	"ytb-music/locales"
)

// The cards of the radios of home's popular shelves, as Spotify's home
// has them. The artists of the charts are search's artists' cards, and
// their newest releases albums' cards.

// radioCard is an artist's radio: their round photo on a tile of its
// color, marked a radio. Its button plays the radio, or pauses it; the
// rest of it plays it too, or, playing, opens Now Playing.
func (a *app) radioCard(c *ui.Context, r *artistRadio) {
	p := a.pal
	name, title := mixRadio(r), locales.RadioOf(r.Artist.Name)
	card := ui.ButtonBase(c).Column().Gap(10).AlignItems(ui.Stretch).Justify(ui.Start).FocusRing(false).Label(title)
	hovered := card.Hovered()
	card.Children(func() {
		art := ui.Box(c).AspectRatio(1).Radius(10).Center()
		lift := ui.Pose{}
		if hovered {
			lift = ui.Pose{Y: -3}
			art.Shadow(0, 12, 28, -6, p.cardShade)
		} else {
			art.Shadow(0, 2, 8, -2, p.cardShade)
		}
		art.AnimatePose(lift, ui.Snappy)
		// The tile takes the photo's color as it loads: a deeper shade,
		// for the white of its mark to read on.
		tile := p.hover
		if photo := a.art.get(ytm.Sized(r.Photo, 400), false); photo != nil && !photo.failed {
			tile = photo.tint.Mix(ui.RGB(0, 0, 0), 0.3)
		}
		art.Background(art.AnimateColor("tile", tile, artFade))
		art.Children(func() {
			ui.Box(c).WidthPercent(64).AspectRatio(1).Radius(999).Shadow(0, 6, 18, -4, ui.RGBA(0, 0, 0, 0.35)).Children(func() {
				a.coverFill(c, r.Photo, 400, 999)
			})
			a.coverPlayAs(c, a.radioPlay(name), title, 10, 52, hovered, func() { a.startArtistRadio(r) })
			// Over the frost, which would smudge it.
			ui.Row(c).Absolute().Top(8).Left(8).Padding(2, 7).Radius(999).Gap(4).AlignItems(ui.Center).PassThrough().
				Background(ui.RGBA(0, 0, 0, 0.35)).TextColor(white).Children(func() {
				ui.Icon(c, iconRadio).Size(10, 10)
				ui.Text(c, locales.Radio()).FontSize(10.5).FontWeight(600)
			})
		})
		ui.Text(c, title).FontSize(13).FontWeight(500).MaxLines(2).LineHeight(1.35)
		ui.Text(c, locales.RadioBlurb()).FontSize(12).TextColor(p.muted).SingleLine().Margin(-6, 0, 0, 0)
	})
	if card.Clicked() {
		if a.pl.Radio() == name {
			a.nowPlaying = true
		} else {
			a.startArtistRadio(r)
		}
	}
}

// radioPlay is the playState of the radio name.
func (a *app) radioPlay(name string) playState {
	active := a.pl.Radio() == name && a.pl.Current() != nil && a.pl.Err() == ""
	return playState{
		active:  active,
		loading: a.selection == a.pl.Selection() && a.radioStarting == name || active && a.pl.Loading() && a.pl.Playing(),
		playing: active && a.pl.Playing(),
	}
}
