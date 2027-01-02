package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"hermit/internal/creation"
	"hermit/internal/deploy"
	"hermit/internal/library"
	"hermit/internal/nexus"
	"hermit/internal/redengine"
)

// Mods from Nexus Mods say on their pages which others they need, and an
// archive says nothing of it, so a mod can be installed without them and do
// nothing, or break others. Hermit warns of those the profile lacks.

// MissingRequirement is a mod that one of the profile needs and that is not
// there, or is off.
type MissingRequirement struct {
	// ModID is its mod on Nexus Mods.
	ModID int    `json:"modId"`
	Name  string `json:"name"`
	// Notes are what the author of the mod in need says about it.
	Notes string `json:"notes"`
	// Certain is set when the mod's own files are made for it; otherwise
	// there is only the author's list, which some fill generously.
	Certain bool `json:"certain"`
	// Disabled is the mod of the profile that is the one needed but is off.
	Disabled string `json:"disabled"`
}

// requirementsFile keeps, in the game's folder of the library, what Nexus
// Mods said the mods need, for as long as requirementsAge.
const (
	requirementsFile = "requirements.json"
	requirementsAge  = 7 * 24 * time.Hour
)

type knownRequirements struct {
	Checked      time.Time           `json:"checked"`
	Requirements []nexus.Requirement `json:"requirements"`
}

// MissingRequirements lists what each enabled mod of a profile needs that
// the profile lacks, by the mod's id, leaving out what the user chose to
// ignore. Without a connection it goes by the mods' files and what Nexus
// Mods said before.
func (s *NexusService) MissingRequirements(ctx context.Context, gameID, profileID string) (map[string][]MissingRequirement, error) {
	game, err := s.lib.GetGame(gameID)
	if err != nil {
		return nil, err
	}
	modding, ok := game.Modding()
	if !ok || modding.Nexus == "" {
		return map[string][]MissingRequirement{}, nil
	}
	profile, err := s.lib.GetProfile(gameID, profileID)
	if err != nil {
		return nil, err
	}
	profileDir, err := s.lib.ProfileDir(gameID, profileID)
	if err != nil {
		return nil, err
	}

	pages := map[string]int{} // the mods' own on Nexus Mods
	var ask []int
	for _, m := range profile.Mods {
		if domain, id, ok := nexus.ParseModURL(m.Source.URL); ok && strings.EqualFold(domain, modding.Nexus) {
			pages[m.ID] = id
			if m.Enabled && !slices.Contains(ask, id) {
				ask = append(ask, id)
			}
		}
	}
	listed := s.requirements(ctx, gameID, modding.Nexus, ask)
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	have := installed{game: game, profileDir: profileDir, mods: profile.Mods, pages: pages}
	if game.Engine == library.EngineRED {
		have.frameworks = redengine.Frameworks
		have.readFiles()
	}
	missing := map[string][]MissingRequirement{}
	for _, m := range profile.Mods {
		if !m.Enabled || m.Separator {
			continue
		}
		need := func(r MissingRequirement) {
			if r.ModID == pages[m.ID] || slices.Contains(m.IgnoredRequirements, r.ModID) || have.has(r.ModID, r.Name) ||
				slices.ContainsFunc(missing[m.ID], func(o MissingRequirement) bool { return o.ModID == r.ModID }) {
				return
			}
			r.Disabled = have.disabled(r.ModID)
			missing[m.ID] = append(missing[m.ID], r)
		}
		for _, f := range have.frameworks {
			if slices.ContainsFunc(have.files[m.ID], f.Reads) {
				need(MissingRequirement{ModID: f.Nexus, Name: f.Name, Certain: true})
			}
		}
		for _, r := range listed[pages[m.ID]] {
			if !r.Optional() {
				need(MissingRequirement{ModID: r.ModID, Name: r.Name, Notes: r.Notes})
			}
		}
	}
	return missing, nil
}

// IgnoreRequirements has Hermit no longer warn that a mod lacks the mods
// given, on Nexus Mods; with none it warns of all of them again.
func (s *NexusService) IgnoreRequirements(gameID, profileID, modID string, requirements []int) (library.Profile, error) {
	return s.lib.UpdateProfile(gameID, profileID, func(p *library.Profile) error {
		i := slices.IndexFunc(p.Mods, func(m library.Mod) bool { return m.ID == modID })
		if i < 0 {
			return fmt.Errorf("mod %q: %w", modID, library.ErrNotFound)
		}
		if len(requirements) == 0 {
			p.Mods[i].IgnoredRequirements = nil
			return nil
		}
		ignored := append(slices.Clone(p.Mods[i].IgnoredRequirements), requirements...)
		slices.Sort(ignored)
		p.Mods[i].IgnoredRequirements = slices.Compact(ignored)
		return nil
	})
}

