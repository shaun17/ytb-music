package player

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"

	"ytb-music/internal/lyrics"
	"ytb-music/internal/ytm"
	"ytb-music/locales"
)

type RepeatMode int

const (
	RepeatOff RepeatMode = iota
	RepeatAll
	RepeatOne
)

// Player plays a queue of tracks. Its methods run on the main thread;
// loading happens on goroutines, whose results post brings back there.
type Player struct {
	post func(func())
	// Quality returns the stream level to load, as the settings say.
	Quality func() string
	// Normalize reports whether to even out the loudness of tracks, as
	// the settings say.
	Normalize func() bool
	// Cache keeps the songs played, if set.
	Cache *Cache
	// Changed, if set, hears that what plays, where it is or whether it
	// plays changed.
	Changed func()
	// Log, if set, is told of songs that broke off or did not load, and
	// why, from any goroutine.
	Log func(format string, args ...any)
	// Skipped, if set, is told of a track passed over, as it cannot play.
	Skipped func(t ytm.Track)

	playlistID string
	selection  uint64
	queue      []ytm.Track
	order      []int // the queue's indices in play order: shuffled or not
	at         int   // where in order the current track is, -1 for none
	shuffle    bool
	repeat     RepeatMode
	volume     float64

	// A radio goes on with the tracks its feed gives, as the queue nears
	// its end, for as long as nothing else is played.
	radio    string
	feed     func(got func([]ytm.Track, error))
	radioGen int  // counts radios, to drop what an old one gives
	feeding  bool // the feed is asked
	awaiting bool // at the queue's end, for what the feed gives
	// feedFailed says the radio stopped at its queue's end as its feed
	// could not be reached: playing asks it again.
	feedFailed bool

	track   *ytm.Track
	out     *audio.Player
	stream  stream
	info    *ytm.Stream // what the current track streams
	fade    fader
	gain    float64 // the current track's normalizing gain
	loading bool
	playing bool // what the listener wants: false while paused
	err     string
	// cancel ends the load of the sound of the current track, or tells it
	// that it is stale.
	cancel context.CancelFunc
	// Where the track's sound last broke off, and how many times it has
	// about there.
	brokeAt time.Duration
	breaks  int

	lyrics       []lyrics.Line
	plainLyrics  []string // lyrics without times, when no timed ones are found
	lyricsLoaded bool
	lyricsFailed bool
	// onTrack ends, by leave, once another track loads: what loads beside
	// the sound, as the lyrics, is for this one.
	onTrack context.Context
	leave   context.CancelFunc

	// pending holds a seek asked for while the track loads.
	pending time.Duration
	// A seek playing fades out, then lands, then fades in: meanwhile the
	// position is where it goes.
	seeking bool
	seekTo  time.Duration
	seekGen int
}

func New(post func(func())) *Player {
	p := &Player{post: post, at: -1, volume: 0.8, gain: 1}
	// Music, mixed far enough ahead to play on while macOS keeps the app
	// waiting, as it does while its appearance changes.
	audio.SetLatency(audio.LatencyPlayback)
	// The media keys, and the controls of Control Center.
	mygo.NowPlaying.OnCommand(func(cmd mygo.MediaCommand, pos time.Duration) {
		switch cmd {
		case mygo.MediaPlay, mygo.MediaPause:
			if (cmd == mygo.MediaPlay) != p.playing {
				p.TogglePlay()
			}
		case mygo.MediaNext:
			p.Next()
		case mygo.MediaPrevious:
			p.Prev()
		case mygo.MediaSeek:
			p.Seek(pos)
		}
		p.post(func() {})
	})
	return p
}

// sync shows the system, and Changed, where playback is.
func (p *Player) sync() {
	if p.Changed != nil {
		defer p.Changed()
	}
	if p.track == nil {
		mygo.NowPlaying.Clear()
		return
	}
	state := mygo.PlaybackPaused
	if p.playing {
		state = mygo.PlaybackPlaying
	}
	mygo.NowPlaying.SetPlayback(state, p.Position())
}

