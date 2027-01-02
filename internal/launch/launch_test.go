package launch

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"hermit/internal/deploy"
	"hermit/internal/library"
	"hermit/internal/modinstall"
	"hermit/internal/plugininfo"
)

func mkfile(t *testing.T, path string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLinkProfile(t *testing.T) {
	root := t.TempDir()
	dataRoot := filepath.Join(root, "data")
	profile := filepath.Join(dataRoot, "games/g/profiles/default")
	game := filepath.Join(root, "game")
	mkfile(t, filepath.Join(profile, "BepInEx/core/BepInEx.dll"))
	mkfile(t, filepath.Join(profile, "winhttp.dll"))
	mkfile(t, filepath.Join(profile, "doorstop_config.ini"))
	mkfile(t, filepath.Join(profile, "profile.json"))
	mkfile(t, filepath.Join(profile, "disabled/x/y.dll"))
	mkfile(t, filepath.Join(game, "Game.exe"))

	links, err := LinkProfile(game, profile, dataRoot)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(links, []string{"BepInEx", "doorstop_config.ini", "winhttp.dll"}) {
		t.Fatalf("links: %v", links)
	}
	if _, err := os.Stat(filepath.Join(game, "BepInEx/core/BepInEx.dll")); err != nil {
		t.Error("BepInEx not reachable through link")
	}

	// Stale links from a crashed session are replaced.
	if _, err := LinkProfile(game, profile, dataRoot); err != nil {
		t.Errorf("relink: %v", err)
	}

	if err := Unlink(game, links, dataRoot); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(game)
	if len(entries) != 1 {
		t.Errorf("game dir not clean: %v", entries)
	}
	if _, err := os.Stat(filepath.Join(profile, "winhttp.dll")); err != nil {
		t.Error("unlink removed profile files")
	}
}

func TestLinkProfileConflictsAndVanilla(t *testing.T) {
	root := t.TempDir()
	dataRoot := filepath.Join(root, "data")
	profile := filepath.Join(dataRoot, "p")
	game := filepath.Join(root, "game")
	mkfile(t, filepath.Join(profile, "BepInEx/plugins/a.dll"))

	// No active loader: nothing is linked.
	if links, err := LinkProfile(game, profile, dataRoot); err != nil || len(links) != 0 {
		t.Fatalf("vanilla: %v %v", links, err)
	}

	mkfile(t, filepath.Join(profile, "winhttp.dll"))
	mkfile(t, filepath.Join(game, "BepInEx/manual.dll")) // manual BepInEx install
	_, err := LinkProfile(game, profile, dataRoot)
	if !errors.Is(err, ErrConflict) || !strings.Contains(err.Error(), "BepInEx") {
		t.Fatalf("conflict: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(game, "winhttp.dll")); err == nil {
		t.Error("nothing must be linked on conflict")
	}
	// Unlink never removes real files.
	Unlink(game, []string{"BepInEx"}, dataRoot)
	if _, err := os.Stat(filepath.Join(game, "BepInEx/manual.dll")); err != nil {
		t.Error("real files removed")
	}
}

func TestWithDLLOverride(t *testing.T) {
	cases := map[string]string{
		"":                                "WINEDLLOVERRIDES=winhttp=n,b",
		"WINEDLLOVERRIDES=d3d11=n":        "WINEDLLOVERRIDES=d3d11=n;winhttp=n,b",
		"WINEDLLOVERRIDES=winhttp=b":      "WINEDLLOVERRIDES=winhttp=b",
		"WINEDLLOVERRIDES=dxgi,WinHTTP=n": "WINEDLLOVERRIDES=dxgi,WinHTTP=n",
	}
	for in, want := range cases {
		env := []string{"HOME=/h"}
		if in != "" {
			env = append(env, in)
		}
		got := withDLLOverride(env, "winhttp", "n,b")
		if got[len(got)-1] != want {
			t.Errorf("%q: got %q", in, got[len(got)-1])
		}
	}
}

func TestWrapperRun(t *testing.T) {
	tmp := t.TempDir()
	lib, _ := library.New(filepath.Join(tmp, "lib"), nil)
	gamePath := filepath.Join(tmp, "game")
	mkfile(t, filepath.Join(gamePath, "UnityPlayer.dll"))
	mkfile(t, filepath.Join(gamePath, "Game.exe"))
	os.MkdirAll(filepath.Join(gamePath, "Game_Data/Managed"), 0o755)
	game, err := lib.AddGame("Game", gamePath)
	if err != nil || game.Runtime != library.RuntimeProton {
		t.Fatalf("add game: %+v %v", game, err)
	}
	profileDir, _ := lib.ProfileDir(game.ID, game.ActiveProfile)
	mkfile(t, filepath.Join(profileDir, "winhttp.dll"))
	mkfile(t, filepath.Join(profileDir, "doorstop_config.ini"))

	// The "game" records what it sees: links in place and the DLL override.
	report := filepath.Join(tmp, "report")
	logFile := filepath.Join(profileDir, "BepInEx", "LogOutput.log")
	os.MkdirAll(filepath.Dir(logFile), 0o755)
	script := `test -L winhttp.dll && echo linked >> ` + report + `; echo "$WINEDLLOVERRIDES" >> ` + report +
		`; printf '[Info   :   BepInEx] Loading [A 1.0]\n' > '` + logFile + `'; exit 3`
	w := &Wrapper{Lib: lib, Installer: modinstall.NewInstaller(lib, nil, nil)}
	var notified string
	w.Notify = func(s, b string) { notified = s + ": " + b }

	t.Chdir(gamePath)
	code := w.Run([]string{"--game", game.ID, "--", "sh", "-c", script})
	if code != 3 {
		t.Errorf("exit code %d", code)
	}
	data, _ := os.ReadFile(report)
	if string(data) != "linked\nwinhttp=n,b\n" || notified != "" {
		t.Errorf("game saw %q, notified %q", data, notified)
	}
	if _, err := os.Lstat(filepath.Join(gamePath, "winhttp.dll")); err == nil {
		t.Error("links not cleaned up")
	}
	dataDir, _ := lib.GameDataDir(game.ID)
	if s, _ := ReadSession(dataDir); s != nil {
		t.Error("session not removed")
	}
	rep, err := ReadReport(dataDir, game.ActiveProfile)
	if err != nil || rep == nil || !rep.BepInExStarted || !slices.Equal(rep.Loaded, []string{"A 1.0"}) {
		t.Errorf("report: %+v %v", rep, err)
	}

	// A log left from an earlier session means BepInEx did not start this time.
	old := time.Now().Add(-time.Hour)
	os.Chtimes(logFile, old, old)
	w.Run([]string{"--game", game.ID, "--", "true"})
	if rep, _ := ReadReport(dataDir, game.ActiveProfile); rep == nil || rep.BepInExStarted {
		t.Errorf("stale log: %+v", rep)
	}

	// Unknown game: the command still runs, without mods, and the user is told.
	t.Setenv("SteamAppId", "999")
	if code := w.Run([]string{"--", "true"}); code != 0 || notified == "" {
		t.Errorf("unknown game: code %d notified %q", code, notified)
	}
}

const sampleLog = "[Message:   BepInEx] BepInEx 5.4.23.5 - Lethal Company (9/17/2026 11:46:42 AM)\r\n" +
	`[Info   :   BepInEx] Running under Unity v2022.3.9.8303977
[Message:   BepInEx] Chainloader started
[Info   :   BepInEx] 5 plugins to load
[Info   :   BepInEx] Loading [MoreCompany 1.14.0]
[Warning:   BepInEx] Skipping [Old Thing 1.0.0] because a newer version exists (Old Thing 1.2.0)
[Error  :   BepInEx] Could not load [Yippee tbh mod 1.2.4] because it is incompatible with: com.other.mod
[Error  :   BepInEx] Could not load [Needs Stuff 2.0.0] because it has missing dependencies: com.lib.core (v1.0.0 or newer)
[Error  :   BepInEx] Skipping [Chained 1.0.0] because it has a dependency that was not loaded. See previous errors for details.
[Error  :   BepInEx] Error loading [Crashy 0.1.0] : System.NullReferenceException: Object reference not set
  at Crashy.Plugin.Awake ()
[Info   :   MoreCompany] Loading [Not BepInEx 1.0]
[Message:   BepInEx] Chainloader startup complete
`

func TestParseLog(t *testing.T) {
	rep := ParseLog(strings.NewReader(sampleLog))
	if rep.BepInExVersion != "5.4.23.5" || !slices.Equal(rep.Loaded, []string{"MoreCompany 1.14.0"}) {
		t.Errorf("version/loaded: %q %v", rep.BepInExVersion, rep.Loaded)
	}
	want := []Issue{
		{Kind: IssueNewerVersionExists, Plugin: "Old Thing 1.0.0", Detail: "Old Thing 1.2.0"},
		{Kind: IssueIncompatible, Plugin: "Yippee tbh mod 1.2.4", Detail: "com.other.mod"},
		{Kind: IssueMissingDependencies, Plugin: "Needs Stuff 2.0.0", Detail: "com.lib.core (v1.0.0 or newer)"},
		{Kind: IssueDependencyNotLoaded, Plugin: "Chained 1.0.0"},
		{Kind: IssueLoadError, Plugin: "Crashy 0.1.0", Detail: "System.NullReferenceException: Object reference not set"},
	}
	if !slices.Equal(rep.Issues, want) {
		t.Errorf("issues:\n got  %+v\n want %+v", rep.Issues, want)
	}
}

func TestMatchMod(t *testing.T) {
	mods := []library.Mod{
		{ID: "notnotnotswipez-MoreCompany", Name: "MoreCompany", Files: []string{"BepInEx/plugins/notnotnotswipez-MoreCompany/MoreCompany.dll"}},
		{ID: "a-Suits", Name: "More_Suits", Files: []string{"BepInEx/plugins/a-Suits/moresuits/MoreSuits.dll"}},
	}
	mods = append(mods, library.Mod{ID: "sunnobunno-YippeeMod", Name: "YippeeMod", Plugins: []plugininfo.Plugin{{GUID: "sunnobunno.YippeeMod", Name: "Yippee tbh mod", Version: "1.2.4"}}})
	cases := map[string]string{
		"MoreCompany 1.14.0":   "notnotnotswipez-MoreCompany",
		"More Suits 1.5.2":     "a-Suits",
		"Yippee tbh mod 1.2.4": "sunnobunno-YippeeMod", // only the plugin name matches
		"Unknown 1.0":          "",
	}
	for plugin, want := range cases {
		if got := matchMod(mods, plugin); got != want {
			t.Errorf("%q: got %q want %q", plugin, got, want)
		}
	}
}

func TestWrapperRunNative(t *testing.T) {
	tmp := t.TempDir()
	lib, _ := library.New(filepath.Join(tmp, "lib"), nil)
	gamePath := filepath.Join(tmp, "game")
	mkfile(t, filepath.Join(gamePath, "UnityPlayer.so"))
	mkfile(t, filepath.Join(gamePath, "valheim.x86_64"))
	os.MkdirAll(filepath.Join(gamePath, "valheim_Data/Managed"), 0o755)
	game, err := lib.AddGame("Valheim", gamePath)
	if err != nil || game.Runtime != library.RuntimeNative {
		t.Fatalf("add game: %+v %v", game, err)
	}
	profileDir, _ := lib.ProfileDir(game.ID, game.ActiveProfile)
	mkfile(t, filepath.Join(profileDir, "BepInEx/core/BepInEx.Preloader.dll"))
	report := filepath.Join(tmp, "report")
	// Written without the executable bit, as unpacked from a zip.
	script := "#!/bin/sh\necho \"$@\" > '" + report + "'\nprintf '[Info   :   BepInEx] Loading [A 1.0]\\n' > \"$(dirname \"$0\")/BepInEx/LogOutput.log\"\n"
	if err := os.WriteFile(filepath.Join(profileDir, "start_game_bepinex.sh"), []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}

	w := &Wrapper{Lib: lib, Installer: modinstall.NewInstaller(lib, nil, nil)}
	code := w.Run([]string{"--game", game.ID, "--", "reaper", "SteamLaunch", "AppId=892970", "--", "./valheim.x86_64", "-console"})
	if code != 0 {
		t.Fatalf("exit code %d", code)
	}
	if data, _ := os.ReadFile(report); string(data) != "reaper SteamLaunch AppId=892970 -- ./valheim.x86_64 -console\n" {
		t.Errorf("launcher got %q", data)
	}
	entries, _ := os.ReadDir(gamePath)
	if len(entries) != 3 {
		t.Errorf("native launch must not touch the game folder: %v", entries)
	}
	dataDir, _ := lib.GameDataDir(game.ID)
	if rep, _ := ReadReport(dataDir, game.ActiveProfile); rep == nil || !rep.BepInExStarted {
		t.Errorf("report: %+v", rep)
	}

	// Without an active loader the game starts vanilla.
	os.RemoveAll(filepath.Join(profileDir, "BepInEx/core"))
	os.Remove(report)
	if code := w.Run([]string{"--game", game.ID, "--", "true"}); code != 0 {
		t.Errorf("vanilla exit code %d", code)
	}
	if _, err := os.Stat(report); err == nil {
		t.Error("launcher must not run without BepInEx")
	}
}

func TestParseLogCompleteAndErrors(t *testing.T) {
	rep := ParseLog(strings.NewReader(sampleLog))
	if !rep.Complete {
		t.Error("a log that reaches the end of loading is not marked complete")
	}
	// Four error lines from BepInEx itself; the warning does not count.
	if rep.Errors != 4 {
		t.Errorf("errors = %d, want 4", rep.Errors)
	}
}

// Modpacks often turn on timestamps; every line then starts with the time.
func TestParseLogWithTimestamps(t *testing.T) {
	const log = "[Message:   BepInEx] BepInEx 5.4.21.0 - REPO (9/21/2026 9:53:20 PM)\n" +
		"[21:53:31.6107579] [Info   :   BepInEx] Loading [REPOLib 2.1.0]\n" +
		"[21:53:31.6547580] [Info   :   BepInEx] Loading [Valuables 1.0.0]\n" +
		"[21:55:13.4688472] [Error  : Unity Log] MissingMethodException: Method not found: void .PlayerAvatar.ChatMessageSend(string,bool)\n" +
		"[21:55:13.4778472] [Error  :   BepInEx] Error loading [Valuables 1.0.0] : System.TypeLoadException\n"
	rep := ParseLog(strings.NewReader(log))
	if rep.BepInExVersion != "5.4.21.0" {
		t.Errorf("version = %q", rep.BepInExVersion)
	}
	if !slices.Equal(rep.Loaded, []string{"REPOLib 2.1.0", "Valuables 1.0.0"}) {
		t.Errorf("loaded = %q", rep.Loaded)
	}
	if len(rep.Issues) != 1 || rep.Issues[0].Kind != IssueLoadError {
		t.Errorf("issues = %+v", rep.Issues)
	}
	if rep.Errors != 2 {
		t.Errorf("errors = %d, want 2 (the game's own and BepInEx's)", rep.Errors)
	}
	// It never reached "Chainloader startup complete": the game stopped there.
	if rep.Complete {
		t.Error("an unfinished log is marked complete")
	}
}

func TestNotStarted(t *testing.T) {
	mods := []library.Mod{
		{ID: "A-Loaded", Active: true, Plugins: []plugininfo.Plugin{{Name: "Loaded One", Version: "1.0.0"}}},
		{ID: "B-Stuck", Active: true, Plugins: []plugininfo.Plugin{{Name: "Stuck", Version: "2.0.0"}}},
		{ID: "C-Disabled", Active: false, Plugins: []plugininfo.Plugin{{Name: "Off", Version: "1.0.0"}}},
		{ID: "D-Library", Active: true}, // no plugins read: not counted
	}
	count, missing := notStarted(mods, []string{"Loaded One 1.0.0"})
	if count != 2 {
		t.Errorf("plugin mods = %d, want 2 (the disabled one and the one without plugins do not count)", count)
	}
	if !slices.Equal(missing, []string{"B-Stuck"}) {
		t.Errorf("not started = %q", missing)
	}
}

func TestRunCreationEngineGame(t *testing.T) {
	tmp := t.TempDir()
	lib, err := library.New(filepath.Join(tmp, "lib"), nil)
	if err != nil {
		t.Fatal(err)
	}
	gamePath := filepath.Join(tmp, "Skyrim Special Edition")
	mkfile(t, filepath.Join(gamePath, "SkyrimSE.exe"))
	mkfile(t, filepath.Join(gamePath, "SkyrimSELauncher.exe"))
	mkfile(t, filepath.Join(gamePath, "Data", "Skyrim.esm"))
	game, err := lib.AddGame("Skyrim", gamePath)
	if err != nil || game.Engine != library.EngineCreation {
		t.Fatalf("add game: %+v %v", game, err)
	}
	profileDir, _ := lib.ProfileDir(game.ID, game.ActiveProfile)
	mkfile(t, filepath.Join(profileDir, "mods", "skse", "Root", "skse64_loader.exe"))
	mkfile(t, filepath.Join(profileDir, "mods", "ui", "SkyUI_SE.esp"))
	mkfile(t, filepath.Join(profileDir, "mods", "off", "Off.esp"))
	if _, err := lib.UpdateProfile(game.ID, game.ActiveProfile, func(p *library.Profile) error {
		p.Mods = []library.Mod{
			{ID: "skse", Name: "SKSE", Enabled: true, Active: true},
			{ID: "ui", Name: "SkyUI", Enabled: true, Active: true},
			{ID: "off", Name: "Off", Enabled: false},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	compatData := filepath.Join(tmp, "compatdata", "489830")
	t.Setenv("STEAM_COMPAT_DATA_PATH", compatData)
	plugins := filepath.Join(compatData, "pfx/drive_c/users/steamuser/AppData/Local/Skyrim Special Edition/Plugins.txt")

	// The "game" records what it sees: which file it was started as, the
	// mods in Data and the plugin list.
	report := filepath.Join(tmp, "report")
	script := `basename "$1" >> ` + report + `; test -f Data/SkyUI_SE.esp && ! test -L Data/SkyUI_SE.esp && echo linked >> ` + report +
		`; test -e Data/Off.esp && echo disabled mod deployed >> ` + report +
		`; grep -c SkyUI_SE '` + plugins + `' >> ` + report +
		`; mkdir -p Data/SKSE && echo log > Data/SKSE/written.log`
	w := &Wrapper{Lib: lib, Installer: modinstall.NewInstaller(lib, nil, nil)}
	var notified string
	w.Notify = func(s, b string) { notified = s + ": " + b }

	t.Chdir(gamePath)
	if code := w.Run([]string{"--game", game.ID, "--", "sh", "-c", script, "sh", filepath.Join(gamePath, "SkyrimSELauncher.exe")}); code != 0 {
		t.Errorf("exit code %d", code)
	}
	if data, _ := os.ReadFile(report); string(data) != "skse64_loader.exe\nlinked\n1\n" || notified != "" {
		t.Errorf("game saw %q, notified %q", data, notified)
	}
	for _, rel := range []string{"Data/SkyUI_SE.esp", "skse64_loader.exe", "Data/SKSE"} {
		if _, err := os.Lstat(filepath.Join(gamePath, rel)); err == nil {
			t.Errorf("%s is still in the game folder", rel)
		}
	}
	if _, err := os.Stat(filepath.Join(profileDir, "overwrite", "SKSE", "written.log")); err != nil {
		t.Errorf("the file written during the session is not in overwrite: %v", err)
	}
	if _, err := os.Stat(plugins); err == nil {
		t.Error("plugins.txt the session made is still in the prefix")
	}
	dataDir, _ := lib.GameDataDir(game.ID)
	for _, name := range []string{library.SessionFile, deployFile} {
		if _, err := os.Stat(filepath.Join(dataDir, name)); err == nil {
			t.Errorf("%s not removed", name)
		}
	}
}

func TestRunREDengineGame(t *testing.T) {
	tmp := t.TempDir()
	lib, err := library.New(filepath.Join(tmp, "lib"), nil)
	if err != nil {
		t.Fatal(err)
	}
	gamePath := filepath.Join(tmp, "Cyberpunk 2077")
	mkfile(t, filepath.Join(gamePath, "bin", "x64", "Cyberpunk2077.exe"))
	mkfile(t, filepath.Join(gamePath, "REDprelauncher.exe"))
	game, err := lib.AddGame("Cyberpunk 2077", gamePath)
	if err != nil || game.Engine != library.EngineRED {
		t.Fatalf("add game: %+v %v", game, err)
	}
	profileDir, _ := lib.ProfileDir(game.ID, game.ActiveProfile)
	mkfile(t, filepath.Join(profileDir, "mods", "cet", "bin", "x64", "version.dll"))
	mkfile(t, filepath.Join(profileDir, "mods", "cet", "bin", "x64", "plugins", "cyber_engine_tweaks.asi"))
	mkfile(t, filepath.Join(profileDir, "mods", "outfit", "archive", "pc", "mod", "outfit.archive"))
	if _, err := lib.UpdateProfile(game.ID, game.ActiveProfile, func(p *library.Profile) error {
		p.Mods = []library.Mod{
			{ID: "cet", Name: "Cyber Engine Tweaks", Enabled: true, Active: true},
			{ID: "outfit", Name: "Outfit", Enabled: true, Active: true},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WINEDLLOVERRIDES", "")

	report := filepath.Join(tmp, "report")
	script := `test -f archive/pc/mod/outfit.archive && ! test -L archive/pc/mod/outfit.archive && echo linked >> ` + report + `; echo "$WINEDLLOVERRIDES" >> ` + report +
		`; echo log > bin/x64/plugins/cyber_engine_tweaks.log`
	w := &Wrapper{Lib: lib, Installer: modinstall.NewInstaller(lib, nil, nil)}
	t.Chdir(gamePath)
	if code := w.Run([]string{"--game", game.ID, "--", "sh", "-c", script, "sh", filepath.Join(gamePath, "REDprelauncher.exe")}); code != 0 {
		t.Errorf("exit code %d", code)
	}
	if data, _ := os.ReadFile(report); string(data) != "linked\nversion=n,b\n" {
		t.Errorf("game saw %q", data)
	}
	for _, rel := range []string{"archive/pc/mod", "bin/x64/version.dll", "bin/x64/plugins"} {
		if _, err := os.Lstat(filepath.Join(gamePath, rel)); err == nil {
			t.Errorf("%s is still in the game folder", rel)
		}
	}
	if _, err := os.Stat(filepath.Join(profileDir, "overwrite", "bin", "x64", "plugins", "cyber_engine_tweaks.log")); err != nil {
		t.Errorf("the log written during the session is not in overwrite: %v", err)
	}
}

// A profile with saves of its own plays with those, and the game's come back
// however the session goes.
func TestRunWithProfileSaves(t *testing.T) {
	tmp := t.TempDir()
	lib, err := library.New(filepath.Join(tmp, "lib"), nil)
	if err != nil {
		t.Fatal(err)
	}
	gamePath := filepath.Join(tmp, "Cyberpunk 2077")
	mkfile(t, filepath.Join(gamePath, "bin", "x64", "Cyberpunk2077.exe"))
	game, err := lib.AddGame("Cyberpunk 2077", gamePath)
	if err != nil {
		t.Fatal(err)
	}
	profileDir, _ := lib.ProfileDir(game.ID, game.ActiveProfile)
	mkfile(t, filepath.Join(profileDir, "mods", "coop", "red4ext", "plugins", "coop.dll"))
	own := func(on bool) {
		if _, err := lib.UpdateProfile(game.ID, game.ActiveProfile, func(p *library.Profile) error {
			p.Mods = []library.Mod{{ID: "coop", Name: "Co-op", Enabled: true, Active: true}}
			p.ProfileSaves = on
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	prefix := filepath.Join(tmp, "compatdata")
	saves := filepath.Join(prefix, "pfx", "drive_c", "users", "steamuser", "Saved Games", "CD Projekt Red", "Cyberpunk 2077")
	mkfile(t, filepath.Join(saves, "ManualSave-0", "sav.dat"))
	t.Setenv("WINEPREFIX", "")
	report := filepath.Join(tmp, "report")
	// Notes the saves the game sees, and saves.
	script := `ls "` + saves + `" > "` + report + `"; ls red4ext/plugins >> "` + report + `"; mkdir -p "` + saves + `/AutoSave-0"; exit 3`
	t.Chdir(gamePath)
	run := func() string {
		t.Helper()
		var said string
		w := &Wrapper{Lib: lib, Installer: modinstall.NewInstaller(lib, nil, nil), Notify: func(_, body string) { said = body }}
		if code := w.Run([]string{"--game", game.ID, "--", "sh", "-c", script, "sh", filepath.Join(gamePath, "bin", "x64", "Cyberpunk2077.exe")}); code != 3 {
			t.Errorf("exit code %d", code)
		}
		for _, p := range []string{filepath.Join(gamePath, "red4ext"), saves + deploy.OriginalSuffix} {
			if _, err := os.Lstat(p); err == nil {
				t.Errorf("%s is left after the session", p)
			}
		}
		data, _ := os.ReadFile(report)
		return string(data) + said
	}

	t.Setenv("STEAM_COMPAT_DATA_PATH", prefix)
	own(true)
	for _, want := range []string{"coop.dll\n", "AutoSave-0\ncoop.dll\n"} {
		if got := run(); got != want {
			t.Errorf("the game saw %q, not %q", got, want)
		}
		if entries, _ := os.ReadDir(saves); len(entries) != 1 || entries[0].Name() != "ManualSave-0" {
			t.Errorf("the game is left with the saves %v", entries)
		}
	}
	own(false)
	if got := run(); got != "ManualSave-0\ncoop.dll\n" {
		t.Errorf("with the game's saves it saw %q", got)
	}
	// Nowhere to put them: the mods do not stay in the game either.
	own(true)
	t.Setenv("STEAM_COMPAT_DATA_PATH", filepath.Join(tmp, "nowhere"))
	if got := run(); !strings.Contains(got, "the profile's own saves") {
		t.Errorf("without a prefix: %q", got)
	}
}

func TestRunREDmod(t *testing.T) {
	tmp := t.TempDir()
	lib, err := library.New(filepath.Join(tmp, "lib"), nil)
	if err != nil {
		t.Fatal(err)
	}
	gamePath := filepath.Join(tmp, "Cyberpunk 2077")
	for _, f := range []string{"bin/x64/Cyberpunk2077.exe", "REDprelauncher.exe", "tools/redmod/bin/redMod.exe"} {
		mkfile(t, filepath.Join(gamePath, f))
	}
	game, err := lib.AddGame("Cyberpunk 2077", gamePath)
	if err != nil {
		t.Fatal(err)
	}
	profileDir, _ := lib.ProfileDir(game.ID, game.ActiveProfile)
	mkfile(t, filepath.Join(profileDir, "mods", "npcs", "mods", "NPCs Gone Wild", "info.json"))
	enable := func(on bool) {
		if _, err := lib.UpdateProfile(game.ID, game.ActiveProfile, func(p *library.Profile) error {
			p.Mods = []library.Mod{{ID: "npcs", Name: "NPCs", Enabled: on, Active: on}}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	report := filepath.Join(tmp, "report")
	// Steam's reaper runs what follows its own arguments.
	reaper := filepath.Join(tmp, "reaper")
	if err := os.WriteFile(reaper, []byte("#!/bin/sh\nshift 3\nexec \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	// What runs the game's files, as Proton does: notes what it is given.
	proton := filepath.Join(tmp, "proton")
	run := func(redmodCode string) string {
		t.Helper()
		os.Remove(report)
		script := "#!/bin/sh\necho \"$@\" >> '" + report + "'\ncase $1 in *redMod.exe) mkdir -p r6/cache/modded; echo x > r6/cache/modded/mods.json; exit " + redmodCode + ";; esac\n"
		if err := os.WriteFile(proton, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Chdir(gamePath)
		w := &Wrapper{Lib: lib, Installer: modinstall.NewInstaller(lib, nil, nil)}
		w.Run([]string{"--game", game.ID, "--", reaper, "SteamLaunch", "AppId=1091500", "--", proton, filepath.Join(gamePath, "REDprelauncher.exe"), "--launcher-skip"})
		data, _ := os.ReadFile(report)
		return string(data)
	}
	game1 := filepath.Join(gamePath, "REDprelauncher.exe") + " --launcher-skip"
	deployed := filepath.Join(gamePath, "tools/redmod/bin/redMod.exe") + " deploy -root=Z:" + gamePath + " -mod=NPCs Gone Wild\n"
	cache := filepath.Join(profileDir, "overwrite", "r6", "cache", "modded", "mods.json")

	enable(true)
	if got := run("0"); got != deployed+game1+" -modded\n" {
		t.Errorf("with a REDmod mod ran:\n%s", got)
	}
	if _, err := os.Stat(cache); err != nil {
		t.Errorf("what REDmod made is not kept: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(gamePath, "mods")); err == nil {
		t.Error("the mods folder is still in the game")
	}
	if got := run("1"); got != deployed+game1+"\n" {
		t.Errorf("with REDmod failing ran:\n%s", got)
	}
	enable(false)
	if got := run("0"); got != game1+"\n" {
		t.Errorf("without REDmod mods ran:\n%s", got)
	}
	if _, err := os.Stat(cache); err == nil {
		t.Error("what REDmod made of mods gone is still there")
	}
}

func TestWithExecutable(t *testing.T) {
	game := "/games/Skyrim Special Edition"
	steam := []string{"/steam/reaper", "SteamLaunch", "AppId=489830", "--", "/steam/proton", "waitforexitandrun", game + "/SkyrimSELauncher.exe"}
	got := withExecutable(steam, game, game+"/Tools/Launcher.exe")
	if got[len(got)-1] != game+"/Tools/Launcher.exe" || steam[len(steam)-1] != game+"/SkyrimSELauncher.exe" {
		t.Errorf("Steam command: %v (original %v)", got, steam)
	}
	// Steam reaching the game folder through a symlink: found by name.
	linked := []string{"/steam/proton", "run", "/home/u/.steam/steam/steamapps/common/Game/Game.exe"}
	if got := withExecutable(linked, "/home/u/.local/share/Steam/steamapps/common/Game", "/x/Launcher.exe", "Game.exe"); got[2] != "/x/Launcher.exe" {
		t.Errorf("by name: %v", got)
	}
	if got := withExecutable([]string{"sh", "-c", "true"}, game, "/x.exe"); !slices.Equal(got, []string{"sh", "-c", "true"}) {
		t.Errorf("nothing to replace: %v", got)
	}
}

func TestChosenExecutableOverridesSKSE(t *testing.T) {
	tmp := t.TempDir()
	lib, err := library.New(filepath.Join(tmp, "lib"), nil)
	if err != nil {
		t.Fatal(err)
	}
	gamePath := filepath.Join(tmp, "Skyrim Special Edition")
	for _, f := range []string{"SkyrimSE.exe", "SkyrimSELauncher.exe", "skse64_loader.exe", "Data/Skyrim.esm"} {
		mkfile(t, filepath.Join(gamePath, f))
	}
	game, err := lib.AddGame("Skyrim", gamePath)
	if err != nil {
		t.Fatal(err)
	}
	w := &Wrapper{Lib: lib, Installer: modinstall.NewInstaller(lib, nil, nil)}
	run := func() string {
		t.Helper()
		plan, err := w.Prepare(game.ID, []string{"proton", "waitforexitandrun", filepath.Join(gamePath, "SkyrimSELauncher.exe")}, nil, os.Getpid(), nil, false)
		if err != nil {
			t.Fatal(err)
		}
		if err := w.Cleanup(game.ID); err != nil {
			t.Fatal(err)
		}
		return filepath.Base(plan.Command[len(plan.Command)-1])
	}
	if got := run(); got != "skse64_loader.exe" {
		t.Errorf("automatic: started %s", got)
	}
	if _, err := lib.SetLaunchExecutable(game.ID, "SkyrimSE.exe"); err != nil {
		t.Fatal(err)
	}
	if got := run(); got != "SkyrimSE.exe" {
		t.Errorf("chosen: started %s", got)
	}
}

func TestSteamProtonCommand(t *testing.T) {
	root := t.TempDir()
	steamRoot := filepath.Join(root, "Steam")
	proton := filepath.Join(steamRoot, "steamapps/common/Proton - Experimental")
	runtime := filepath.Join(steamRoot, "steamapps/common/SteamLinuxRuntime_4")
	compatData := filepath.Join(root, "Library/steamapps/compatdata/489830")
	for path, content := range map[string]string{
		filepath.Join(proton, "proton"):                               "",
		filepath.Join(proton, "toolmanifest.vdf"):                     `"manifest" { "commandline" "/proton %verb%" "require_tool_appid" "4183110" }`,
		filepath.Join(runtime, "_v2-entry-point"):                     "",
		filepath.Join(steamRoot, "steamapps/appmanifest_4183110.acf"): `"AppState" { "appid" "4183110" "name" "Steam Linux Runtime 4.0" "installdir" "SteamLinuxRuntime_4" }`,
		filepath.Join(compatData, "config_info"):                      "11.0-100\n" + proton + "/files/share/fonts/\n" + proton + "/files/lib/\n",
	} {
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := SteamProtonCommand([]string{steamRoot}, compatData, "489830", `/games/Skyrim/Data/Tool.exe`)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"env", "STEAM_COMPAT_DATA_PATH=" + compatData, "STEAM_COMPAT_CLIENT_INSTALL_PATH=" + steamRoot,
		"SteamAppId=489830", "SteamGameId=489830",
		filepath.Join(runtime, "_v2-entry-point"), "--verb=waitforexitandrun", "--",
		filepath.Join(proton, "proton"), "waitforexitandrun", "/games/Skyrim/Data/Tool.exe",
	}
	if !slices.Equal(got, want) {
		t.Errorf("command:\n got  %q\n want %q", got, want)
	}

	if _, err := SteamProtonCommand([]string{steamRoot}, t.TempDir(), "489830", "x.exe"); err == nil {
		t.Error("ran in a prefix Steam never set up")
	}
}

func TestRunTool(t *testing.T) {
	tmp := t.TempDir()
	lib, err := library.New(filepath.Join(tmp, "lib"), nil)
	if err != nil {
		t.Fatal(err)
	}
	gamePath := filepath.Join(tmp, "Skyrim Special Edition")
	for _, f := range []string{"SkyrimSE.exe", "SkyrimSELauncher.exe", "Data/Skyrim.esm"} {
		mkfile(t, filepath.Join(gamePath, f))
	}
	game, err := lib.AddGame("Skyrim", gamePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.SetLaunchExecutable(game.ID, "SkyrimSE.exe"); err != nil {
		t.Fatal(err)
	}
	profileDir, _ := lib.ProfileDir(game.ID, game.ActiveProfile)
	mkfile(t, filepath.Join(profileDir, "mods", "tool", "Tools", "Thing", "Thing.exe"))
	if _, err := lib.UpdateProfile(game.ID, game.ActiveProfile, func(p *library.Profile) error {
		p.Mods = []library.Mod{{ID: "tool", Name: "Thing", Enabled: true}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	// The "tool" notes how it was started and writes its output into Data.
	report := filepath.Join(tmp, "report")
	exe := filepath.Join(gamePath, "Data", "Tools", "Thing", "Thing.exe")
	script := `basename "$1" >> ` + report + `; basename "$PWD" >> ` + report + `; mkdir -p ../../meshes && echo out > ../../meshes/made.nif`
	w := &Wrapper{Lib: lib, Installer: modinstall.NewInstaller(lib, nil, nil)}
	if code := w.Run([]string{"--game", game.ID, "--tool", "--", "sh", "-c", script, "sh", exe}); code != 0 {
		t.Fatalf("exit code %d", code)
	}
	if data, _ := os.ReadFile(report); string(data) != "Thing.exe\nThing\n" {
		t.Errorf("tool saw %q", data)
	}
	if _, err := os.Stat(filepath.Join(profileDir, "overwrite", "meshes", "made.nif")); err != nil {
		t.Errorf("the tool's output is not in overwrite: %v", err)
	}
	if _, err := os.Stat(filepath.Join(gamePath, "Data", "Tools")); !os.IsNotExist(err) {
		t.Error("the tool's folder is still in Data")
	}
}
