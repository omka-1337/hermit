package deploy

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSwapSaves(t *testing.T) {
	setup := func(t *testing.T) (profile, saves string) {
		tmp := t.TempDir()
		profile, saves = filepath.Join(tmp, "profile"), filepath.Join(tmp, "Saved Games", "Game")
		os.MkdirAll(filepath.Join(saves, "ManualSave-0"), 0o755)
		os.WriteFile(filepath.Join(saves, "ManualSave-0", "sav.dat"), []byte("the game's"), 0o644)
		return profile, saves
	}
	save := func(dir string) string {
		data, _ := os.ReadFile(filepath.Join(dir, "ManualSave-0", "sav.dat"))
		return string(data)
	}
	play := func(t *testing.T, saves string) {
		t.Helper()
		if got := save(saves); got != "" {
			t.Errorf("the session sees the game's save: %q", got)
		}
		// A save of the same name as one of the game's.
		os.MkdirAll(filepath.Join(saves, "ManualSave-0"), 0o755)
		if err := os.WriteFile(filepath.Join(saves, "ManualSave-0", "sav.dat"), []byte("the profile's"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	check := func(t *testing.T, profile, saves string) {
		t.Helper()
		if got := save(saves); got != "the game's" {
			t.Errorf("the game is left with %q", got)
		}
		if got := save(filepath.Join(profile, SavesDir)); got != "the profile's" {
			t.Errorf("the profile keeps %q", got)
		}
		if _, err := os.Lstat(saves + OriginalSuffix); err == nil {
			t.Error("the folder set aside is still there")
		}
	}

	t.Run("session", func(t *testing.T) {
		profile, saves := setup(t)
		s, err := SwapSaves(profile, saves)
		if err != nil {
			t.Fatal(err)
		}
		play(t, saves)
		// Twice, as after a cleanup that failed at something else.
		for range 2 {
			if err := s.Restore(); err != nil {
				t.Fatal(err)
			}
			check(t, profile, saves)
		}
	})
	t.Run("lost session", func(t *testing.T) {
		profile, saves := setup(t)
		if _, err := SwapSaves(profile, saves); err != nil {
			t.Fatal(err)
		}
		play(t, saves)
		// What the first session changed is forgotten.
		s, err := SwapSaves(profile, saves)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Restore(); err != nil {
			t.Fatal(err)
		}
		check(t, profile, saves)
	})
	t.Run("no saves yet", func(t *testing.T) {
		profile, saves := filepath.Join(t.TempDir(), "profile"), filepath.Join(t.TempDir(), "Saved Games", "Game")
		s, err := SwapSaves(profile, saves)
		if err != nil {
			t.Fatal(err)
		}
		play(t, saves)
		if err := s.Restore(); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Lstat(saves); err == nil {
			t.Error("the game has a folder of saves it did not have")
		}
	})
	t.Run("saves linked elsewhere by the user", func(t *testing.T) {
		profile, saves := setup(t)
		elsewhere := filepath.Join(t.TempDir(), "elsewhere")
		os.Rename(saves, elsewhere)
		os.Symlink(elsewhere, saves)
		s, err := SwapSaves(profile, saves)
		if err != nil {
			t.Fatal(err)
		}
		play(t, saves)
		for range 2 {
			if err := s.Restore(); err != nil {
				t.Fatal(err)
			}
		}
		check(t, profile, saves)
		if to, _ := os.Readlink(saves); to != elsewhere {
			t.Errorf("the user's link leads to %q", to)
		}
	})
	t.Run("never over other saves", func(t *testing.T) {
		profile, saves := setup(t)
		s, err := SwapSaves(profile, saves)
		if err != nil {
			t.Fatal(err)
		}
		// Steam Cloud, say, made the folder anew.
		os.Remove(saves)
		os.MkdirAll(filepath.Join(saves, "ManualSave-9"), 0o755)
		if err := s.Restore(); err == nil {
			t.Error("no word of two folders of saves")
		}
		if got := save(saves + OriginalSuffix); got != "the game's" {
			t.Errorf("the game's saves set aside: %q", got)
		}
		if _, err := SwapSaves(profile, saves); err == nil {
			t.Error("set a second folder aside over the first")
		}
	})
}
