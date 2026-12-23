package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"

	"ytb-music/internal/ytm"
)

// inLanguage has the app show the language tag until the test ends.
func inLanguage(t *testing.T, tag string) {
	was := i18n.Locale()
	i18n.SetLocaleFunc(func() string { return tag })
	t.Cleanup(func() { i18n.SetLocaleFunc(func() string { return was }) })
}

// Every language says every message, rather than fall back to English in
// the middle of a view.
func TestCatalogsComplete(t *testing.T) {
	read := func(path string) map[string]any {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(path, err)
		}
		return m
	}
	source := read("../../locales/en.json")
	paths, _ := filepath.Glob("../../locales/*.json")
	if len(paths) != len(titleLanguages) {
		t.Errorf("%d catalogs, but YouTube's names of %d languages", len(paths), len(titleLanguages))
	}
	for _, path := range paths {
		m := read(path)
		for key := range source {
			if _, ok := m[key]; !ok {
				t.Errorf("%s lacks %s", filepath.Base(path), key)
			}
		}
	}
}

// A first language the app isn't written in gives English, whichever others
// follow it in the listener's list: it went on to Chinese or Japanese.
func TestLanguagesFor(t *testing.T) {
	shipped := []string{"en", "ja", "zh-Hans", "zh-Hant"}
	for first, want := range map[string]string{
		"fr-FR": "en", "": "en", "en-GB": "en",
		"ja-JP": "ja", "zh-Hans-US": "zh-Hans", "zh-HK": "zh-Hant",
	} {
		langs := languagesFor(first, shipped)
		if got := langs[len(langs)-1]; langs[0] != "en" || got != want {
			t.Errorf("%q offers %v, want %s", first, langs, want)
		}
	}
}

// Counts group by ten thousands in Chinese and Japanese, and by thousands
// in English.
func TestCountsByLanguage(t *testing.T) {
	for _, c := range []struct{ tag, plays, count string }{
		{"en", "123M", "12K"},
		{"zh-Hans", "1.2亿", "1.2万"},
		{"zh-Hant", "1.2億", "1.2萬"},
		{"ja", "1.2億", "1.2万"},
	} {
		inLanguage(t, c.tag)
		if got := plays(123456789); got != c.plays {
			t.Errorf("%s: plays %q, want %q", c.tag, got, c.plays)
		}
		if got := count(12345); got != c.count {
			t.Errorf("%s: count %q, want %q", c.tag, got, c.count)
		}
	}
}

// Where a song was heard reads as a sentence in English, whose order is not
// Chinese's, with and without a device known.
func TestHeardInEnglish(t *testing.T) {
	inLanguage(t, "en")
	now := time.Now()
	p := ytm.Play{At: now.Add(-3 * time.Minute), Device: "iphone"}
	if got := heardAt(p, now); got != "Played 3 minutes ago on your phone" {
		t.Error(got)
	}
	p.Device = ""
	if got := heardAt(p, now); got != "Played 3 minutes ago" {
		t.Error(got)
	}
}

// What home showed last isn't shown again in another language: its charts
// and playlists are titled in the one it was kept in.
func TestHomeCacheLanguage(t *testing.T) {
	hc := homeCache{Version: homeVersion, Language: "zh-Hans", At: time.Now()}
	inLanguage(t, "zh-Hans")
	if !hc.fits(false) {
		t.Error("not shown in its own language")
	}
	inLanguage(t, "en")
	if hc.fits(false) {
		t.Error("shown in English, titled in Chinese")
	}
}
