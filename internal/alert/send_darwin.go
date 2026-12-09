package alert

import (
	"context"
	"errors"
	"strconv"
	"strings"
)

const macSound = "Glass"

// send uses Notification Center through osascript (the text goes in as
// arguments, never as AppleScript), and afplay for a sound file.
func send(title, body string, s Settings) error {
	if s.Sound && s.Ring > 0 {
		return sendAlarm(title, body, s)
	}
	var errs []error
	if s.Popup {
		script := `on run argv
display notification (item 2 of argv) with title (item 1 of argv)`
		if s.Sound && s.SoundFile == "" {
			script += ` sound name "` + macSound + `"`
		}
		errs = append(errs, run("osascript", []string{"-e", script + "\nend run", title, body}, nil, ""))
	}
	switch {
	case s.Sound && s.SoundFile != "":
		errs = append(errs, run("afplay", []string{s.SoundFile}, nil, ""))
	case s.Sound && !s.Popup:
		errs = append(errs, run("afplay", []string{"/System/Library/Sounds/" + macSound + ".aiff"}, nil, ""))
	}
	return errors.Join(errs...)
}

// sendAlarm rings s.SoundFile for s.Ring. A notification can't have a
// button, so an alarm's popup is an alert with a Stop button, which stops
// the ringing.
func sendAlarm(title, body string, s Settings) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	shown := make(chan error, 1)
	if s.Popup {
		secs := strconv.Itoa(max(1, int(s.Ring.Seconds())))
		script := `on run argv
set r to display alert (item 1 of argv) message (item 2 of argv) buttons {"Stop"} default button 1 giving up after ` + secs + `
if gave up of r then error "gave up"
end run`
		go func() {
			err := runCtx(ctx, "osascript", []string{"-e", script, title, body}, nil, "")
			switch {
			case err == nil: // Stop
				cancel()
			case ctx.Err() != nil || strings.Contains(err.Error(), "gave up"): // it rang to the end
				err = nil
			}
			shown <- err
		}()
	} else {
		shown <- nil
	}
	file := s.SoundFile
	err := ring(ctx, s.Ring, func(ctx context.Context) error { return runCtx(ctx, "afplay", []string{file}, nil, "") })
	cancel()
	return errors.Join(<-shown, err)
}
