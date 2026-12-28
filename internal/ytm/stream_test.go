package ytm

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Only a song YouTube says does not play is unavailable, which the player
// skips. One it did not answer for, or answered by asking whether the
// listener is a bot, was skipped as well.
func TestWhyASongDoesNotPlay(t *testing.T) {
	was := httpClient.Transport
	defer func() { httpClient.Transport = was }()
	for _, tt := range []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{"bot", 200, `{"playabilityStatus":{"status":"LOGIN_REQUIRED","reason":"Sign in to confirm you’re not a bot"}}`, ErrTryAgain},
		{"failing", 503, ``, ErrTryAgain},
		{"private", 200, `{"playabilityStatus":{"status":"LOGIN_REQUIRED","reason":"This video is private"}}`, ErrUnavailable},
		{"gone", 200, `{"playabilityStatus":{"status":"ERROR","reason":"This video is unavailable"}}`, ErrUnavailable},
	} {
		httpClient.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: tt.status, Status: http.StatusText(tt.status), Header: http.Header{}, Body: io.NopCloser(strings.NewReader(tt.body)), Request: r}, nil
		})
		if _, err := standardStream("test-" + tt.name); !errors.Is(err, tt.want) {
			t.Errorf("%s: %v, want %v", tt.name, err, tt.want)
		}
	}
}

// A song's stream is remembered, until it is forgotten.
func TestForgetStream(t *testing.T) {
	was := httpClient.Transport
	defer func() { httpClient.Transport = was }()
	defer ForgetStream("test-forget")
	asked := 0
	httpClient.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		if strings.Contains(r.URL.Path, "/player") {
			asked++
		}
		body := `{"playabilityStatus":{"status":"OK"},"streamingData":{"adaptiveFormats":[{"itag":140,"url":"https://example.com/a","contentLength":"9"}]}}`
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})
	for i, want := range []int{1, 1, 2} {
		if i == 2 {
			ForgetStream("test-forget")
		}
		if _, err := standardStream("test-forget"); err != nil || asked != want {
			t.Fatalf("time %d: asked %d times, %v", i+1, asked, err)
		}
	}
}
