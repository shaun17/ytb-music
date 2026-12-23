package app

import (
	"slices"
	"time"

	"ytb-music/internal/player"
	"ytb-music/internal/ytm"
	"ytb-music/locales"
)

// Signed in, the listener finds what they played last, on their phone or
// wherever, waiting in the player: paused, with where they heard it under
// its title.

// recentPlays returns the listener's recent plays; tests replace it.
var recentPlays = ytm.RecentPlays

// pickedUp is the song a login picked up, while it waits to play.
type pickedUp struct {
	id    string
	heard string // where and when, as "12分钟前在手机上听过"
}

// pickUp queues the songs the listener played last, paused, if nothing is
// in the player.
func (a *app) pickUp(uid string) {
	go func() {
		plays, err := recentPlays(100)
		a.post(func() {
			if err != nil || a.profile == nil || a.profile.UserID != uid || a.pl.Current() != nil {
				return
			}
			songs, last, ok := lastStretch(plays, time.Now())
			if !ok {
				return
			}
			order := make([]int, len(songs))
			for i := range order {
				order[i] = i
			}
			a.pl.Restore(player.Session{Queue: songs, Order: order, At: len(songs) - 1})
			a.picked = pickedUp{id: last.Track.ID, heard: heardAt(last, time.Now())}
			a.toast = locales.PickedUp(deviceKind(last.Device), last.Track.Name)
		})
	}()
}

// lastStretch returns the songs of the listener's last stretch of
// listening, in the order they played, and the last play of them: on one
// device, each song within half an hour of the next, the last in the past
// week. Songs they may not play are left out, and songs played twice show
// where they played last.
func lastStretch(plays []ytm.Play, now time.Time) (songs []ytm.Track, last ytm.Play, ok bool) {
	if len(plays) == 0 || now.Sub(plays[0].At) > 7*24*time.Hour {
		return nil, ytm.Play{}, false
	}
	seen := map[string]bool{}
	for i, p := range plays {
		if i > 0 && (p.Device != plays[0].Device || plays[i-1].At.Sub(p.At) > 30*time.Minute) || len(songs) == 50 {
			break
		}
		if !p.Track.Playable() || seen[p.Track.ID] {
			continue
		}
		seen[p.Track.ID] = true
		if len(songs) == 0 {
			last = p
		}
		songs = append(songs, p.Track)
	}
	slices.Reverse(songs)
	return songs, last, len(songs) > 0
}

// heardAt says when and where a song was played.
func heardAt(p ytm.Play, now time.Time) string {
	d := now.Sub(p.At)
	var when string
	switch {
	case d < 2*time.Minute:
		when = locales.TimeJustNow()
	case d < time.Hour:
		when = locales.TimeMinutesAgo(int(d / time.Minute))
	case d < 24*time.Hour:
		when = locales.TimeHoursAgo(int(d / time.Hour))
	default:
		when = locales.TimeDaysAgo(int(d / (24 * time.Hour)))
	}
	return locales.Heard(when, deviceKind(p.Device))
}

// deviceKind is the kind of device NetEase calls os, as the messages that
// name it select it, or "".
func deviceKind(os string) string {
	switch os {
	case "iphone", "android", "ipad", "harmony":
		return "phone"
	case "osx", "pc", "mac", "windows", "linux":
		return "computer"
	case "web":
		return "web"
	}
	return ""
}
