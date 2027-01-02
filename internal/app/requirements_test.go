package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hermit/internal/library"
)

func TestMissingRequirements(t *testing.T) {
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		body := make([]byte, r.ContentLength)
		r.Body.Read(body)
		if strings.Contains(string(body), "game(domainName") {
			w.Write([]byte(`{"data":{"game":{"id":3333}}}`))
			return
		}
		w.Write([]byte(`{"data":{"legacyMods":{"nodes":[{"modId":36701,"modRequirements":{"nexusRequirements":{"nodes":[
			{"modId":"12001","gameId":"3333","modName":"Audioware","url":"","notes":"Latest"},
			{"modId":"107","gameId":"3333","modName":"Cyber Engine Tweaks","url":"","notes":""},
			{"modId":"7780","gameId":"3333","modName":"Codeware","url":"","notes":""},
			{"modId":"50","gameId":"3333","modName":"Some Body","url":"","notes":""},
			{"modId":"51","gameId":"3333","modName":"Hand-Made Pack","url":"","notes":""},
			{"modId":"35785","gameId":"3333","modName":"Enter Blackwall","url":"","notes":"NOT REQUIRED, but support them"}]}}}]}}}`))
	}))
	defer srv.Close()

	tmp := t.TempDir()
	lib, err := library.New(filepath.Join(tmp, "lib"), nil)
	if err != nil {
		t.Fatal(err)
	}
	gamePath := filepath.Join(tmp, "Cyberpunk 2077")
	writeFiles(t, gamePath, map[string]string{
		"bin/x64/Cyberpunk2077.exe": "",
		// Put into the game by hand.
		"red4ext/plugins/Codeware/Codeware.dll": "",
	})
	game, err := lib.AddGame("Cyberpunk 2077", gamePath)
	if err != nil {
		t.Fatal(err)
	}
	profile := game.ActiveProfile
	dir, err := lib.ProfileDir(game.ID, profile)
	if err != nil {
		t.Fatal(err)
	}
	writeFiles(t, filepath.Join(dir, "mods"), map[string]string{
		"capricorn/r6/audioware/Capricorn/voices.yaml":     "",
		"capricorn/r6/input/Capricorn.xml":                 "",
		"capricorn/bin/x64/plugins/cyber_engine_tweaks/a":  "",
		"cet/bin/x64/plugins/cyber_engine_tweaks.asi":      "",
		"body/archive/pc/mod/body.archive":                 "",
		"pack/archive/pc/mod/pack.archive":                 "",
		"off/r6/scripts/off.reds":                          "",
		"local/r6/scripts/Local/local.reds":                "",
		"local/r6/scripts/Local/Input/not-input-loader.md": "",
	})
	// A session under way, with Audioware in it.
	if err := os.MkdirAll(filepath.Join(gamePath, "red4ext/plugins/audioware"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(filepath.Join(dir, "mods/cet/bin/x64/plugins/cyber_engine_tweaks.asi"), filepath.Join(gamePath, "red4ext/plugins/audioware/Audioware.dll")); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, filepath.Join(tmp, "lib", "games", game.ID), map[string]string{
		"deploy.json": `{"links":["red4ext/plugins/audioware/Audioware.dll"]}`,
	})
	page := func(id string) library.ModSource {
		return library.ModSource{Type: library.SourceNexus, URL: "https://www.nexusmods.com/cyberpunk2077/mods/" + id}
	}
	if _, err := lib.UpdateProfile(game.ID, profile, func(p *library.Profile) error {
		p.Mods = []library.Mod{
			{ID: "capricorn", Name: "Project Capricorn", Enabled: true, Source: page("36701")},
			{ID: "cet", Name: "CET", Enabled: true, Source: library.ModSource{Type: library.SourceLocal, URL: "cet.zip"}},
			{ID: "body", Name: "Some Body", Source: page("50")},
			{ID: "pack", Name: "hand_made_pack_v2", Enabled: true, Source: library.ModSource{Type: library.SourceLocal}},
			{ID: "off", Name: "Off", Source: page("60")},
			{ID: "local", Name: "Local scripts", Enabled: true, Source: library.ModSource{Type: library.SourceLocal}},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	s := NewNexusService(lib, "test")
	s.client.BaseURL = srv.URL
	missing := func() map[string]string {
		t.Helper()
		found, err := s.MissingRequirements(context.Background(), game.ID, profile)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		for mod, rs := range found {
			for _, r := range rs {
				got[mod] += r.Name
				if r.Certain {
					got[mod] += "!"
				}
				if r.Disabled != "" {
					got[mod] += "(" + r.Disabled + ")"
				}
				got[mod] += " "
			}
		}
		return got
	}
	check := func(when string, want map[string]string) {
		t.Helper()
		got := missing()
		for mod := range want {
			if got[mod] != want[mod] {
				t.Errorf("%s: %s lacks %q, want %q", when, mod, got[mod], want[mod])
			}
		}
		if len(got) != len(want) {
			t.Errorf("%s: %v", when, got)
		}
	}
	check("at first", map[string]string{"capricorn": "Input Loader! Audioware! Some Body(body) ", "local": "redscript! "})

	before := asked
	if _, err := s.IgnoreRequirements(game.ID, profile, "capricorn", []int{50, 4575}); err != nil {
		t.Fatal(err)
	}
	check("with two ignored", map[string]string{"capricorn": "Audioware! ", "local": "redscript! "})
	if asked != before {
		t.Error("Nexus Mods was asked again about the same mods")
	}
	if _, err := s.IgnoreRequirements(game.ID, profile, "capricorn", nil); err != nil {
		t.Fatal(err)
	}
	check("with none ignored", map[string]string{"capricorn": "Input Loader! Audioware! Some Body(body) ", "local": "redscript! "})

	// Another mod, while Nexus Mods does not answer.
	srv.Close()
	if _, err := lib.UpdateProfile(game.ID, profile, func(p *library.Profile) error {
		p.Mods[4].Enabled = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	check("offline", map[string]string{"capricorn": "Input Loader! Audioware! Some Body(body) ", "local": "redscript! ", "off": "redscript! "})
}
