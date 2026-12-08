//go:build windows

package service

import "fmt"

func sendSIGHUP(pid int) error {
	return fmt.Errorf("SIGHUP not supported on windows (pid=%d)", pid)
}
