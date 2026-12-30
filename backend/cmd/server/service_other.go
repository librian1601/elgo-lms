//go:build !windows

package main

// runService reports false: systemd and launchd run the server as an ordinary
// process.
func runService() (isService bool, err error) { return false, nil }
