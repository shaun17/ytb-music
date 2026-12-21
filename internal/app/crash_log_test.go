package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A panic that ends the app is left in its log, with the stack it came
// from. The app went without a trace: its standard error leads nowhere
// once opened from the Finder, and macOS reports no crash of an app that
// exits by itself, as Go's do.
func TestCrashIsLogged(t *testing.T) {
	if dir := os.Getenv("TEST_CRASH_DIR"); dir != "" {
		if err := logCrashes(dir); err != nil {
			t.Fatal(err)
		}
		done := make(chan bool)
		// Apart from the test's own goroutine, whose panics it catches.
		go func() { crashForTest() }()
		<-done
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "crash.log")
	// One grown too long starts over.
	if err := os.WriteFile(log, []byte(strings.Repeat("old crash\n", crashLogMax/10+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestCrashIsLogged$")
	cmd.Env = append(os.Environ(), "TEST_CRASH_DIR="+dir)
	if err := cmd.Run(); err == nil {
		t.Fatal("the app did not crash")
	}
	b, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"panic: a song went wrong", "app.crashForTest"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("the log lacks %q:\n%.2000s", want, b)
		}
	}
	if strings.Contains(string(b), "old crash") {
		t.Error("the log kept what was past its size")
	}
}

func crashForTest() { panic("a song went wrong") }
