package player

import (
	"io"
	"math"
	"testing"

	"github.com/egoist/mygo/audio"
)

// A toneSource is a stereo sound of n frames at rate, a tone on each side,
// which gives at most chunk samples at a time, as a decoder gives a packet.
type toneSource struct {
	rate        int
	left, right float64
	n, pos      int64
	chunk       int
}

func (s *toneSource) SampleRate() int { return s.rate }
func (s *toneSource) Channels() int   { return 2 }
func (s *toneSource) Len() int64      { return s.n }

func (s *toneSource) SetPosition(frame int64) error {
	s.pos = frame
	return nil
}

func (s *toneSource) Read(dst []float32) (int, error) {
	n := 0
	for n+1 < min(len(dst), s.chunk) && s.pos < s.n {
		dst[n], dst[n+1] = tone(s.left, s.pos, s.rate), tone(s.right, s.pos, s.rate)
		n += 2
		s.pos++
	}
	if n == 0 {
		return 0, io.EOF
	}
	return n, nil
}

func tone(freq float64, frame int64, rate int) float32 {
	return float32(0.5 * math.Sin(2*math.Pi*freq*float64(frame)/float64(rate)))
}

// readToEnd reads the rest of d, at most size samples at a time.
func readToEnd(t *testing.T, d audio.Decoder, size int) []float32 {
	t.Helper()
	var out []float32
	buf := make([]float32, size)
	for {
		n, err := d.Read(buf)
		out = append(out, buf[:n]...)
		if err == io.EOF {
			return out
		}
		if err != nil || n == 0 {
			t.Fatalf("read %d, %v, after %d samples", n, err, len(out))
		}
	}
}

// A song at 44.1 kHz comes to the output's rate as it was, high notes too.
// Package audio brought it there before, and left tones of its own over
// every song, 26 dB under a 10 kHz one and 14 dB under one of 15 kHz.
func TestResampleAddsNoNoise(t *testing.T) {
	for _, rate := range []int{44100, 22050, 96000} {
		for _, f := range [][2]float64{{440, 3000}, {5000, 8000}, {10000, 15000}} {
			if f[1] > 0.42*float64(rate) {
				continue
			}
			d := resample(&toneSource{rate: rate, left: f[0], right: f[1], n: int64(rate / 4), chunk: 2048})
			out := readToEnd(t, d, 4096)
			for side, freq := range f {
				var noise, signal float64
				// Away from the ends, where the tone starts and stops.
				for i := 500; i < len(out)/2-500; i++ {
					want := float64(tone(freq, int64(i), outputRate))
					e := float64(out[2*i+side]) - want
					noise, signal = noise+e*e, signal+want*want
				}
				if db := 10 * math.Log10(signal/noise); db < 75 {
					t.Errorf("%d Hz: noise only %.1f dB under a tone of %v Hz", rate, db, freq)
				}
			}
		}
	}
}

// The sound lasts as long as its source, however much of it is asked for
// at a time, and from a frame seeked to plays as it does when it plays
// through: by the start and the end too, where the filter reaches past
// the song.
func TestResampleSeek(t *testing.T) {
	open := func(chunk int) audio.Decoder {
		return resample(&toneSource{rate: 44100, left: 440, right: 9000, n: 10007, chunk: chunk})
	}
	d := open(2048)
	ref := readToEnd(t, d, 4096)
	if want := int64(math.Ceil(10007 * 48000.0 / 44100)); d.Len() != want || int64(len(ref)) != 2*want {
		t.Fatalf("%d frames, and %d play, want %d", d.Len(), len(ref)/2, want)
	}
	if got := readToEnd(t, open(6), 10); len(got) != len(ref) || maxDiff(got, ref) != 0 {
		t.Errorf("%d samples a little at a time, off by up to %g, want %d", len(got), maxDiff(got, ref), len(ref))
	}
	for _, frame := range []int64{0, 1, 20, 5000, 4999, d.Len() - 40, d.Len() - 1, d.Len(), d.Len() + 100} {
		if err := d.SetPosition(frame); err != nil {
			t.Fatal(err)
		}
		want := ref[2*min(frame, d.Len()):]
		if got := readToEnd(t, d, 4096); len(got) != len(want) || maxDiff(got, want) != 0 {
			t.Errorf("from frame %d: %d samples, off by up to %g, want %d", frame, len(got), maxDiff(got, want), len(want))
		}
	}
}

// BenchmarkResample is what a second of a song costs to resample.
func BenchmarkResample(b *testing.B) {
	src := &toneSource{rate: 44100, left: 440, right: 9000, n: 44100, chunk: 2048}
	d := resample(src)
	buf := make([]float32, 4096)
	for b.Loop() {
		d.SetPosition(0)
		for {
			if _, err := d.Read(buf); err != nil {
				break
			}
		}
	}
}
