package app

import (
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"

	"ytb-music/locales"
)

// setMenu gives the app its menu bar, in the app's language, with the
// settings in the app menu and the player's controls in a menu of their
// own. MyGo labels the items with a role, but not the menus' titles.
func (a *app) setMenu() {
	run := func(fn func()) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) {
			fn()
			a.redraw()
		}
	}
	name := mygo.App.Name()
	appMenu := []*mygo.MenuItem{
		{Role: mygo.RoleAbout},
	}
	if a.updates {
		appMenu = append(appMenu, updater.MenuItem())
	}
	appMenu = append(appMenu,
		mygo.Separator(),
		&mygo.MenuItem{Label: locales.SettingsMenu(), Accelerator: "CmdOrCtrl+,", Click: run(a.openSettings)},
		mygo.Separator(),
	)
	// Services and hiding are macOS's alone. Elsewhere MyGo leaves their
	// items out but keeps the separators around them, which then stack.
	if runtime.GOOS == "darwin" {
		appMenu = append(appMenu,
			&mygo.MenuItem{Role: mygo.RoleServices},
			mygo.Separator(),
			&mygo.MenuItem{Role: mygo.RoleHide},
			&mygo.MenuItem{Role: mygo.RoleHideOthers},
			&mygo.MenuItem{Role: mygo.RoleUnhide},
			mygo.Separator(),
		)
	}
	appMenu = append(appMenu, &mygo.MenuItem{Role: mygo.RoleQuit})
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{Label: name, Submenu: appMenu},
		{Label: locales.MenuFile(), Submenu: []*mygo.MenuItem{
			{Label: locales.PlaylistNewMenu(), Accelerator: "CmdOrCtrl+N", Click: run(func() {
				a.showMain()
				a.nowPlaying = false
				a.newPlaylist(nil)
			})},
		}},
		{Label: locales.MenuEdit(), Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleUndo},
			{Role: mygo.RoleRedo},
			mygo.Separator(),
			{Role: mygo.RoleCut},
			{Role: mygo.RoleCopy},
			{Role: mygo.RolePaste},
			{Role: mygo.RoleSelectAll},
		}},
		{Label: locales.MenuControls(), Submenu: []*mygo.MenuItem{
			// Space and ⌘← ⌘→ are the window's (shortcuts), not these
			// items': a menu's keys come before the text field that has the
			// focus, which moves its caret with them.
			{Label: locales.PlayPause(), Click: run(func() { a.pl.TogglePlay() })},
			{Label: locales.Next(), Click: run(func() { a.pl.Next() })},
			{Label: locales.Previous(), Click: run(func() { a.pl.Prev() })},
			mygo.Separator(),
			{Label: locales.LikeToggle(), Accelerator: "CmdOrCtrl+D", Click: run(a.likeCurrent)},
			mygo.Separator(),
			{Label: locales.Shuffle(), Click: run(func() { a.pl.ToggleShuffle() })},
			{Label: locales.MenuRepeatMode(), Click: run(func() { a.pl.CycleRepeat() })},
			mygo.Separator(),
			{Label: locales.NowPlaying(), Accelerator: "CmdOrCtrl+L", Click: run(func() {
				a.showMain()
				a.nowPlaying = !a.nowPlaying && a.pl.Current() != nil
			})},
		}},
		{Label: locales.MenuWindow(), Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleMinimize},
			{Role: mygo.RoleZoom},
			{Role: mygo.RoleClose},
			mygo.Separator(),
			{Label: name, Accelerator: "CmdOrCtrl+0", Click: run(a.showMain)},
			{Role: mygo.RoleFront},
		}},
	}))
}
