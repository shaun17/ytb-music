package player

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"time"

	"ytb-music/internal/ytm"
)

// How the network's trouble is waited out: a song that stops coming in is
// asked for again after retryWait, then after twice as long each time, up
// to 16 times as long, until patience runs out. Tests hurry them.
var (
	retryWait  = 500 * time.Millisecond
	patience   = 30 * time.Second
	stallAfter = 15 * time.Second
)

// errStalled is a server that stopped sending, though its connection stays
// open, as one does once the Wi-Fi it went over is gone.
var errStalled = fmt.Errorf("the server stopped sending: %w", os.ErrDeadlineExceeded)

// A statusError is an answer of a server other than the song.
type statusError int

func (e statusError) Error() string {
	return fmt.Sprintf("%d %s", int(e), http.StatusText(int(e)))
}

// refused reports whether err is a server's refusal, which asking again for
// the same does not change, as of a URL that expired.
func refused(err error) bool {
	var status statusError
	return errors.As(err, &status) && status < 500 &&
		status != http.StatusTooManyRequests && status != http.StatusRequestTimeout
}

// passing reports whether err is trouble with the network or the server,
// which passes, rather than with the song: a server's refusal too, which
// is of the URL it was asked for.
func passing(err error) bool {
	var status statusError
	return errors.As(err, &status) || ytm.Passing(err)
}

// pause waits before the try after try, counted from 0, and reports false
// if ctx ended meanwhile.
func pause(ctx context.Context, try int) bool {
	timer := time.NewTimer(retryWait << min(try, 4))
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// reason is err for the log, without the URL asked for: a stream's carries
// the listener's address.
func reason(err error) string {
	var u *url.Error
	if errors.As(err, &u) {
		return u.Err.Error()
	}
	return err.Error()
}
