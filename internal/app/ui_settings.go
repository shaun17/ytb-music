package app

import (
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"ytb-music/locales"
)

// openSettings shows the settings window, opening it the first time.
func (a *app) openSettings() {
	if a.settingsWin != nil {
		a.settingsWin.Show()
		a.settingsWin.Focus()
		a.measureCache()
		return
	}
	a.measureCache()
	a.settingsWin = mygo.NewWindow(mygo.WindowOptions{
		Title:           locales.Settings(),
		Width:           560,
		Height:          720,
		MinWidth:        480,
		MinHeight:       420,
		StateKey:        "settings",
		DisableMaximize: true,
		DisableMinimize: true,
		// The app's menu has nothing for this window: on Linux and
		// Windows it stays out of sight until Alt shows it.
		AutoHideMenuBar: true,
		BackgroundColor: "light-dark(#f4f4f6, #1c1c1f)",
		Content:         ui.View(a.settingsView),
	})
	a.settingsWin.OnClosed(func() {
		a.settingsWin = nil
		a.syncDock()
	})
	a.syncDock()
}

// changed applies the settings everywhere and keeps them.
func (a *app) changed() {
	a.settings.save()
	a.settings.applyAppearance()
	if a.notch != nil {
		a.notch.setEnabled(a.settings.Notch)
	}
	a.redraw()
}

