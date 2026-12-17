//go:build !windows

package main

import "errors"

func prepareAppWindow([]string) (func(), error) { return func() {}, nil }

func createShortcut(string, []string) (string, error) {
	return "", errors.New("shortcut is only available on Windows")
}