// requirements returns what Nexus Mods lists the mods as needing, asking it
// about those it has not been asked about lately.
func (s *NexusService) requirements(ctx context.Context, gameID, domain string, mods []int) map[int][]nexus.Requirement {
	s.mu.Lock()
	defer s.mu.Unlock()

	known := map[int]knownRequirements{}
	dataDir, err := s.lib.GameDataDir(gameID)
	if err != nil {
		return nil
	}
	file := filepath.Join(dataDir, requirementsFile)
	if data, err := os.ReadFile(file); err == nil {
		if err := json.Unmarshal(data, &known); err != nil {
			known = map[int]knownRequirements{}
		}
	}
	var ask []int
	for _, id := range mods {
		if age := time.Since(known[id].Checked); age < 0 || age > requirementsAge {
			ask = append(ask, id)
		}
	}
	if len(ask) > 0 {
		found, err := s.client.Requirements(ctx, domain, ask)
		if err != nil && !errors.Is(err, context.Canceled) {
			log.Printf("asking Nexus Mods what mods need: %v", err)
		}
		for id, r := range found {
			known[id] = knownRequirements{Checked: time.Now(), Requirements: r}
		}
		if len(found) > 0 {
			if data, err := json.Marshal(known); err == nil {
				if err := os.WriteFile(file, data, 0o644); err != nil {
					log.Printf("keeping what mods need: %v", err)
				}
			}
		}
	}
	out := map[int][]nexus.Requirement{}
	for _, id := range mods {
		out[id] = known[id].Requirements
	}
	return out
}

// installed tells which of the mods others need a profile has.
type installed struct {
	game       library.Game
	profileDir string
	mods       []library.Mod
	// pages are the mods' own on Nexus Mods, of those that came from there.
	pages map[string]int
	// frameworks are the game's, known by their files however they were
	// installed, and files those of the enabled mods, slash-separated from
	// the game folder in lower case; only for a game with frameworks.
	frameworks []redengine.Framework
	files      map[string][]string
}

func (in *installed) readFiles() {
	in.files = map[string][]string{}
	for _, m := range in.mods {
		if !m.Enabled || m.Separator {
			continue
		}
		dir := filepath.Join(in.profileDir, deploy.ModsDir, m.ID)
		filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				if rel, err := filepath.Rel(dir, p); err == nil {
					in.files[m.ID] = append(in.files[m.ID], strings.ToLower(filepath.ToSlash(rel)))
				}
			}
			return nil
		})
	}
}

// has reports whether a mod, by its number and name on Nexus Mods, is
// there and on.
func (in *installed) has(id int, name string) bool {
	for _, f := range in.frameworks {
		if f.Nexus == id {
			for _, files := range in.files {
				if slices.Contains(files, f.File) {
					return true
				}
			}
			return inFolder(in.game.Path, f.File)
		}
	}
	// The script extenders are installed by hand as often as not.
	if in.game.Engine == library.EngineCreation && strings.Contains(strings.ToLower(name), "script extender") {
		if cg, ok := creation.Find(in.game.Executable); ok && cg.Loader != "" && inFolder(in.game.Path, strings.ToLower(cg.Loader)) {
			return true
		}
	}
	wanted := plainName(name)
	for _, m := range in.mods {
		if !m.Enabled || m.Separator {
			continue
		}
		if page, ok := in.pages[m.ID]; ok {
			if page == id {
				return true
			}
			continue
		}
		// A mod from elsewhere is known only by its name.
		if len(wanted) >= 4 && strings.Contains(plainName(m.Name), wanted) {
			return true
		}
	}
	return false
}

// disabled is the mod of the profile that is off and is the one on Nexus
// Mods, "" when there is none.
func (in *installed) disabled(id int) string {
	for _, m := range in.mods {
		if page, ok := in.pages[m.ID]; ok && page == id && !m.Enabled {
			return m.ID
		}
	}
	return ""
}

var notPlain = regexp.MustCompile(`[^\p{L}\p{N}]+`)

// plainName is a name without what different archives of a mod write
// differently.
func plainName(name string) string { return notPlain.ReplaceAllString(strings.ToLower(name), "") }

// inFolder reports whether dir has the file, slash-separated, in any letter
// case. A link is not one installed there: while the game runs, those of the
// session's mods are in its folder.
func inFolder(dir, file string) bool {
	for _, part := range strings.Split(file, "/") {
		name, err := deploy.FindFold(dir, part)
		if err != nil || name == "" {
			return false
		}
		dir = filepath.Join(dir, name)
	}
	info, err := os.Lstat(dir)
	return err == nil && info.Mode().IsRegular()
}