// announce shows the system the track, and its cover once loaded.
func (p *Player) announce(t *ytm.Track, artwork []byte) {
	state := mygo.PlaybackPaused
	if p.playing {
		state = mygo.PlaybackPlaying
	}
	mygo.NowPlaying.Set(mygo.NowPlayingInfo{
		Title:    t.Name,
		Artist:   t.ArtistNames(),
		Album:    t.Album.Name,
		Artwork:  artwork,
		Duration: t.Length(),
		Position: p.Position(),
		State:    state,
		Commands: mygo.MediaPlay | mygo.MediaPause | mygo.MediaNext | mygo.MediaPrevious | mygo.MediaSeek,
	})
}

func (p *Player) ended() {
	if err := p.brokeOff(); err != nil {
		p.resume(err)
		return
	}
	if p.repeat == RepeatOne {
		p.out.Seek(0)
		p.out.Play()
		return
	}
	if p.at+1 >= len(p.order) && p.feed != nil {
		p.awaitFeed()
		return
	}
	if p.at+1 >= len(p.order) && p.repeat == RepeatOff {
		p.playing = false
		p.sync()
		return
	}
	p.next()
}

// brokeOff returns what broke off the track's download, if its sound ended
// for that, short of the track's end.
func (p *Player) brokeOff() error {
	if p.stream == nil || p.out.Duration()-p.Position() < time.Second {
		return nil
	}
	dl, _ := p.stream.source()
	return dl.failure()
}

// maxBreaks is how many times a track may break off at about the same
// place, before it stops there.
const maxBreaks = 3

// resume loads the current track's sound again, to go on from where err
// broke it off, rather than to the next track, as if it had ended.
func (p *Player) resume(err error) {
	at := p.Position()
	p.logf("%s broke off at %v: %s", p.track.ID, at.Round(time.Millisecond), reason(err))
	if (at - p.brokeAt).Abs() > 5*time.Second {
		p.breaks = 0
	}
	p.brokeAt = at
	p.breaks++
	p.stop()
	p.pending = at
	forgetStream(p.track.ID)
	if p.breaks > maxBreaks {
		p.halt(err)
		return
	}
	p.loadSound(0)
	p.sync()
}

// halt stops at the current track, which err keeps from loading: playing
// loads it again, from where it was.
func (p *Player) halt(err error) {
	p.logf("%s stopped at %v: %s", p.track.ID, p.pending.Round(time.Millisecond), reason(err))
	p.playing = false
	p.err = locales.SongUnavailable()
	if passing(err) {
		p.err = locales.ConnectionTrouble()
	}
	p.sync()
}

func (p *Player) logf(format string, args ...any) {
	if p.Log != nil {
		p.Log(format, args...)
	}
}

// PlayQueue replaces the queue with tracks and plays the one at start.
func (p *Player) PlayQueue(tracks []ytm.Track, start int) {
	p.PlayPlaylist("", tracks, start)
}

// PlaylistID identifies the playlist that supplied the queue, even when
// several playlists start with the same song.
func (p *Player) PlaylistID() string { return p.playlistID }

// BeginSelection supersedes any deferred request for a queue. The caller
// checks Selection before starting playback once the tracks arrive.
func (p *Player) BeginSelection() uint64 {
	p.selection++
	return p.selection
}

// Selection changes on listener actions, not as playback advances on its own.
func (p *Player) Selection() uint64 { return p.selection }

// PlayPlaylist replaces the queue and remembers its source. An empty ID
// denotes tracks from a search, album or another non-playlist source.
func (p *Player) PlayPlaylist(id string, tracks []ytm.Track, start int) {
	if len(tracks) == 0 {
		return
	}
	p.BeginSelection()
	p.playlistID = id
	p.endRadio()
	start = min(max(start, 0), len(tracks)-1)
	p.queue = append([]ytm.Track(nil), tracks...)
	p.order = make([]int, len(p.queue))
	for i := range p.order {
		p.order[i] = i
	}
	if p.shuffle {
		p.shuffleOrder(start)
		p.load(0)
		return
	}
	p.load(start)
}

// PlayRadio plays tracks in their order, then goes on with those feed
// gives as the queue nears its end, until something else is played. The
// radio's name says which it is. feed calls got on the main thread.
func (p *Player) PlayRadio(name string, tracks []ytm.Track, feed func(got func([]ytm.Track, error))) {
	if len(tracks) == 0 {
		return
	}
	shuffle := p.shuffle
	p.shuffle = false
	p.PlayQueue(tracks, 0)
	p.shuffle = shuffle
	p.AttachRadio(name, feed)
}

