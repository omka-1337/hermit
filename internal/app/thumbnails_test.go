package app

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"hermit/internal/library"
	"hermit/internal/thunderstore"
)

func TestThumbnails(t *testing.T) {
	var asked [][]int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Query     string
			Variables struct {
				IDs []struct{ GameID, ModID int }
			}
		}
		json.NewDecoder(r.Body).Decode(&q)
		if strings.Contains(q.Query, "game(domainName") {
			w.Write([]byte(`{"data":{"game":{"id":3333}}}`))
			return
		}
		var ids []int
		var nodes []string
		for _, id := range q.Variables.IDs {
			ids = append(ids, id.ModID)
			switch id.ModID {
			case 2: // one without a picture
				nodes = append(nodes, `{"modId":2,"thumbnailUrl":null}`)
			case 3: // one removed from Nexus Mods
			default:
				nodes = append(nodes, fmt.Sprintf(`{"modId":%d,"thumbnailUrl":"https://example.com/%d.png"}`, id.ModID, id.ModID))
			}
		}
		asked = append(asked, ids)
		w.Write([]byte(`{"data":{"legacyMods":{"nodes":[` + strings.Join(nodes, ",") + `]}}}`))
	}))
	defer srv.Close()

	tmp := t.TempDir()
	lib, err := library.New(filepath.Join(tmp, "lib"), nil)
	if err != nil {
		t.Fatal(err)
	}
	gamePath := filepath.Join(tmp, "Cyberpunk 2077")
	writeFiles(t, gamePath, map[string]string{"bin/x64/Cyberpunk2077.exe": ""})
	game, err := lib.AddGame("Cyberpunk 2077", gamePath)
	if err != nil {
		t.Fatal(err)
	}
	mod := func(id, page string) library.Mod {
		return library.Mod{ID: id, Name: id, Source: library.ModSource{Type: library.SourceNexus, URL: "https://www.nexusmods.com/" + page}}
	}
	set := func(mods ...library.Mod) {
		t.Helper()
		if _, err := lib.UpdateProfile(game.ID, game.ActiveProfile, func(p *library.Profile) error {
			p.Mods = mods
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	s := NewNexusService(lib, "test")
	s.client.BaseURL = srv.URL
	check := func(when string, want map[string]string) {
		t.Helper()
		got, err := s.Thumbnails(context.Background(), game.ID, game.ActiveProfile)
		if err != nil || !maps.Equal(got, want) {
			t.Errorf("%s: %v %v, want %v", when, got, err, want)
		}
	}

	mods := []library.Mod{
		mod("one", "cyberpunk2077/mods/1"), mod("one-again", "cyberpunk2077/mods/1"),
		mod("plain", "cyberpunk2077/mods/2"), mod("gone", "cyberpunk2077/mods/3"),
		mod("other-game", "skyrim/mods/4"),
		{ID: "local", Name: "local", Source: library.ModSource{Type: library.SourceLocal, URL: "local.zip"}},
	}
	want := map[string]string{"one": "https://example.com/1.png", "one-again": "https://example.com/1.png"}
	set(mods...)
	check("at first", want)
	check("again", want)
	if len(asked) != 1 || len(asked[0]) != 3 {
		t.Errorf("asked about %v, want the three mods once", asked)
	}

	// More mods than the API answers about at once.
	for i := 100; i < 220; i++ {
		id := fmt.Sprint("m", i)
		mods = append(mods, mod(id, fmt.Sprint("cyberpunk2077/mods/", i)))
		want[id] = fmt.Sprintf("https://example.com/%d.png", i)
	}
	set(mods...)
	check("many", want)
	for _, ids := range asked {
		if len(ids) > 80 {
			t.Errorf("asked about %d mods at once", len(ids))
		}
	}

	// What is known shows without a connection.
	srv.Close()
	set(append(mods, mod("new", "cyberpunk2077/mods/5"))...)
	check("offline", want)
}

func TestThunderstoreIcon(t *testing.T) {
	if got := thunderstoreIcon(thunderstore.PackageRef{Namespace: "A", Name: "B", Version: "1.0.0"}); got != "https://gcdn.thunderstore.io/live/repository/icons/A-B-1.0.0.png" {
		t.Error(got)
	}
	if got := thunderstoreIcon(thunderstore.PackageRef{Namespace: "A", Name: "B"}); got != "" {
		t.Errorf("without a version: %q", got)
	}
}