func (a *app) settingsView(c *ui.Context) {
	t := *c.Theme()
	p := paletteFor(&t)
	t.Accent, t.AccentText = p.accent, p.onAccent
	c.SetTheme(&t)
	c.Root().Background(p.sidebar)
	c.OnShortcut(ui.Cmd, ui.KeyW, func() { a.settingsWin.Close() })
	s := &a.settings

	ui.Scroll(c).Fill().Padding(24, 28, 32, 28).Gap(8).Children(func() {
		group := func(title string, rows func()) {
			ui.Text(c, title).FontSize(12).FontWeight(600).TextColor(p.muted).Margin(14, 4, 4, 4)
			ui.Column(c).Radius(12).Background(p.bg).Border(1, p.hairline).Dividers(1, p.hairline).Children(rows)
		}
		row := func(label, desc string, control func()) {
			ui.Row(c).Padding(12, 16).Gap(16).AlignItems(ui.Center).MinHeight(48).Children(func() {
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, label).FontSize(13.5).FontWeight(500)
					if desc != "" {
						ui.Text(c, desc).FontSize(12).TextColor(p.muted).LineHeight(1.4)
					}
				})
				control()
			})
		}

		// Only on macOS: elsewhere the icon is always in the notification
		// area.
		if runtime.GOOS == "darwin" {
			group(locales.SetGeneral(), func() {
				row(locales.SetAppIcon(), locales.SetAppIconHint(), func() {
					labels := make([]string, len(appIcons))
					chosen := appIcons[0].label()
					for i, ic := range appIcons {
						labels[i] = ic.label()
						if ic.id == s.AppIcon {
							chosen = ic.label()
						}
					}
					if ui.Select(c.Key("app-icon"), &chosen, labels).Label(locales.SetAppIcon()).Width(176).Changed() {
						for _, ic := range appIcons {
							if ic.label() == chosen {
								s.AppIcon = ic.id
							}
						}
						a.changed()
						a.changeAppIcon()
					}
				})
			})
		}

		// Only on macOS, the one with a notch player.
		if a.notch != nil {
			group(locales.SetNotch(), func() {
				row(locales.SetNotchShow(), locales.SetNotchShowHint(), func() {
					if ui.Switch(c.Key("notch"), &s.Notch).Label(locales.SetNotchShow()).Changed() {
						a.changed()
					}
				})
				row(locales.SetNotchActivity(), locales.SetNotchActivityHint(), func() {
					if ui.Switch(c.Key("activity"), &s.NotchActivity).Label(locales.SetNotchActivity()).Disabled(!s.Notch).Changed() {
						a.changed()
					}
				})
				row(locales.SetNotchAlways(), locales.SetNotchAlwaysHint(), func() {
					if ui.Switch(c.Key("virtual"), &s.NotchVirtual).Label(locales.SetNotchAlways()).Disabled(!s.Notch).Changed() {
						a.changed()
					}
				})
			})
		}

		group(locales.SetPlayback(), func() {
			row(locales.SetQuality(), locales.SetQualityHint(), func() {
				labels := make([]string, len(qualityLevels))
				chosen := qualityLevels[0].label()
				for i, q := range qualityLevels {
					labels[i] = q.label()
					if q.level == s.Quality {
						chosen = q.label()
					}
				}
				if ui.Select(c.Key("quality"), &chosen, labels).Label(locales.SetQuality()).Width(176).Changed() {
					for _, q := range qualityLevels {
						if q.label() == chosen {
							s.Quality = q.level
						}
					}
					a.changed()
					a.preparePremium()
				}
			})
			row(locales.SetVideoQuality(), locales.SetVideoQualityHint(), func() {
				labels := make([]string, len(videoHeights))
				chosen := videoHeights[0].label()
				for i, h := range videoHeights {
					labels[i] = h.label()
					if h.height == s.VideoHeight {
						chosen = h.label()
					}
				}
				if ui.Select(c.Key("video-height"), &chosen, labels).Label(locales.SetVideoQuality()).Width(176).Changed() {
					for _, h := range videoHeights {
						if h.label() == chosen {
							s.VideoHeight = h.height
						}
					}
					a.changed()
					a.changeVideoHeight()
				}
			})
			row(locales.SetNormalize(), locales.SetNormalizeHint(), func() {
				if ui.Switch(c.Key("normalize"), &s.Normalize).Label(locales.SetNormalize()).Changed() {
					a.pl.SetVolume(a.volume)
					a.changed()
				}
			})
		})

		if a.captionsShown() {
			group(locales.Podcasts(), func() { a.captionSettings(row, c) })
		}

		group(locales.SetCache(), func() {
			row(locales.SetSongCache(), locales.SetSongCacheHint(a.cacheUsage()), func() {
				labels := make([]string, len(cacheLimits))
				chosen := cacheLimits[2].label()
				for i, l := range cacheLimits {
					labels[i] = l.label()
					if l.mb == s.CacheMB {
						chosen = l.label()
					}
				}
				if ui.Select(c.Key("cache"), &chosen, labels).Label(locales.SetSongCache()).Width(176).Changed() {
					for _, l := range cacheLimits {
						if l.label() == chosen {
							s.CacheMB = l.mb
						}
					}
					a.changed()
					a.applyCacheLimit()
				}
			})
			row(locales.SetCacheClear(), locales.SetCacheClearHint(), func() {
				if ui.Button(c.Key("clear-cache"), locales.SetCacheClearButton()).Disabled(a.cacheUsed <= 0).Clicked() {
					a.clearCache()
				}
			})
		})

		group(locales.SetAppearance(), func() {
			row(locales.SetAppearance(), "", func() {
				modes := []string{"system", "light", "dark"}
				i := 0
				for k, m := range modes {
					if m == s.Appearance {
						i = k
					}
				}
				if segmented(c.Key("appearance"), &i, locales.SetAppearanceSystem(), locales.SetAppearanceLight(), locales.SetAppearanceDark()) {
					s.Appearance = modes[i]
					a.changed()
				}
			})
		})

		group(locales.SetHome(), func() {
			row(locales.SetHomeHidden(), locales.SetHomeHiddenHint(), func() {
				in := ui.TextInput(c.Key("home-hidden"), &s.HomeHidden).Placeholder(locales.SetHomeHiddenExample()).Label(locales.SetHomeHidden()).FontSize(13).Width(180)
				if in.Changed() {
					a.changed()
				}
			})
		})

		group(locales.SetExperiments(), func() {
			row(locales.SetSmoke(), locales.SetSmokeHint(), func() {
				if ui.Switch(c.Key("smoke"), &s.Smoke).Label(locales.SetSmoke()).Changed() {
					a.changed()
				}
			})
			row(locales.SetFog(), locales.SetFogHint(), func() {
				if ui.Switch(c.Key("fog"), &s.Fog).Label(locales.SetFog()).Changed() {
					a.changed()
				}
			})
		})

		if a.profile == nil {
			group(locales.SetAccount(), func() {
				row(locales.SetSignedOut(), locales.SetSignedOutHint(), func() {
					if ui.PrimaryButton(c.Key("login"), locales.SignInYouTube()).Clicked() {
						a.showMain()
						a.openLogin()
					}
				})
			})
		} else {
			group(locales.SetAccount(), func() {
				prof := a.profile
				ui.Row(c).Padding(12, 16).Gap(12).AlignItems(ui.Center).Children(func() {
					a.avatar(c, prof.AvatarURL, 36, p.press)
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, prof.Nickname).FontSize(13.5).FontWeight(600)
						ui.Text(c, locales.SignedInYouTube()).FontSize(12).TextColor(p.muted)
					})
					if ui.Button(c.Key("logout"), locales.SignOut()).Clicked() {
						a.signOut()
					}
				})
			})
		}

		if a.updates {
			group(locales.SetUpdates(), func() {
				desc := locales.SetUpdateChecksHint()
				if t := lastUpdateCheck(); !t.IsZero() {
					desc = locales.SetUpdateChecksLast(commentTime(t, time.Now()))
				}
				row(locales.SetUpdateChecks(), desc, func() {
					on := updateChecks()
					if ui.Switch(c.Key("update-checks"), &on).Label(locales.SetUpdateChecks()).Changed() {
						setUpdateChecks(on)
					}
				})
				row(locales.SetUpdateInstall(), locales.SetUpdateInstallHint(), func() {
					on := updateDownloads()
					if ui.Switch(c.Key("update-downloads"), &on).Label(locales.SetUpdateInstall()).Disabled(!updateChecks()).Changed() {
						setUpdateDownloads(on)
					}
				})
				row(locales.SetVersion(mygo.App.Version()), "", func() {
					if ui.Button(c.Key("check-updates"), locales.SetCheckNow()).Clicked() {
						checkForUpdates()
					}
				})
			})
		}
	})
}
