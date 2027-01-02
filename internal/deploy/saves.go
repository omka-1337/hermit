package deploy

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// SavesDir is the folder of a profile with the saves of its own, when it
// keeps them.
const SavesDir = "saves"

// SavesSwap is the game's folder of saves a profile's took the place of for
// a session: Link is where the game looks for its saves, a link to Target in
// the profile while the session lasts, and Original where the game's own
// folder waits meanwhile, "" when it had none.
type SavesSwap struct {
	Link     string `json:"link"`
	Target   string `json:"target,omitempty"`
	Original string `json:"original,omitempty"`
}

// SwapSaves has the game keep its saves in the profile for the session: the
// game's folder saves is set aside and a link to the profile's folder of
// saves takes its place, as MO2 gives a profile saves of its own. When it
// fails the game's folder is where it was.
func SwapSaves(profileDir, saves string) (*SavesSwap, error) {
	mine := filepath.Join(profileDir, SavesDir)
	if err := os.MkdirAll(mine, 0o755); err != nil {
		return nil, err
	}
	swap := &SavesSwap{Link: saves, Target: mine}
	original := saves + OriginalSuffix
	_, err := os.Lstat(original)
	aside := err == nil
	if to, err := os.Readlink(saves); err == nil && to == mine {
		// Left by a session that did not finish.
		if err := os.Remove(saves); err != nil {
			return nil, err
		}
		if aside {
			swap.Original = original
		}
	} else if _, err := os.Lstat(saves); err == nil {
		if aside {
			return nil, fmt.Errorf("%s is there already; put it back as %s if it holds the game's saves", original, filepath.Base(saves))
		}
		if err := os.Rename(saves, original); err != nil {
			return nil, err
		}
		swap.Original = original
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	} else if aside {
		// Nothing took their place: they are still the game's.
		swap.Original = original
	}
	err = os.MkdirAll(filepath.Dir(saves), 0o755)
	if err == nil {
		err = os.Symlink(mine, saves)
	}
	if err != nil {
		return nil, errors.Join(err, swap.Restore())
	}
	return swap, nil
}

// Restore puts the game's own folder of saves back. Doing it again does
// nothing, so that what else a session has to undo can be tried again.
func (s *SavesSwap) Restore() error {
	if s == nil {
		return nil
	}
	// A link of the user's own, to saves kept elsewhere, stays.
	if to, err := os.Readlink(s.Link); err == nil && (s.Target == "" || to == s.Target) {
		if err := os.Remove(s.Link); err != nil {
			return err
		}
	}
	if s.Original == "" {
		return nil
	}
	if _, err := os.Lstat(s.Original); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if _, err := os.Lstat(s.Link); err == nil {
		return fmt.Errorf("%s has come up while the game's saves waited in %s; move it away for them to go back", s.Link, s.Original)
	}
	return os.Rename(s.Original, s.Link)
}
