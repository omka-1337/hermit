package deploy

import (
	"archive/zip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func write(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func read(t *testing.T, p string) string {
	t.Helper()
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// An Unreal Engine 3 game, whose mods take the place of its packages.
func TestDeployReplacesGameFiles(t *testing.T) {
	game, profile := t.TempDir(), t.TempDir()
	write(t, game, map[string]string{
		"Binaries/Win64/BatmanAK.exe":            "game",
		"BmGame/CookedPCConsole/Batman_Skin.upk": "original skin",
		"BmGame/CookedPCConsole/Other.upk":       "untouched",
	})
	write(t, profile, map[string]string{
		"mods/skin/BmGame/CookedPCConsole/batman_skin.upk": "modded skin",
		"mods/loader/Binaries/Win64/dinput8.dll":           "loader",
	})
	target := Target{Replace: true}
	s, err := Deploy(game, profile, []string{"skin", "loader"}, target, nil)
	if err != nil {
		t.Fatal(err)
	}
	skin := filepath.Join(game, "BmGame/CookedPCConsole/Batman_Skin.upk")
	if got := read(t, skin); got != "modded skin" {
		t.Errorf("the game reads %q", got)
	}
	if got := read(t, skin+OriginalSuffix); got != "original skin" {
		t.Errorf("set aside %q", got)
	}
	if len(s.Replaced) != 1 || len(s.Hidden) != 0 {
		t.Errorf("replaced %v, hidden %v", s.Replaced, s.Hidden)
	}

	// The game writes a log during the session.
	write(t, game, map[string]string{"Binaries/Win64/loader.log": "log"})
	captured, err := Undeploy(game, target, s)
	if err != nil {
		t.Fatal(err)
	}
	if got := read(t, skin); got != "original skin" {
		t.Errorf("after the session the game has %q", got)
	}
	if _, err := os.Lstat(skin + OriginalSuffix); !os.IsNotExist(err) {
		t.Errorf("the set aside file is still there: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(game, "Binaries/Win64/dinput8.dll")); !os.IsNotExist(err) {
		t.Errorf("the loader is still in the game: %v", err)
	}
	if !slices.Equal(captured, []string{"Binaries/Win64/loader.log"}) || read(t, filepath.Join(profile, "overwrite/Binaries/Win64/loader.log")) != "log" {
		t.Errorf("captured %v", captured)
	}
}

// Without Replace the game's files stay, and with a Data folder a Root
// folder means the game folder; without one it is a folder like any other.
func TestDeployKeepsGameFilesAndRoot(t *testing.T) {
	game, profile := t.TempDir(), t.TempDir()
	write(t, game, map[string]string{"bin/x64/Game.exe": "game", "engine/config/base.ini": "game's"})
	write(t, profile, map[string]string{
		"mods/a/engine/config/base.ini": "mod's",
		"mods/a/root/notes.txt":         "a folder of the mod",
	})
	s, err := Deploy(game, profile, []string{"a"}, Target{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(game, "engine/config/base.ini")); got != "game's" {
		t.Errorf("the game's file was replaced: %q", got)
	}
	if !slices.Equal(s.Hidden, []string{"engine/config/base.ini"}) {
		t.Errorf("hidden %v", s.Hidden)
	}
	if got := read(t, filepath.Join(game, "root/notes.txt")); got != "a folder of the mod" {
		t.Errorf("root/notes.txt = %q", got)
	}
	if _, err := Undeploy(game, Target{}, s); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(game, "root")); !os.IsNotExist(err) {
		t.Errorf("the mod's folder stayed in the game: %v", err)
	}
}

func makeZip(t *testing.T, files map[string]string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "mod.zip")
	f, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for n, content := range files {
		fw, _ := w.Create(n)
		fw.Write([]byte(content))
	}
	w.Close()
	f.Close()
	return file
}

func TestShapeLayout(t *testing.T) {
	cyberpunk := Shape{
		Folders: []string{"archive", "bin", "r6"},
		Loose:   map[string]string{".archive": "archive/pc/mod", ".reds": "r6/scripts"},
		Within:  map[string]string{"cyber_engine_tweaks": "bin/x64/plugins/cyber_engine_tweaks"},
	}
	arkham := Shape{
		Folders: []string{"BmGame", "Binaries"},
		Loose:   map[string]string{".upk": "BmGame/CookedPCConsole"},
		Within:  map[string]string{"CookedPCConsole": "BmGame/CookedPCConsole"},
	}
	for _, tc := range []struct {
		name   string
		shape  Shape
		files  map[string]string
		want   []string
		unsure bool
	}{
		{"laid out as the game folder, wrapped", cyberpunk,
			map[string]string{"Mod/archive/pc/mod/a.archive": "", "Mod/r6/scripts/b.reds": "", "readme.txt": ""},
			[]string{"archive/pc/mod/a.archive", "r6/scripts/b.reds"}, false},
		{"loose archives", cyberpunk,
			map[string]string{"a.archive": "", "b.archive": "", "readme.md": ""},
			[]string{"archive/pc/mod/a.archive", "archive/pc/mod/b.archive"}, false},
		{"a Cyber Engine Tweaks folder", cyberpunk,
			map[string]string{"cyber_engine_tweaks/mods/x/init.lua": ""},
			[]string{"bin/x64/plugins/cyber_engine_tweaks/mods/x/init.lua"}, false},
		{"loose packages", arkham,
			map[string]string{"Skin/Batman_Skin.upk": ""},
			[]string{"BmGame/CookedPCConsole/Batman_Skin.upk"}, false},
		{"from CookedPCConsole", arkham,
			map[string]string{"CookedPCConsole/Batman_Skin.upk": ""},
			[]string{"BmGame/CookedPCConsole/Batman_Skin.upk"}, false},
		{"nothing known", arkham,
			map[string]string{"stuff/thing.bin": ""},
			// What it is wrapped in goes, as for the Creation Engine.
			[]string{"thing.bin"}, true},
	} {
		staged, err := Stage(makeZip(t, tc.files), t.TempDir(), tc.shape.Layout, nil)
		if err != nil {
			t.Fatal(err)
		}
		mod := filepath.Join(t.TempDir(), "mod")
		if err := staged.Install(mod, nil, Target{}); err != nil {
			t.Fatal(err)
		}
		var got []string
		filepath.WalkDir(mod, func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				rel, _ := filepath.Rel(mod, p)
				got = append(got, filepath.ToSlash(rel))
			}
			return nil
		})
		slices.Sort(got)
		if !slices.Equal(got, tc.want) || staged.Unsure != tc.unsure {
			t.Errorf("%s: installed %v (unsure %v), want %v (unsure %v)", tc.name, got, staged.Unsure, tc.want, tc.unsure)
		}
		if strings.Contains(strings.Join(got, " "), "readme") {
			t.Errorf("%s: installed the readme", tc.name)
		}
		staged.Remove()
	}
}

