package player

import (
	"io"
	"math"
	"sync"

	"github.com/egoist/mygo/audio"
)

// outputRate is the rate package audio mixes at. It brings a sound at any
// other to it by a cubic through the nearest four frames, which leaves
// tones that were not in the song: 26 dB under a 10 kHz one from 44.1 kHz,
// the rate of YouTube's songs, and 14 dB under one of 15 kHz. A sound at
// this rate already it leaves as it is.
const outputRate = 48000

// The filter's half-width in frames, and its window's shape, which put
// what it lets through of other frequencies 90 dB down. It passes all of a
// 44.1 kHz song below 20 kHz.
const (
	resampleHalf = 32
	resampleBeta = 9
)

// maxPhases bounds the filters kept: 11.025 kHz, the usual rate that takes
// the most of them, takes 640.
const maxPhases = 640

// A resampled is a stereo decoder at outputRate of one at another rate, by
// a windowed sinc. Frame n is up/down of its source's frames in, so the
// position between two of them takes one of up values, each with a filter
// of its own.
type resampled struct {
	src      audio.Decoder
	up, down int64
	half     int64
	taps     []float32 // 2*half for each of up phases

	n    int64     // the frame it gives next
	buf  []float32 // the source's frames it holds
	base int64     // the source's frame buf starts at
	err  error     // what ended the source
}

// resample returns src at outputRate: src itself if it is already, or if
// its rate is so odd that the filters would take too much memory, which
// leaves it to package audio.
func resample(src audio.Decoder) audio.Decoder {
	rate := int64(src.SampleRate())
	if rate <= 0 || rate == outputRate || src.Channels() != 2 {
		return src
	}
	a, b := int64(outputRate), rate
	for b != 0 {
		a, b = b, a%b
	}
	r := &resampled{src: src, up: outputRate / a, down: rate / a}
	if r.up > maxPhases {
		return src
	}
	r.half, r.taps = filters(r.up, r.down)
	r.start(0)
	return r
}

// filterCache holds the filters by rate, as songs mostly share one.
var filterCache struct {
	mu   sync.Mutex
	taps map[[2]int64][]float32
}

// filters returns the filter of each phase of up/down, and its half-width.
func filters(up, down int64) (int64, []float32) {
	// Coming down, the filter cuts at half the new rate, and is as much
	// longer as that is lower.
	cut := min(1, float64(up)/float64(down))
	half := int64(math.Ceil(resampleHalf / cut))
	filterCache.mu.Lock()
	defer filterCache.mu.Unlock()
	key := [2]int64{up, down}
	if taps, ok := filterCache.taps[key]; ok {
		return half, taps
	}
	taps := make([]float32, up*2*half)
	row := make([]float64, 2*half)
	for p := range up {
		var sum float64
		for i := range row {
			// How far tap i is from the position, in the source's frames.
			x := float64(int64(i)-half+1) - float64(p)/float64(up)
			row[i] = sinc(x*cut) * kaiser(x/float64(half))
			sum += row[i]
		}
		// Each phase as loud as the next, or they would modulate the song.
		for i, v := range row {
			taps[p*2*half+int64(i)] = float32(v / sum)
		}
	}
	if filterCache.taps == nil {
		filterCache.taps = map[[2]int64][]float32{}
	}
	filterCache.taps[key] = taps
	return half, taps
}

func sinc(x float64) float64 {
	if x == 0 {
		return 1
	}
	return math.Sin(math.Pi*x) / (math.Pi * x)
}

// kaiser is Kaiser's window at x, from -1 to 1.
func kaiser(x float64) float64 {
	if x <= -1 || x >= 1 {
		return 0
	}
	return bessel(resampleBeta*math.Sqrt(1-x*x)) / bessel(resampleBeta)
}

// bessel is the modified Bessel function of the first kind, of order 0.
func bessel(x float64) float64 {
	sum, term := 1.0, 1.0
	for k := 1.0; term > sum*1e-12; k++ {
		term *= (x / (2 * k)) * (x / (2 * k))
		sum += term
	}
	return sum
}

func (r *resampled) SampleRate() int { return outputRate }
func (r *resampled) Channels() int   { return 2 }

func (r *resampled) Len() int64 {
	n := r.src.Len()
	if n < 0 {
		return -1
	}
	return r.frames(n)
}

// frames returns how many frames n of the source's make: those that fall
// before its end.
func (r *resampled) frames(n int64) int64 { return (n*r.up + r.down - 1) / r.down }

// start has it give frame n next, and returns the source's frame to read
// from for that: the first its filter reaches. Before the song is silence.
func (r *resampled) start(n int64) int64 {
	r.n, r.err = n, nil
	r.base = n*r.down/r.up - r.half + 1
	r.buf = r.buf[:0]
	from := max(r.base, 0)
	for range from - r.base {
		r.buf = append(r.buf, 0, 0)
	}
	return from
}

func (r *resampled) SetPosition(frame int64) error {
	frame = max(frame, 0)
	if n := r.Len(); n >= 0 {
		frame = min(frame, n)
	}
	return r.src.SetPosition(r.start(frame))
}

// fill reads more of the source, or, once it ended, adds the silence after
// it that the filter reaches.
func (r *resampled) fill() {
	// Let go of what no frame to come reaches.
	if drop := r.n*r.down/r.up - r.half + 1 - r.base; drop > 0 {
		drop = min(drop, int64(len(r.buf)/2))
		r.buf = r.buf[:copy(r.buf, r.buf[drop*2:])]
		r.base += drop
	}
	const chunk = 2048
	at := len(r.buf)
	r.buf = append(r.buf, make([]float32, chunk)...)
	n, err := r.src.Read(r.buf[at:])
	r.buf = r.buf[:at+n/2*2]
	if n == 0 && err == nil {
		err = io.ErrNoProgress
	}
	r.err = err
}

func (r *resampled) Read(dst []float32) (int, error) {
	n := 0
	for n+1 < len(dst) {
		center, phase := r.n*r.down/r.up, r.n*r.down%r.up
		from := center - r.half + 1 - r.base
		have := int64(len(r.buf) / 2)
		if from+2*r.half > have {
			if r.err == nil {
				if n > 0 {
					// What there is now: the source may wait for more to
					// come in.
					return n, nil
				}
				r.fill()
				continue
			}
			if center-r.base >= have {
				return n, r.err
			}
		}
		taps := r.taps[phase*2*r.half:][:2*r.half]
		var left, right float32
		in := r.buf[from*2 : min(from+2*r.half, have)*2]
		for i := 0; i+1 < len(in); i += 2 {
			w := taps[i/2]
			left += in[i] * w
			right += in[i+1] * w
		}
		dst[n], dst[n+1] = left, right
		n += 2
		r.n++
	}
	return n, nil
}