// RadioFrom makes the track playing the first of a radio's queue, which
// goes on with tracks, then with those feed gives: without starting it
// over.
func (p *Player) RadioFrom(name string, tracks []ytm.Track, feed func(got func([]ytm.Track, error))) {
	if p.track == nil {
		return
	}
	p.queue, p.order, p.at = []ytm.Track{*p.track}, []int{0}, 0
	p.appendTracks(tracks)
	p.AttachRadio(name, feed)
}

// AttachRadio makes the queue the radio name's, which feed goes on with,
// as after restoring a session that played it.
func (p *Player) AttachRadio(name string, feed func(got func([]ytm.Track, error))) {
	p.BeginSelection()
	p.playlistID = ""
	p.endRadio()
	p.radio, p.feed = name, feed
	p.refill()
}

// EndRadio stops the radio playing: the song playing plays on, but the
// songs the radio queued after it go, and it adds no more.
func (p *Player) EndRadio() {
	if p.radio == "" && p.feed == nil {
		return
	}
	awaiting := p.awaiting
	p.endRadio()
	if p.at >= 0 && p.at+1 < len(p.order) {
		kept := make([]ytm.Track, p.at+1)
		for i, k := range p.order[:p.at+1] {
			kept[i] = p.queue[k]
		}
		p.queue, p.order = kept, make([]int, len(kept))
		for i := range p.order {
			p.order[i] = i
		}
	}
	if awaiting {
		// At its end, waiting for more: nothing plays on.
		p.playing = false
		p.sync()
	}
}

func (p *Player) endRadio() {
	p.radioGen++
	p.radio, p.feed, p.feeding, p.awaiting, p.feedFailed = "", nil, false, false, false
}

// Radio returns the name of the radio playing, or "".
func (p *Player) Radio() string { return p.radio }

// refill asks the radio for more once the queue is near its end.
func (p *Player) refill() {
	if p.feed == nil || p.feeding || p.at < len(p.order)-2 {
		return
	}
	p.feeding = true
	gen := p.radioGen
	p.feed(func(more []ytm.Track, err error) {
		if gen != p.radioGen {
			return
		}
		p.feeding = false
		p.appendTracks(more)
		switch {
		case !p.awaiting:
		case p.at+1 < len(p.order):
			p.awaiting = false
			p.load(p.at + 1)
		default:
			// The radio has nothing more: it stops at its end.
			p.awaiting, p.playing = false, false
			p.err = locales.RadioEnded()
			if err != nil && passing(err) {
				p.logf("radio %s did not go on: %s", p.radio, reason(err))
				p.err, p.feedFailed = locales.ConnectionTrouble(), true
			}
			p.sync()
		}
	})
}

// awaitFeed waits at the end of a radio's queue for what its feed gives.
func (p *Player) awaitFeed() {
	p.awaiting, p.feedFailed = true, false
	p.refill()
}

// appendTracks adds tracks to the end of the queue, but those in it.
func (p *Player) appendTracks(tracks []ytm.Track) {
	in := make(map[string]bool, len(p.queue))
	for _, t := range p.queue {
		in[t.ID] = true
	}
	for _, t := range tracks {
		if !in[t.ID] {
			in[t.ID] = true
			p.order = append(p.order, len(p.queue))
			p.queue = append(p.queue, t)
		}
	}
}

// Extend adds more to the end of the queue, if it is from, as the rest of
// a playlist comes after its first page was played: shuffled, they go in
// among the songs still to come. It reports whether it added them.
func (p *Player) Extend(from, more []ytm.Track) bool {
	if p.radio != "" || len(more) == 0 || len(p.queue) != len(from) {
		return false
	}
	for i := range from {
		if p.queue[i].ID != from[i].ID {
			return false
		}
	}
	for _, t := range more {
		p.queue = append(p.queue, t)
		if p.shuffle && p.at >= 0 {
			j := p.at + 1 + rand.IntN(len(p.order)-p.at)
			p.order = slices.Insert(p.order, j, len(p.queue)-1)
		} else {
			p.order = append(p.order, len(p.queue)-1)
		}
	}
	return true
}

