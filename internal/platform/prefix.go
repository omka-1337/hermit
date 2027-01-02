package platform

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// WineUserDir is the folder of the Windows user in a Wine prefix, with
// Documents and Saved Games in it: a folder with drive_c in it, or Proton's
// compatibility data folder with its pfx.
func WineUserDir(prefix string) (string, error) {
	driveC := filepath.Join(prefix, "drive_c")
	if fi, err := os.Stat(filepath.Join(prefix, "pfx", "drive_c")); err == nil && fi.IsDir() {
		driveC = filepath.Join(prefix, "pfx", "drive_c")
	}
	users := filepath.Join(driveC, "users")
	entries, err := os.ReadDir(users)
	if err != nil {
		return "", errors.New(prefix + " is not a Wine prefix: it has no drive_c/users")
	}
	// Proton's user is steamuser; Wine names it after the user on Linux.
	user := ""
	for _, e := range entries {
		if !e.IsDir() || strings.EqualFold(e.Name(), "Public") {
			continue
		}
		if user == "" || e.Name() == "steamuser" {
			user = e.Name()
		}
	}
	if user == "" {
		return "", errors.New(prefix + " has no user yet; start the game in it once")
	}
	return filepath.Join(users, user), nil
}
