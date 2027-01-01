package redengine

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func write(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestREDmodLayout(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  string // where the folder of info.json goes
	}{
		{"no folder around it", map[string]string{"info.json": "\xef\xbb\xbf{\"name\": \"NPCs Gone Wild\"}", "archives/a.archive": ""}, "mods/NPCs Gone Wild"},
		{"no folder and no name", map[string]string{"info.json": "{", "archives/a.archive": ""}, "mods/The Mod"},
		{"in its folder", map[string]string{"MyMod/info.json": "{}", "MyMod/scripts/a.script": ""}, "mods/MyMod"},
	} {
		dir := t.TempDir()
		for f, data := range tc.files {
			write(t, filepath.Join(dir, f), data)
		}
		shape := Games[0].Shape
		shape.Game = t.TempDir()
		parts, unsure, err := shape.Layout(dir, "The Mod")
		if err != nil || unsure || len(parts) != 1 || parts[0].To != tc.want {
			t.Errorf("%s: %+v, unsure %v, %v", tc.name, parts, unsure, err)
		}
	}
}

func TestREDmods(t *testing.T) {
	game, low, high := t.TempDir(), t.TempDir(), t.TempDir()
	for _, f := range []string{
		filepath.Join(game, "mods", "Low", "info.json"), filepath.Join(low, "mods", "Low", "info.json"),
		filepath.Join(game, "mods", "High", "info.json"), filepath.Join(high, "Mods", "high", "info.json"),
		filepath.Join(game, "mods", "Own", "info.json"), filepath.Join(game, "mods", "not one", "readme.txt"),
	} {
		write(t, f, "{}")
	}
	if got := REDmods(game, []string{low, high}); !slices.Equal(got, []string{"High", "Low", "Own"}) {
		t.Errorf("REDmods: %v", got)
	}
	if got := REDmods(t.TempDir(), nil); len(got) != 0 {
		t.Errorf("a game without mods has %v", got)
	}
}
