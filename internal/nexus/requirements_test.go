package nexus

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequirements(t *testing.T) {
	var batches []int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query     string `json:"query"`
			Variables struct {
				IDs []struct{ GameID, ModID int } `json:"ids"`
			} `json:"variables"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		if strings.Contains(req.Query, "game(domainName") {
			w.Write([]byte(`{"data":{"game":{"id":3333}}}`))
			return
		}
		batches = append(batches, len(req.Variables.IDs))
		if len(batches) > 1 {
			w.Write([]byte(`{"data":{"legacyMods":{"nodes":[]}}}`))
			return
		}
		w.Write([]byte(`{"data":{"legacyMods":{"nodes":[{"modId":1,"modRequirements":{"nexusRequirements":{"nodes":[
			{"modId":"12001","gameId":"3333","modName":"Audioware","url":"","notes":" Latest "},
			{"modId":"0","gameId":"0","modName":"A body","url":"https://www.nexusmods.com/cyberpunk2077/mods/4654?tab=files&amp;file_id=68835","notes":null},
			{"modId":"0","gameId":"0","modName":"A DLC","url":"https://www.cyberpunk.net/phantom-liberty","notes":""},
			{"modId":"5","gameId":"1704","modName":"Of another game","url":"","notes":""}]}}}]}}}`))
	}))
	defer srv.Close()

	mods := make([]int, 30)
	for i := range mods {
		mods[i] = i + 1
	}
	got, err := (&Client{BaseURL: srv.URL}).Requirements(context.Background(), "cyberpunk2077", mods)
	if err != nil {
		t.Fatal(err)
	}
	if len(batches) != 2 || batches[0] != 25 || batches[1] != 5 {
		t.Errorf("asked in batches of %v", batches)
	}
	if r := got[1]; len(r) != 2 || r[0] != (Requirement{ModID: 12001, Name: "Audioware", Notes: "Latest"}) || r[1].ModID != 4654 {
		t.Errorf("requirements %+v", r)
	}
	if r, ok := got[30]; !ok || len(r) != 0 {
		t.Errorf("a mod gone from Nexus Mods: %v, %v", r, ok)
	}
}

// The notes are ones authors wrote.
func TestOptional(t *testing.T) {
	for notes, optional := range map[string]bool{
		"":                                                  false,
		"Update to latest version if possible":              false,
		"OBLIGATORY":                                        false,
		"Required for some of the colors":                   false,
		"Required, the latest is recommended":               false,
		"Optional":                                          true,
		"[OPTIONAL] Recommended only if playing":            true,
		"Optional, for items delivering feature":            true,
		"Highly Recommended.":                               true,
		"Not Required but has some matching colors":         true,
		"NOT REQUIRED, but please support them":             true,
		"Not a hard requirement. Works without it as well.": true,
		"Pick one - If you are experiencing weird glitches": true,
		"Required only if you use the English version, not for the others": true,
	} {
		if got := (Requirement{Notes: notes}).Optional(); got != optional {
			t.Errorf("%q: optional %v", notes, got)
		}
	}
}

func TestParseModURL(t *testing.T) {
	for address, want := range map[string]int{
		"https://www.nexusmods.com/cyberpunk2077/mods/36701":                 36701,
		"https://www.nexusmods.com/games/cyberpunk2077/mods/36701?tab=files": 36701,
		"https://nexusmods.com/Cyberpunk2077/mods/5/":                        5,
		"https://www.nexusmods.com/cyberpunk2077/users/5":                    0,
		"https://example.com/cyberpunk2077/mods/5":                           0,
		"Mod-1-2.zip": 0,
		"":            0,
	} {
		game, id, ok := ParseModURL(address)
		if ok != (want > 0) || ok && (id != want || game != "cyberpunk2077") {
			t.Errorf("%q: %q %d %v", address, game, id, ok)
		}
	}
}
