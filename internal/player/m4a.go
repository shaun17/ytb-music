package player

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/aac" // AAC in MP4: YouTube's itag 140
	"github.com/egoist/mygo/audio/mp4"

	"ytb-music/internal/ytm"
)

// m4aStream decodes a song of AAC in MP4, as YouTube serves it, from a
// download as it comes in, at the rate package audio mixes at, and
// measures the spectrum of what it decodes, for the visualizers.
type m4aStream struct {
	dl      *download
	file    *downloadFile
	dec     audio.Decoder
	pos     int64 // the frame decoded next
	spec    *spectrum
	drop    func() // lets the download go, as the stream closes
	closeMu sync.Once
}

func openM4AStream(dl *download) (*m4aStream, error) {
	file := &downloadFile{d: dl}
	dec, err := mp4.NewDecoder(file)
	if err != nil {
		return nil, err
	}
	dec = resample(dec)
	s := &m4aStream{dl: dl, file: file, dec: dec, drop: dl.Close}
	s.spec = newSpectrum(dec.SampleRate(), max(dec.Len(), 0))
	return s, nil
}

func (s *m4aStream) SampleRate() int { return s.dec.SampleRate() }
func (s *m4aStream) Channels() int   { return 2 }
func (s *m4aStream) Len() int64      { return s.dec.Len() }

func (s *m4aStream) Read(dst []float32) (int, error) {
	n, err := s.dec.Read(dst)
	if n > 0 {
		s.spec.feed(s.pos, dst[:n])
		s.pos += int64(n / 2)
	}
	return n, err
}

func (s *m4aStream) SetPosition(frame int64) error {
	if err := s.dec.SetPosition(frame); err != nil {
		return err
	}
	s.pos = frame
	return nil
}

func (s *m4aStream) source() (*download, *spectrum) { return s.dl, s.spec }
func (s *m4aStream) starved() bool                  { return s.file.starved() }

func (s *m4aStream) Close() error {
	s.closeMu.Do(s.drop)
	return nil
}

// A downloadFile reads a download as a file, at any offset, waiting for
// the bytes asked of it: the MP4 decoder reads the header, then each
// fragment as it plays.
type downloadFile struct {
	d     *download
	pos   int64
	since time.Time // when it began to wait for bytes, or zero; d.mu guards it
}

// starvedAfter is how long the decoder waits for bytes before what plays
// runs out of the second or so decoded ahead.
const starvedAfter = 1300 * time.Millisecond

// starved reports whether what plays has run out, waiting for the song to
// come in.
func (f *downloadFile) starved() bool {
	f.d.mu.Lock()
	defer f.d.mu.Unlock()
	return !f.since.IsZero() && time.Since(f.since) > starvedAfter
}

func (f *downloadFile) size() (int64, error) {
	if f.d.size > 0 {
		return f.d.size, nil
	}
	n := f.d.waitFor(1 << 62)
	f.d.mu.Lock()
	err := f.d.err
	f.d.mu.Unlock()
	return n, err
}

func (f *downloadFile) ReadAt(b []byte, off int64) (int, error) {
	if off < 0 {
		return 0, errors.New("player: negative offset")
	}
	d := f.d
	want := off + int64(len(b))
	if d.size > 0 {
		want = min(want, d.size)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for d.n < want && !d.done {
		if f.since.IsZero() {
			f.since = time.Now()
		}
		d.cond.Wait()
	}
	f.since = time.Time{}
	n, err := d.readAt(b, off)
	if n < len(b) {
		if err == nil {
			err = d.err
		}
		if err == nil {
			err = io.EOF
		}
	}
	return n, err
}

func (f *downloadFile) Read(b []byte) (int, error) {
	n, err := f.ReadAt(b, f.pos)
	f.pos += int64(n)
	if n > 0 && err == io.EOF {
		err = nil
	}
	return n, err
}

func (f *downloadFile) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		offset += f.pos
	case io.SeekEnd:
		size, err := f.size()
		if err != nil {
			return 0, err
		}
		offset += size
	}
	if offset < 0 {
		return 0, errors.New("player: negative position")
	}
	f.pos = offset
	return offset, nil
}

// YouTube's servers send a song a range at a time: asked for all of it at
// once, they send it slowly, or refuse. The first range is small, so that
// playback starts with it.
const (
	firstRange = 256 << 10
	rangeSize  = 2 << 20
)

// ranged reports whether url is YouTube's, which serves ranges.
func ranged(url string) bool { return strings.Contains(url, ".googlevideo.com/") }

// fetchRanges fetches the whole song, of d.size bytes, a range at a time,
// trying a range again from where it broke off, less and less often, until
// nothing has come in for as long as patience lasts.
func (d *download) fetchRanges(ctx context.Context, url string) error {
	end, try, last := int64(-1), 0, time.Now()
	for off := int64(0); off < d.size; {
		if off > end {
			size := int64(rangeSize)
			if off == 0 {
				size = firstRange
			}
			end = min(off+size, d.size) - 1
		}
		got, err := d.fetchRange(ctx, url, off, end)
		off += got
		if got > 0 {
			try, last = 0, time.Now()
		}
		if err == nil {
			continue
		}
		if refused(err) || time.Since(last) > patience || !pause(ctx, try) {
			return err
		}
		try++
	}
	return nil
}

// fetchRange fetches the bytes from to to of the song, and returns how many
// came. A server that sends nothing for stallAfter it gives up on.
func (d *download) fetchRange(ctx context.Context, url string, from, to int64) (n int64, err error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	stall := time.AfterFunc(stallAfter, func() { cancel(errStalled) })
	defer stall.Stop()
	defer func() {
		if err != nil && context.Cause(ctx) == errStalled {
			err = errStalled
		}
	}()
	req, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("%s&range=%d-%d", url, from, to), nil)
	if err != nil {
		return 0, err
	}
	start := time.Now()
	req.Header.Set("User-Agent", ytm.UserAgent)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusPartialContent {
		return 0, statusError(res.StatusCode)
	}
	var got int64
	want := to - from + 1
	buf := make([]byte, 64<<10)
	for got < want {
		n, err := res.Body.Read(buf[:min(int64(len(buf)), want-got)])
		if n > 0 {
			stall.Reset(stallAfter)
			d.write(buf[:n])
			got += int64(n)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return got, err
		}
	}
	if got < want {
		return got, io.ErrUnexpectedEOF
	}
	noteSpeed(got, time.Since(start))
	return got, nil
}

// speed is how fast songs came in lately, in bits a second, from ranges
// of them big enough to tell: what the network gives a stream from
// YouTube's servers, the wait for each range counted, as a video's
// segments wait too.
var speed struct {
	mu  sync.Mutex
	bps float64
}

// speedRange is the least of a range that tells the speed: smaller ones
// are mostly the wait for them.
const speedRange = 512 << 10

// noteSpeed takes a range of n bytes that came in d.
func noteSpeed(n int64, d time.Duration) {
	if n < speedRange || d <= 0 {
		return
	}
	v := float64(n) * 8 / d.Seconds()
	speed.mu.Lock()
	defer speed.mu.Unlock()
	if speed.bps == 0 {
		speed.bps = v
	} else {
		speed.bps = (speed.bps + v) / 2 // the latest weighs as much as all before
	}
}

// Throughput returns how fast songs came in lately, in bits a second, or 0
// before any came in.
func Throughput() float64 {
	speed.mu.Lock()
	defer speed.mu.Unlock()
	return speed.bps
}
