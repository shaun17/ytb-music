package app

import (
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"image/draw"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"

	"ytb-music/internal/ytm"
)

// Refresh when the local calendar day changes, even across a year or time zone.
func TestDailyRenewed(t *testing.T) {
	jp := time.FixedZone("JST", 9*3600)
	before := time.Date(2026, 12, 31, 23, 59, 0, 0, jp)
	if !dailyRenewed(before.UTC(), before.Add(time.Minute)) {
		t.Fatal("missed local midnight")
	}
	if dailyRenewed(before.UTC(), before.Add(30*time.Second)) {
		t.Fatal("refreshed on the same local day")
	}
}

// The daily card's record turns in every frame while the day's songs play.
// It asked for no frames of its own, while the card's drawing that turns it
// did: MyGo repaints between builds only what asks, so the record showed a
// new angle only as the page was built again, about once a second, and
// jumped by most of a turn.
func TestDailyRecordTurnsEveryFrame(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	// The first cover, two of its quarters across from each other a green
	// shown nowhere else: on the sleeve, where it stays, and on the
	// record's label, where some of it shows past the sleeve at any angle.
	url := "https://example.com/daily.jpg"
	cover := image.NewRGBA(image.Rect(0, 0, 64, 64))
	draw.Draw(cover, cover.Bounds(), &image.Uniform{color.RGBA{128, 128, 128, 255}}, image.Point{}, draw.Src)
	for _, q := range []image.Rectangle{image.Rect(0, 0, 32, 32), image.Rect(32, 32, 64, 64)} {
		draw.Draw(cover, q, &image.Uniform{color.RGBA{0, 255, 0, 255}}, image.Point{}, draw.Src)
	}
	plain := image.NewRGBA(image.Rect(0, 0, 8, 8))
	draw.Draw(plain, plain.Bounds(), &image.Uniform{color.RGBA{128, 128, 128, 255}}, image.Point{}, draw.Src)
	gray := ui.NewBitmap(plain)
	a.art.add(url, &artwork{bmp: ui.NewBitmap(cover), tint: ui.RGB(128, 128, 128), used: time.Now()})
	a.art.add(url+"#backdrop", &artwork{bmp: gray, backdrop: gray, tint: ui.RGB(128, 128, 128), used: time.Now()})
	for i := range 3 {
		tr := ytm.Track{ID: fmt.Sprint(i), Name: fmt.Sprint("歌 ", i), Duration: 200000}
		if i == 0 {
			tr.Album.PicURL = url
		}
		a.daily = append(a.daily, tr)
	}
	a.pl.Cue(append([]ytm.Track(nil), a.daily...))
	a.pl.SetLyrics(nil)
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	out.Play()
	a.pl.Attach(out)
	defer out.Close()

	builds := 0
	tt := ui.NewTester(func(c *ui.Context) { builds++; a.view(c) }, 1180, 780)
	tt.Frame()
	// Out of its sleeve, and up to speed.
	tt.Advance(3 * time.Second)
	if ours, playing := a.dailyPlaying(); !ours || !playing {
		t.Fatal("the day's songs do not play")
	}
	last, b0 := greenAt(tt.Image()), builds
	turned := 0
	for range 60 {
		tt.Advance(time.Second / 60)
		if g := greenAt(tt.Image()); g != last {
			last = g
			turned++
		}
	}
	if turned < 55 {
		t.Errorf("over 60 frames the record turned in %d, the page built %d times", turned, builds-b0)
	}
}

// greenAt hashes where img shows the cover's green.
func greenAt(img *image.RGBA) uint64 {
	h := fnv.New64a()
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if c := img.RGBAAt(x, y); c.G > 200 && c.R < 40 && c.B < 40 {
				fmt.Fprintf(h, "%d,%d;", x, y)
			}
		}
	}
	return h.Sum64()
}
