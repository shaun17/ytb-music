package app

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"ytb-music/internal/ytm"
)

// shelvesApp is an app signed in, whose home has three full shelves of
// playlists, each cover a color of its own.
func shelvesApp() *app {
	a := newTestApp()
	a.profile = &ytm.Profile{UserID: "A", Nickname: "灯"}
	for i := range 36 {
		pl := coverOf(a, fmt.Sprint("P", i), fmt.Sprint("歌单 ", i), coverHue(float32(i)/36, 0.55, 0.85))
		switch i / 12 {
		case 0:
			a.featured = append(a.featured, pl)
		case 1:
			a.discover = append(a.discover, pl)
		default:
			a.moods = append(a.moods, pl)
		}
	}
	return a
}

// chartsApp is shelvesApp with charts: four on home, and Japan's twelve
// on the charts page, the first of them one of home's, with eight picks.
func chartsApp() *app {
	a := shelvesApp()
	d := &regionData{chartsAt: time.Now(), playlistsAt: time.Now()}
	for i := range 20 {
		pl := coverOf(a, fmt.Sprint("C", i), fmt.Sprint("榜单 ", i), chartHue(i))
		pl.Preview = []ytm.ChartLine{{First: "第一首", Second: "歌手"}, {First: "第二首", Second: "歌手"}, {First: "第三首", Second: "歌手"}}
		if i < 12 {
			d.charts = append(d.charts, pl)
		} else {
			d.playlists = append(d.playlists, pl)
		}
	}
	a.charts = []ytm.Playlist{d.charts[0]}
	for i := range 3 {
		pl := coverOf(a, fmt.Sprint("H", i), fmt.Sprint("热门 ", i), chartHue(20+i))
		pl.Preview = d.charts[0].Preview
		a.charts = append(a.charts, pl)
	}
	a.regions = map[string]*regionData{"JP": d}
	return a
}

// chartHue is the color of the cover of chart, or pick, i of chartsApp.
func chartHue(i int) color.RGBA { return coverHue(float32(i)/23, 0.9, 0.6) }

// coverOf is a playlist whose cover is all of color col.
func coverOf(a *app, id, name string, col color.RGBA) ytm.Playlist {
	url := "https://example.com/" + id + ".jpg"
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	draw.Draw(img, img.Bounds(), &image.Uniform{col}, image.Point{}, draw.Src)
	for _, px := range []int{400, 200} {
		a.art.add(ytm.Sized(url, px), &artwork{bmp: ui.NewBitmap(img), used: time.Now()})
	}
	return ytm.Playlist{ID: id, Name: name, CoverURL: url}
}

// coverHue is the color of hue h, saturation s and value v.
func coverHue(h, s, v float32) color.RGBA {
	i := int(h * 6)
	f := h*6 - float32(i)
	p, q, t := v*(1-s), v*(1-f*s), v*(1-(1-f)*s)
	r, g, b := [6]float32{v, q, p, p, t, v}[i%6], [6]float32{t, v, v, q, p, p}[i%6], [6]float32{p, p, t, v, v, q}[i%6]
	return color.RGBA{uint8(r * 255), uint8(g * 255), uint8(b * 255), 255}
}

// film saves to name in dir, as turn turns the page, frames a few
// hundredths of a second apart: halved, nearest, enough to see what moves
// where.
func film(tt *ui.Tester, dir, name string, turn func()) {
	at := []time.Duration{0, 30, 60, 100, 150, 220, 320, 450, 700}
	const scale = 2
	w, h := 1180/scale, 780/scale
	out := image.NewRGBA(image.Rect(0, 0, w*3, h*3))
	turn()
	var was time.Duration
	for i, d := range at {
		tt.Advance(d*time.Millisecond - was)
		was = d * time.Millisecond
		shot := tt.Image()
		b := shot.Bounds()
		r := image.Rect(i%3*w, i/3*h, (i%3+1)*w, (i/3+1)*h)
		for y := range h {
			for x := range w {
				out.Set(r.Min.X+x, r.Min.Y+y, shot.At(b.Min.X+x*scale*b.Dx()/1180, b.Min.Y+y*scale*b.Dy()/780))
			}
		}
	}
	f, _ := os.Create(filepath.Join(dir, name))
	png.Encode(f, out)
	f.Close()
}

