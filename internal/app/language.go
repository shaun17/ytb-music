package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"

	"ytb-music/internal/ytm"
	"ytb-music/locales"
)

// The app shows the first of the system's languages it is written in, and
// English for the others: MyGo chooses it among the catalogs of package
// locales, and says when it changes.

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
