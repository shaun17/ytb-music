package app

import (
	"os"
	"slices"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"

	"ytb-music/internal/ytm"
	"ytb-music/locales"
)

// The app shows the listener's first language, or English if it isn't
// written in it, though a language further down their list may be: MyGo
// would go on down the list, so it is offered only what the first matches.
// It says when the language changes.

// languagesFor are the languages, of those the app ships, to choose from
// for a listener whose first is first: English, and the one it matches.
func languagesFor(first string, shipped []string) []string {
	if m := i18n.Match([]string{first}, shipped); m != "" && m != "en" {
		return []string{"en", m}
	}
	return []string{"en"}
}

// chooseLanguage has MyGo show the listener's first language or English.
// MYGO_LOCALE comes before the language macOS has for this app alone, and
// that before the system's.
func chooseLanguage() {
	first := os.Getenv("MYGO_LOCALE")
	if first == "" {
		first = ownLanguage()
	}
	if preferred := mygo.App.PreferredLanguages(); first == "" && len(preferred) > 0 {
		first = preferred[0]
	}
	if langs := languagesFor(first, i18n.Languages()); !slices.Equal(langs, mygo.App.Languages()) {
		mygo.App.SetLanguages(langs...)
	}
}

// titleLanguages are what YouTube calls the languages of the app.
var titleLanguages = map[string]string{"en": "en", "zh-Hans": "zh-CN", "zh-Hant": "zh-TW", "ja": "ja"}

// askInLanguage has YouTube title charts and editorial playlists in the
// app's language.
func askInLanguage() {
	if l, ok := titleLanguages[i18n.Locale()]; ok {
		ytm.SetDiscoveryLanguage(l)
	}
}

// languageChanged follows the system to another language as the app runs.
// The views read their texts each frame; what was set once is set again,
// and what YouTube titled in the last language is asked for anew.
func (a *app) languageChanged() {
	askInLanguage()
	a.setMenu()
	if a.tray != nil {
		a.tray.SetMenu(a.trayMenu())
	}
	if a.settingsWin != nil {
		a.settingsWin.SetTitle(locales.Settings())
	}
	if a.notch != nil && a.notch.win != nil {
		a.notch.win.SetTitle(locales.NotchTitle(mygo.App.Name()))
	}
	a.regions = nil
	if a.route.page == pageCharts {
		a.loadRegion(regions[a.selectedRegion()].code)
	}
	a.loadHome()
	if a.profile != nil {
		a.loadMine(a.profile.UserID)
	}
	a.redraw()
}
