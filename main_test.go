package main

import (
	"os"
	"testing"
)

// Tests opening documents must never replace the user's preferences or history.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "tbl-tests-*")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	userConfigDirFunc = func() (string, error) { return dir, nil }
	for _, key := range []string{"HOME", "USERPROFILE", "XDG_STATE_HOME"} {
		if err := os.Setenv(key, dir); err != nil {
			panic(err)
		}
	}
	m.Run()
}
