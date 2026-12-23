package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/plugins/updater/native"
)

// The update plugin's check and preferences, which tests swap: they don't
// use the plugin, whose functions panic without it.
var (
	checkForUpdates    = updater.CheckForUpdates
	updateChecks       = updater.AutomaticChecks
	setUpdateChecks    = updater.SetAutomaticChecks
	updateDownloads    = updater.AutomaticDownloads
	setUpdateDownloads = updater.SetAutomaticDownloads
	lastUpdateCheck    = updater.LastCheck
)

// useUpdater checks GitHub's releases for a new version soon after launch
// and then once a day, and offers it in an update window of native UI, in
// Chinese. It must run before App.Run.
func (a *app) useUpdater() {
	mygo.Use(native.New(updater.Options{Language: "zh-Hans"}))
	a.updates = true
	// A check or an answer in the update window changes what the settings
	// show.
	updater.OnChange(func() {
		if a.settingsWin != nil {
			a.settingsWin.Invalidate()
		}
	})
}

// silenceUpdates has updates install without asking, by default: they
// download in the background and run the next time the app starts. The
// plugin has it off, and keeps no difference between off and never chosen,
// so it is turned on once and the listener's choice stands from then on.
// When the settings can't say it was, it stays as it is, or it would be
// turned on again at every launch.
func (a *app) silenceUpdates() {
	if a.settings.SilentUpdates {
		return
	}
	a.settings.SilentUpdates = true
	if a.settings.save() == nil {
		setUpdateDownloads(true)
	}
}
