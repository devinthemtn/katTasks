package alert

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// Send delivers a: a desktop notification if s.Popup, and a sound if
// s.Sound. It returns once the sound has played. A part that fails doesn't
// stop the other.
func Send(a Alert, s Settings) error {
	title, body := a.Message(s.Dates)
	return send(title, body, s)
}

// Test sends a sample alert, for katTasks remind -test.
func Test(s Settings) error {
	now := time.Now()
	return Send(Alert{Text: "This is how a katTasks reminder looks", At: now}, s)
}

// run, runCtx and lookPath reach the OS; tests replace them to see what
// would run.
var (
	run      = runCommand
	runCtx   = runCommandContext
	lookPath = exec.LookPath
)

// runCommand runs a command, and turns a failure into an error that
// includes what it printed.
func runCommand(name string, args []string, env []string, dir string) error {
	return runCommandContext(context.Background(), name, args, env, dir)
}

// runCommandContext is runCommand, killing the command when ctx is done.
func runCommandContext(ctx context.Context, name string, args []string, env []string, dir string) error {
	c := exec.CommandContext(ctx, name, args...)
	c.Env, c.Dir = env, dir
	hide(c)
	var out bytes.Buffer
	c.Stdout, c.Stderr = &out, &out
	if err := c.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		msg := strings.TrimSpace(out.String())
		if i := strings.IndexByte(msg, '\n'); i >= 0 {
			msg = msg[:i]
		}
		if msg != "" {
			return fmt.Errorf("%s: %v: %s", name, err, msg)
		}
		return fmt.Errorf("%s: %v", name, err)
	}
	return nil
}

// ring plays a sound with play over and over until d has passed (at least
// once), for alarms. It stops early, without an error, when ctx is done:
// the alarm's Stop button was pressed.
func ring(ctx context.Context, d time.Duration, play func(context.Context) error) error {
	end := time.Now().Add(d)
	for {
		if err := play(ctx); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if ctx.Err() != nil || !time.Now().Before(end) {
			return nil
		}
	}
}

// TestAlarm rings a sample alarm, for katTasks remind -test-alarm.
func TestAlarm(s Settings) error {
	now := time.Now()
	return Send(Alert{Text: "This is how a katTasks alarm sounds", At: now, Alarm: true}, s)
}

// first returns the first of the programs that is on the PATH.
func first(names ...string) string {
	for _, n := range names {
		if _, err := lookPath(n); err == nil {
			return n
		}
	}
	return ""
}