// shuffleOrder shuffles the order, with first first.
func (p *Player) shuffleOrder(first int) {
	rand.Shuffle(len(p.order), func(i, j int) { p.order[i], p.order[j] = p.order[j], p.order[i] })
	for i, v := range p.order {
		if v == first {
			p.order[0], p.order[i] = p.order[i], p.order[0]
		}
	}
}

func (p *Player) ToggleShuffle() {
	p.shuffle = !p.shuffle
	if len(p.order) == 0 {
		return
	}
	cur := p.order[max(p.at, 0)]
	if p.shuffle {
		p.shuffleOrder(cur)
		p.at = 0
	} else {
		for i := range p.order {
			p.order[i] = i
		}
		p.at = cur
	}
}

func (p *Player) CycleRepeat() { p.repeat = (p.repeat + 1) % 3 }

// Current returns the track playing or loading, or nil.
func (p *Player) Current() *ytm.Track { return p.track }

// Queue returns the tracks queued, in the order they were given.
func (p *Player) Queue() []ytm.Track { return p.queue }

// Playing reports what the listener wants: false while paused.
func (p *Player) Playing() bool { return p.playing }

// Loading reports whether the current track is still loading, or has run
// out of what came in of it.
func (p *Player) Loading() bool {
	return p.loading || p.awaiting || p.playing && p.stream != nil && p.stream.starved()
}

// Ready reports whether the current track has loaded, to play.
func (p *Player) Ready() bool { return p.out != nil }

// Err returns why the current track did not play, or "".
func (p *Player) Err() string { return p.err }

// Stream returns what the current track streams, once loaded, or nil.
func (p *Player) Stream() *ytm.Stream { return p.info }

func (p *Player) Shuffle() bool      { return p.shuffle }
func (p *Player) Repeat() RepeatMode { return p.repeat }

// Lyrics returns the current track's lyrics, and whether they have loaded.
func (p *Player) Lyrics() ([]lyrics.Line, bool) { return p.lyrics, p.lyricsLoaded }

// PlainLyrics returns the current track's lyrics without times, when it
// has no timed ones.
func (p *Player) PlainLyrics() []string { return p.plainLyrics }

// LyricsFailed reports whether the current track's lyrics did not load,
// rather than there being none.
func (p *Player) LyricsFailed() bool { return p.lyricsFailed }

// Downloaded returns the share of the current track downloaded so far, or
// false before it has started to.
func (p *Player) Downloaded() (float64, bool) {
	if p.stream == nil {
		return 0, false
	}
	dl, _ := p.stream.source()
	return dl.Progress(), true
}

// Audio is the current track's sound decoded apart from what plays, as
// OpenAudio opens it: interleaved stereo at its rate, read as it
// downloads.
type Audio interface {
	SampleRate() int
	Channels() int
	Read(dst []float32) (int, error)
	// SetPosition goes to a frame, of SampleRate a second.
	SetPosition(frame int64) error
	Close() error
}

// OpenAudio opens the current track's sound again, for decoding apart
// from what plays, as for transcribing an episode. It reads the same
// download, waiting for what has not come in, and fails once the track
// changes. It works on any goroutine once opened; close it when done.
func (p *Player) OpenAudio() (Audio, error) {
	if p.stream == nil || p.track == nil {
		return nil, errors.New("player: nothing loaded")
	}
	dl, _ := p.stream.source()
	return openShared(dl, p.track.Duration)
}

// PlayOrder returns the queue's indices in play order, and where the
// current track is among them, -1 for none.
func (p *Player) PlayOrder() ([]int, int) { return p.order, p.at }

func (p *Player) Next() {
	p.BeginSelection()
	p.next()
}

func (p *Player) next() {
	if len(p.order) == 0 {
		return
	}
	at := p.at + 1
	if at >= len(p.order) {
		if p.feed != nil {
			p.stop()
			p.awaitFeed()
			return
		}
		at = 0
	}
	p.load(at)
}

// Prev plays the track before this one, however far this one has played:
// once a few seconds in, going back to its start only kept the listener
// pressing twice.
func (p *Player) Prev() {
	p.BeginSelection()
	if len(p.order) == 0 {
		return
	}
	at := p.at - 1
	if at < 0 {
		at = len(p.order) - 1
	}
	p.load(at)
}

