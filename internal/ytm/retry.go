package ytm

import (
	"context"
	"errors"
	"io"
	"net"
	"time"
)

// An httpError is an answer other than the one asked for.
type httpError struct {
	status int
	msg    string
}

func (e *httpError) Error() string { return "ytm: " + e.msg }

// Passing reports whether err is trouble with the network or the server,
// which trying again may get past.
func Passing(err error) bool {
	if errors.Is(err, ErrTryAgain) {
		return true
	}
	var answer *httpError
	if errors.As(err, &answer) {
		return answer.status == 408 || answer.status == 429 || answer.status >= 500
	}
	var network net.Error
	return errors.As(err, &network) || errors.Is(err, io.ErrUnexpectedEOF)
}

// RetryWaits are the waits between the tries of Patiently: half a minute in
// all. Tests hurry them.
var RetryWaits = []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 15 * time.Second}

// Patiently fetches, trying again while the network or the server fails it,
// until RetryWaits run out or ctx ends.
func Patiently[T any](ctx context.Context, fetch func() (T, error)) (T, error) {
	for _, wait := range RetryWaits {
		v, err := fetch()
		if err == nil || !Passing(err) {
			return v, err
		}
		timer := time.NewTimer(wait)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return v, err
		}
	}
	return fetch()
}