func TestDeployCopied(t *testing.T) {
	game, profile := t.TempDir(), t.TempDir()
	scripts := filepath.Join(game, "r6", "cache", "final.redscripts")
	os.MkdirAll(filepath.Dir(scripts), 0o755)
	os.WriteFile(scripts, []byte("game's"), 0o644)
	target := Target{Replace: true, Copied: []string{"r6/cache/final.redscripts", "r6/cache/missing"}}
	s, err := Deploy(game, profile, nil, target, nil)
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(scripts); string(data) != "game's" {
		t.Errorf("the session has %q", data)
	}
	// Written where it is, as redscript does.
	os.WriteFile(scripts, []byte("mods'"), 0o644)
	captured, err := Undeploy(game, target, s)
	if err != nil || len(captured) != 0 {
		t.Errorf("captured %v, %v", captured, err)
	}
	if data, _ := os.ReadFile(scripts); string(data) != "game's" {
		t.Errorf("the game is left with %q", data)
	}
	if _, err := os.Lstat(scripts + OriginalSuffix); err == nil {
		t.Error("the file set aside is still there")
	}
}

// A program that looks where its own file is finds the files of every mod
// there, as Linux scripts mods bring do.
func TestDeployedFilesAreInTheGame(t *testing.T) {
	game, profile := t.TempDir(), t.TempDir()
	write(t, profile, map[string]string{
		"mods/capri/voice/linux/voice.py":    "script",
		"mods/capri/voice/voices/en.voice":   "English",
		"mods/capri/voice/config.json":       "{}",
		"mods/russian/voice/voices/ru.voice": "Russian",
		"mods/russian/voice/voices/en.voice": "better English",
	})
	s, err := Deploy(game, profile, []string{"capri", "russian"}, Target{Replace: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	script, err := filepath.EvalSymlinks(filepath.Join(game, "voice/linux/voice.py"))
	if err != nil {
		t.Fatal(err)
	}
	voices := filepath.Join(filepath.Dir(filepath.Dir(script)), "voices")
	if got := read(t, filepath.Join(voices, "ru.voice")); got != "Russian" {
		t.Errorf("ru.voice = %q", got)
	}
	if got := read(t, filepath.Join(voices, "en.voice")); got != "better English" {
		t.Errorf("en.voice = %q", got)
	}

	// Written in place it is the mod's file that changes; written anew, the
	// profile keeps it in overwrite.
	write(t, game, map[string]string{"voice/config.json": "changed"})
	anew := filepath.Join(game, "voice/voices/en.voice")
	write(t, game, map[string]string{"voice/voices/new": "rewritten"})
	if err := os.Rename(filepath.Join(game, "voice/voices/new"), anew); err != nil {
		t.Fatal(err)
	}
	// A mod removed meanwhile leaves the game with the rest.
	if err := os.RemoveAll(filepath.Join(profile, "mods/russian")); err != nil {
		t.Fatal(err)
	}
	captured, err := Undeploy(game, Target{Replace: true}, s)
	if err != nil || !slices.Equal(captured, []string{"voice/voices/en.voice"}) {
		t.Errorf("captured %v, %v", captured, err)
	}
	if got := read(t, filepath.Join(profile, "mods/capri/voice/config.json")); got != "changed" {
		t.Errorf("config.json = %q", got)
	}
	if left, _ := os.ReadDir(game); len(left) != 0 {
		t.Errorf("left in the game: %v", left)
	}
}

// However far a deployment got before Hermit was gone, what was kept before
// it began puts the game back.
func TestUndeployUnfinishedDeploy(t *testing.T) {
	target := Target{Replace: true, Copied: []string{"scripts.bin"}}
	own := map[string]string{"data/a.upk": "game's a", "data/b.upk": "game's b", "scripts.bin": "scripts"}
	for done := 0; done <= 3; done++ {
		game, profile := t.TempDir(), t.TempDir()
		write(t, game, own)
		write(t, profile, map[string]string{"mods/m/data/a.upk": "mod's a", "mods/m/data/b.upk": "mod's b", "mods/m/new/c.upk": "c"})
		var kept State
		_, err := Deploy(game, profile, []string{"m"}, target, func(s State) error {
			kept = s
			return os.ErrPermission // nothing is done yet
		})
		if err == nil {
			t.Fatal("deployed without its state kept")
		}
		os.Mkdir(filepath.Join(game, "new"), 0o755)
		a, b := filepath.Join(game, "data/a.upk"), filepath.Join(game, "data/b.upk")
		if done >= 1 {
			os.Rename(a, a+OriginalSuffix)
		}
		if done >= 2 {
			os.Rename(b, b+OriginalSuffix)
			os.Link(filepath.Join(profile, "mods/m/data/a.upk"), a)
		}
		if done >= 3 {
			os.Link(filepath.Join(profile, "mods/m/new/c.upk"), filepath.Join(game, "new/c.upk"))
			os.Rename(filepath.Join(game, "scripts.bin"), filepath.Join(game, "scripts.bin"+OriginalSuffix))
		}
		// Twice, as when the first could not finish.
		for range 2 {
			if captured, err := Undeploy(game, target, kept); err != nil || len(captured) != 0 {
				t.Errorf("%d: captured %v, %v", done, captured, err)
			}
		}
		left, err := snapshot(game)
		if err != nil || !slices.Equal(left, []string{"data/", "data/a.upk", "data/b.upk", "scripts.bin"}) {
			t.Errorf("%d: the game has %v, %v", done, left, err)
		}
		for rel, content := range own {
			if got := read(t, filepath.Join(game, rel)); got != content {
				t.Errorf("%d: %s = %q", done, rel, got)
			}
		}
	}
}

// On a disk of its own the game gets symlinks.
func TestDeployAcrossDisks(t *testing.T) {
	profile, err := os.MkdirTemp("/dev/shm", "hermit-test-")
	if err != nil {
		t.Skip("no second file system to test with")
	}
	defer os.RemoveAll(profile)
	game := t.TempDir()
	write(t, profile, map[string]string{"mods/m/a/b.txt": "mod's"})
	if linkableInode(filepath.Join(profile, "mods/m/a/b.txt"), game) != 0 {
		t.Skip("the temporary folder is on the same file system")
	}
	s, err := Deploy(game, profile, []string{"m"}, Target{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(game, "a/b.txt")); got != "mod's" {
		t.Errorf("b.txt = %q", got)
	}
	if captured, err := Undeploy(game, Target{}, s); err != nil || len(captured) != 0 {
		t.Errorf("captured %v, %v", captured, err)
	}
	if left, _ := os.ReadDir(game); len(left) != 0 {
		t.Errorf("left in the game: %v", left)
	}
}