// Jump plays the queue's track i.
func (p *Player) Jump(i int) {
	p.BeginSelection()
	for k, v := range p.order {
		if v == i {
			p.load(k)
			return
		}
	}
}

// TogglePlay pauses, fading out, or plays, fading in.
func (p *Player) TogglePlay() {
	p.BeginSelection()
	if p.feedFailed && !p.playing {
		p.playing, p.err = true, ""
		p.awaitFeed()
		p.sync()
		return
	}
	if p.out == nil {
		switch {
		case p.loading:
			// It plays once loaded, or not.
			p.playing = !p.playing
			p.sync()
		case len(p.order) > 0:
			p.loadSkipping(max(p.at, 0), 0, true, p.pending)
		}
		return
	}
	out := p.out
	if p.playing {
		p.playing = false
		p.fade.fade(0, fadeOut, func() {
			p.post(func() {
				if p.out == out && !p.playing {
					out.Pause()
					p.sync()
				}
			})
		})
		p.sync()
		return
	}
	p.playing = true
	if !p.seeking && !out.Playing() {
		if out.Position() >= out.Duration()-time.Second {
			out.Seek(0)
		}
		out.Play()
	}
	p.fade.fade(1, fadeIn, nil)
	p.sync()
}

// seekGap is how long a seek waits for what plays to fade out, which the
// audio player does over 5 ms, as it pauses: within the next buffer or
// two it sends the system.
const seekGap = 30 * time.Millisecond

// Seek moves to t. Playing, it pauses and plays again around the jump,
// which the audio player fades over a few milliseconds, rather than
// cutting from one sound to the other with a click.
func (p *Player) Seek(t time.Duration) {
	p.feedFailed = false // it plays this track again, from t
	if p.out == nil {
		p.pending = t
		return
	}
	out := p.out
	// Paused, it jumps at once; but a seek on its way paused it only for
	// the jump, and this one takes its place, playing on from there.
	if !out.Playing() && !p.seeking {
		out.Seek(t)
		p.sync()
		return
	}
	p.seekGen++
	gen := p.seekGen
	p.seeking, p.seekTo = true, t
	out.Pause()
	time.AfterFunc(seekGap, func() {
		p.post(func() {
			if gen != p.seekGen || p.out != out {
				return
			}
			p.seeking = false
			out.Seek(t)
			if p.playing || !p.fade.silent() {
				out.Play()
			}
			p.sync()
		})
	})
	p.sync()
}

func (p *Player) SetVolume(v float64) {
	p.volume = v
	p.applyGain()
}

// applyGain sets the volume of what plays: the listener's, which the ear
// hears in powers, and the track's gain, if normalizing.
func (p *Player) applyGain() {
	g := p.volume * p.volume
	if p.Normalize != nil && p.Normalize() {
		g *= p.gain
	}
	p.fade.setGain(g)
}

// normPreamp lifts normalized tracks, which NetEase brings to the quiet
// loudness of ReplayGain, nearer to how loud music plays elsewhere.
const normPreamp = 4

// normGain is the gain that brings a track as loud as others, as NetEase
// measured it, but never so loud that its peaks would clip.
func normGain(st *ytm.Stream) float64 {
	if st == nil || st.Gain == 0 && st.Peak == 0 {
		return 1
	}
	g := math.Pow(10, (st.Gain+normPreamp)/20)
	if st.Peak > 0 {
		g = min(g, 1/st.Peak)
	}
	return g
}

func (p *Player) Position() time.Duration {
	switch {
	case p.out == nil:
		return p.pending
	case p.seeking:
		return p.seekTo
	}
	return p.out.Position()
}

func (p *Player) Duration() time.Duration {
	if p.track == nil {
		return 0
	}
	return p.track.Length()
}

// Levels returns the spectrum of what plays now.
func (p *Player) Levels() ([Bands]float32, bool) {
	if p.stream == nil || p.out == nil || !p.playing {
		return [Bands]float32{}, false
	}
	_, spec := p.stream.source()
	frame := int64(p.Position().Seconds() * float64(p.stream.SampleRate()))
	return spec.at(frame)
}