// With NM_FRAMES set, saves a shelf and the charts opening from home into
// their pages, and closing back, and the charts loading into their page,
// and those of another region taking their place.
func TestShelfTurnFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	a := chartsApp()
	tt := ui.NewTester(a.view, 1180, 780)
	tt.Frame()
	tt.Advance(time.Second)
	for _, link := range []struct{ name, label string }{{"shelf", "查看全部 发现好音乐"}, {"charts", "全部榜单 正在流行"}} {
		film(tt, dir, link.name+"-open.png", func() {
			if err := tt.Click(link.label); err != nil {
				t.Fatal(err)
			}
		})
		tt.Advance(time.Second)
		film(tt, dir, link.name+"-close.png", func() { tt.Key(0, ui.KeyBack) })
		tt.Advance(time.Second)
	}
	d := a.regions["JP"]
	charts, picks := d.charts, d.playlists
	d.charts, d.playlists, d.loadingCharts, d.loadingPlaylists = nil, nil, true, true
	if err := tt.Click("全部榜单 正在流行"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	film(tt, dir, "charts-load.png", func() {
		d.charts, d.playlists, d.loadingCharts, d.loadingPlaylists = charts, picks, false, false
		tt.Frame()
	})
	// Hong Kong's, loaded before, the other way round.
	hk := &regionData{chartsAt: time.Now(), playlistsAt: time.Now()}
	for i := len(charts) - 1; i >= 0; i-- {
		pl := charts[i]
		pl.ID += "-hk"
		hk.charts = append(hk.charts, pl)
	}
	a.regions["HK"] = hk
	tt.Advance(time.Second)
	film(tt, dir, "charts-region.png", func() {
		if err := tt.Click("香港"); err != nil {
			t.Fatal(err)
		}
	})
}

// Leaving home, or the charts, for a playlist shows the playlist's page
// at once, with no copy of the page left fading out under it, as one does
// going between home and a page it opens into.
func TestLeavingHomeLeavesNoCopy(t *testing.T) {
	for _, from := range []struct {
		page     pageKind
		id, name string
		cover    color.RGBA
	}{{pageHome, "P1", "歌单 1", coverHue(1.0/36, 0.55, 0.85)}, {pageCharts, "C1", "榜单 1", chartHue(1)}} {
		a := chartsApp()
		a.route = route{page: from.page}
		a.playlists[from.id] = &ytm.Playlist{ID: from.id, Name: from.name, CoverURL: "https://example.com/" + from.id + ".jpg", Tracks: []ytm.Track{{ID: "t", Name: "示例曲目"}}}
		tt := ui.NewTester(a.view, 1180, 780)
		tt.Frame()
		tt.Advance(time.Second)
		// The colors of the covers but the one opened, which its page shows.
		others := map[color.RGBA]bool{}
		for i := range 36 {
			others[coverHue(float32(i)/36, 0.55, 0.85)] = true
		}
		for i := range 23 {
			others[chartHue(i)] = true
		}
		delete(others, from.cover)
		if from.page == pageHome {
			card, ok := tt.Find(from.name)
			if !ok {
				t.Fatalf("no card %s", from.name)
			}
			// On its name, under the cover and its play button.
			tt.ClickAt(card.X+card.W/2, card.Y+card.H-4)
		} else if err := tt.Click(from.name); err != nil {
			t.Fatal(err)
		}
		if a.route != (route{page: pagePlaylist, id: from.id}) {
			t.Fatalf("opened %+v", a.route)
		}
		img := tt.Image()
		b := img.Bounds()
		left := b.Min.X + int(float32(sidebarWidth)*float32(b.Dx())/1180) + 2
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := left; x < b.Max.X; x++ {
				if others[img.RGBAAt(x, y)] {
					t.Fatalf("leaving page %v, its covers still show, at (%d, %d)", from.page, x, y)
				}
			}
		}
	}
}
