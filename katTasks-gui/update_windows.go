package main

import (
	"os/exec"
	"strings"
	"syscall"
)

// startInstaller runs the NSIS installer. NSIS wants /D= last and unquoted,
// which exec.Command's quoting would break, so the command line is written
// out here.
func startInstaller(setup, args string) error {
	cmd := exec.Command(setup)
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: strings.TrimSpace(`"` + setup + `" ` + args)}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func relaunch(string, []string) error { return nil }
