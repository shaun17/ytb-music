package ytm

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// answers has every request answered by what of gives for its URL, a status
// and a body, until the test ends.
func answers(t *testing.T, of func(url string) (int, string)) {
	was, waits := httpClient.Transport, RetryWaits
	RetryWaits = []time.Duration{time.Millisecond, time.Millisecond}
	t.Cleanup(func() { httpClient.Transport, RetryWaits = was, waits })
	httpClient.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		status, body := of(r.URL.String())
		if status == 0 {
			return nil, errors.New("connection reset")
		}
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})
}

// What the network or a busy server fails is asked for again, and what is
// not there is not.
func TestPatiently(t *testing.T) {
	for _, tt := range []struct{ status, asked int }{{0, 3}, {503, 3}, {429, 3}, {404, 1}, {200, 1}} {
		asked := 0
		answers(t, func(string) (int, string) { asked++; return tt.status, "" })
		_, err := Patiently(t.Context(), func() ([]byte, error) { return Fetch("https://example.com/cover") })
		if asked != tt.asked || (err == nil) != (tt.status == 200) {
			t.Errorf("status %d: asked %d times, want %d, %v", tt.status, asked, tt.asked, err)
		}
	}
}

// A song has no lyrics only when both sources say so. With one of them out
// of reach and nothing from the other, it said there were none.
func TestLyricsOutOfReach(t *testing.T) {
	song := &Track{ID: "lyrics", Name: "晚风", Artists: []Artist{{Name: "歌手"}}}
	lrclibUp := false
	answers(t, func(url string) (int, string) {
		if !strings.HasPrefix(url, lrclibAPI) {
			return 200, `{}`
		}
		if !lrclibUp {
			return 503, ""
		}
		return 200, `[]`
	})
	if _, _, _, err := Lyrics(song); !Passing(err) {
		t.Errorf("with LRCLib out of reach: %v", err)
	}
	lrclibUp = true
	if lrc, _, _, err := Lyrics(song); lrc != "" || err != nil {
		t.Errorf("with none anywhere: %q, %v", lrc, err)
	}
}