func (p *Player) stop() {
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
	p.loading = false
	if out := p.out; out != nil {
		// Paused first, it fades out over a few milliseconds, rather than
		// stopping with a click.
		out.Pause()
		time.AfterFunc(100*time.Millisecond, out.Close)
	}
	p.out, p.stream, p.info = nil, nil, nil
	p.seeking = false
	p.fade.attach(nil, 1)
}

// load plays the track at order[at], skipping those that cannot play.
func (p *Player) load(at int) {
	p.loadSkipping(at, 0, true, 0)
}

// loadSkipping loads the track at order[at], to play or not, from from,
// skipping those that cannot play: skipped of them so far.
func (p *Player) loadSkipping(at, skipped int, play bool, from time.Duration) {
	p.stop()
	if p.leave != nil {
		p.leave()
	}
	p.onTrack, p.leave = context.WithCancel(context.Background())
	ctx := p.onTrack
	p.at = at
	t := p.queue[p.order[at]]
	p.track = &t
	p.playing = play
	p.awaiting, p.feedFailed = false, false
	p.brokeAt, p.breaks = 0, 0
	p.pending = from
	p.announce(&t, nil)
	p.refill()
	p.loadSound(skipped)
	p.LoadLyrics()
	if t.Album.PicURL == "" {
		return
	}
	go func() {
		cover, err := ytm.Patiently(ctx, func() ([]byte, error) { return ytm.Fetch(ytm.Sized(t.Album.PicURL, 600)) })
		if err == nil {
			p.post(func() {
				if ctx.Err() == nil {
					p.announce(&t, cover)
				}
			})
		}
	}()
}

// fetchLyrics finds a track's lyrics; tests replace it.
var fetchLyrics = ytm.Lyrics

// LoadLyrics loads the current track's lyrics, as it does when the track
// loads, or again once they failed.
func (p *Player) LoadLyrics() {
	if p.track == nil {
		return
	}
	if p.onTrack == nil {
		p.onTrack, p.leave = context.WithCancel(context.Background())
	}
	ctx, t := p.onTrack, *p.track
	p.lyrics, p.plainLyrics, p.lyricsLoaded, p.lyricsFailed = nil, nil, false, false
	go func() {
		type found struct{ lrc, trans, yrc string }
		l, err := ytm.Patiently(ctx, func() (l found, err error) {
			l.lrc, l.trans, l.yrc, err = fetchLyrics(&t)
			return l, err
		})
		var lines []lyrics.Line
		var plain []string
		if err == nil {
			lines = lyrics.Build(l.lrc, l.trans, l.yrc)
			if len(lines) == 0 {
				plain = lyrics.Plain(l.lrc)
			}
		}
		p.post(func() {
			if ctx.Err() == nil {
				p.lyrics, p.plainLyrics = lines, plain
				p.lyricsLoaded, p.lyricsFailed = true, err != nil
			}
		})
	}()
}

// loadSound loads the current track's sound, to go on from pending. It
// waits out trouble with the network, or stops there; a track that cannot
// play it skips, skipped of them so far.
func (p *Player) loadSound(skipped int) {
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	p.loading, p.err = true, ""
	at, t := p.at, *p.track
	go func() {
		level := "standard"
		if p.Quality != nil {
			level = p.Quality()
		}
		info, s, err := p.openPatiently(ctx, t, level)
		p.post(func() {
			if ctx.Err() != nil {
				if s != nil {
					s.Close()
				}
				return
			}
			p.loading = false
			if err != nil && passing(err) {
				p.halt(err)
				return
			}
			if err != nil {
				p.logf("%s cannot play: %s", t.ID, reason(err))
				p.err = locales.SongUnavailable()
				// Skip what cannot play, unless nothing in the queue can.
				if skipped+1 < len(p.order) {
					next := at + 1
					if next >= len(p.order) {
						next = 0
					}
					p.loadSkipping(next, skipped+1, p.playing, 0)
					if p.Skipped != nil {
						p.Skipped(t)
					}
				} else {
					p.playing = false
					p.sync()
				}
				return
			}
			p.stream, p.info = s, info
			p.gain = normGain(info)
			out := audio.NewPlayer(s)
			p.out = out
			// From its middle, as a session picked up again, it fades in.
			level := 1.0
			if p.pending > 0 {
				level = 0
			}
			p.fade.attach(p.out, level)
			p.applyGain()
			p.out.OnEnd(func() {
				p.post(func() {
					if p.out == out {
						p.ended()
					}
				})
			})
			if p.pending > 0 {
				p.out.Seek(p.pending)
				p.pending = 0
			}
			if p.playing {
				p.out.Play()
				p.fade.fade(1, fadeIn, nil)
			}
			p.sync()
		})
	}()
}

