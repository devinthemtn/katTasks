//go:build !darwin && !windows

package alert

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
)

// freedesktopSound is the notification sound most Linux desktops ship.
const freedesktopSound = "/usr/share/sounds/freedesktop/stereo/message.oga"

// send uses the desktop's notification service (notify-send, or D-Bus
// through gdbus) and PulseAudio, PipeWire or ALSA for sound. Under WSL it
// sends a Windows notification instead.
func send(title, body string, s Settings) error {
	if isWSL() {
		return sendPowerShell(title, body, s, true)
	}
	if s.Sound && s.Ring > 0 {
		return sendAlarm(title, body, s)
	}
	var errs []error
	if s.Popup {
		errs = append(errs, popup(title, body, s.Urgent))
	}
	if s.Sound {
		errs = append(errs, sound(s.SoundFile))
	}
	return errors.Join(errs...)
}

// sendAlarm rings s.SoundFile for s.Ring. Its notification has a Stop
// button, and pressing it or closing the notification stops the ringing.
// That takes notify-send 0.7.10 or later; an older one, or gdbus, shows the
// notification without the button.
func sendAlarm(title, body string, s Settings) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	shown := make(chan error, 1)
	switch {
	case !s.Popup:
		shown <- nil
	case first("notify-send") == "":
		shown <- popup(title, body, s.Urgent)
	default:
		go func() {
			err := runCtx(ctx, "notify-send", []string{"-a", "katTasks", "-u", "critical", "-i", "appointment-soon",
				"-A", "stop=Stop", "--wait", title, body}, nil, "")
			switch {
			case err == nil: // Stop, or the notification was closed
				cancel()
			case ctx.Err() == nil: // no -A or --wait: show it the old way
				err = popup(title, body, s.Urgent)
			default: // it rang to the end
				err = nil
			}
			shown <- err
		}()
	}
	err := ring(ctx, s.Ring, func(ctx context.Context) error { return soundCtx(ctx, s.SoundFile) })
	cancel()
	return errors.Join(<-shown, err)
}

// isWSL reports whether this is Linux under WSL; a variable for tests.
var isWSL = func() bool {
	b, _ := os.ReadFile("/proc/sys/kernel/osrelease")
	return strings.Contains(strings.ToLower(string(b)), "microsoft")
}

// popup shows a notification; an urgent one (an alarm) stays up until it's
// dismissed, on desktops that do that.
func popup(title, body string, urgent bool) error {
	urgency, hints := "normal", "{}"
	if urgent {
		urgency, hints = "critical", "{'urgency': <byte 2>}"
	}
	switch first("notify-send", "gdbus") {
	case "notify-send":
		return run("notify-send", []string{"-a", "katTasks", "-u", urgency, "-i", "appointment-soon", title, body}, nil, "")
	case "gdbus":
		return run("gdbus", []string{"call", "--session",
			"--dest", "org.freedesktop.Notifications", "--object-path", "/org/freedesktop/Notifications",
			"--method", "org.freedesktop.Notifications.Notify",
			`"katTasks"`, "0", `"appointment-soon"`, strconv.Quote(title), strconv.Quote(body), "[]", hints, "-1"}, nil, "")
	}
	return errors.New("no notify-send or gdbus for notifications (install libnotify-bin or libnotify)")
}

func sound(file string) error { return soundCtx(context.Background(), file) }

// soundCtx plays file, or the desktop's notification sound, stopping when
// ctx is done.
func soundCtx(ctx context.Context, file string) error {
	if file == "" {
		if first("canberra-gtk-play") != "" {
			return runCtx(ctx, "canberra-gtk-play", []string{"-i", "message-new-instant", "-d", "katTasks"}, nil, "")
		}
		if _, err := os.Stat(freedesktopSound); err != nil {
			return errors.New("no sound to play: install canberra-gtk-play (libcanberra) or set alerts.sound_file")
		}
		file = freedesktopSound
	}
	p := first("paplay", "pw-play", "aplay")
	if p == "" {
		return errors.New("no paplay, pw-play or aplay to play the alert sound")
	}
	return runCtx(ctx, p, []string{file}, nil, "")
}
