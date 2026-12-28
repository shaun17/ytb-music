package app

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"

	"github.com/egoist/mygo"
)

// crashLogMax is the size past which a log starts over, as the app starts.
const crashLogMax = 1 << 20

// openLog opens the log name in dir to append to.
func openLog(dir, name string) (*os.File, error) {
	path := filepath.Join(dir, name)
	// Before it opens to append, which Windows does not truncate.
	if fi, err := os.Stat(path); err == nil && fi.Size() > crashLogMax {
		os.Truncate(path, 0)
	}
	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
}

// playbackLog returns what writes to playback.log in dir, which says why
// songs broke off or did not load, or nil if it can't be written.
func playbackLog(dir string) func(format string, args ...any) {
	f, err := openLog(dir, "playback.log")
	if err != nil {
		return nil
	}
	return log.New(f, "", log.LstdFlags).Printf
}

// logCrashes has the runtime write what ends the app, a panic or a fault in
// native code, to crash.log in dir as well as to standard error, which goes
// nowhere for an app opened from the Finder: it exits with status 2, of
// which the system keeps no report either. A line at each start says which
// version it was and when it started.
func logCrashes(dir string) error {
	f, err := openLog(dir, "crash.log")
	if err != nil {
		return err
	}
	defer f.Close() // the runtime keeps a copy of its own
	fmt.Fprintf(f, "\n%s %s, started %s, pid %d\n", mygo.App.Name(), mygo.App.Version(), time.Now().Format(time.DateTime), os.Getpid())
	// Every goroutine's stack: what crashes is not always at fault.
	debug.SetTraceback("all")
	return debug.SetCrashOutput(f, debug.CrashOptions{})
}