// openPatiently opens track t's audio as open does, trying again while the
// network is in trouble, until patience runs out or ctx ends.
func (p *Player) openPatiently(ctx context.Context, t ytm.Track, level string) (*ytm.Stream, stream, error) {
	start := time.Now()
	for try := 0; ; try++ {
		info, s, err := p.open(ctx, t, level)
		if err == nil || !passing(err) || time.Since(start) > patience || !pause(ctx, try) {
			return info, s, err
		}
		p.logf("%s did not load, trying again: %s", t.ID, reason(err))
		forgetStream(t.ID)
	}
}

// open opens track t's audio at level: kept in the cache, or else
// streamed into it, and kept once it has all come in. It gives up once ctx
// ends.
func (p *Player) open(ctx context.Context, t ytm.Track, level string) (*ytm.Stream, stream, error) {
	openStream := func(dl *download) (stream, error) {
		defer context.AfterFunc(ctx, dl.Close)()
		return openStream(dl, t.Duration)
	}
	dl, info, ok := p.Cache.lookup(t.ID, level)
	if !ok {
		var err error
		info, err = songURL(t.ID, level)
		if err != nil {
			return nil, nil, err
		}
		dl = p.Cache.download(t.ID, info)
	}
	s, err := openStream(dl)
	if err != nil && !ok && info.Level != "standard" {
		// A better stream that won't open, its URL unscrambled wrong as
		// YouTube changed its player, gives way to the standard one.
		dl.Close()
		if info, err = songURL(t.ID, "standard"); err != nil {
			return nil, nil, err
		}
		dl = p.Cache.download(t.ID, info)
		s, err = openStream(dl)
	}
	if err != nil {
		dl.Close()
		return nil, nil, err
	}
	return info, s, nil
}

// songURL finds where a song streams, and forgetStream has it look again
// rather than remember; tests replace them.
var (
	songURL      = ytm.SongURL
	forgetStream = ytm.ForgetStream
)

// Swap plays t in place of the track playing, from where that one is, as
// the music video of a song, whose sound plays instead.
func (p *Player) Swap(t ytm.Track) {
	if p.track == nil || p.at < 0 {
		return
	}
	from := p.Position()
	p.queue[p.order[p.at]] = t
	p.loadSkipping(p.at, 0, p.playing, from)
}

// Session is where playback was left, to pick up again.
type Session struct {
	PlaylistID string      `json:"playlistId,omitempty"`
	Queue      []ytm.Track `json:"queue"`
	Order      []int       `json:"order"`
	At         int         `json:"at"`
	Shuffle    bool        `json:"shuffle"`
	Repeat     RepeatMode  `json:"repeat"`
	Position   int64       `json:"position"` // milliseconds
	Radio      string      `json:"radio,omitempty"`
}

// Session returns where playback is, or false with nothing queued.
func (p *Player) Session() (Session, bool) {
	if p.track == nil || p.at < 0 {
		return Session{}, false
	}
	return Session{
		PlaylistID: p.playlistID,
		Queue:      p.queue,
		Order:      p.order,
		At:         p.at,
		Shuffle:    p.shuffle,
		Repeat:     p.repeat,
		Position:   p.Position().Milliseconds(),
		Radio:      p.radio,
	}, true
}

// Restore picks up a session where it was left, paused, and loads its
// track to play at once when asked.
func (p *Player) Restore(s Session) {
	n := len(s.Queue)
	if n == 0 || len(s.Order) != n || s.At < 0 || s.At >= n {
		return
	}
	seen := make([]bool, n)
	for _, i := range s.Order {
		if i < 0 || i >= n || seen[i] {
			return
		}
		seen[i] = true
	}
	p.playlistID = s.PlaylistID
	p.queue, p.order = s.Queue, s.Order
	p.shuffle, p.repeat = s.Shuffle, s.Repeat%3
	p.loadSkipping(s.At, 0, false, time.Duration(s.Position)*time.Millisecond)
}
