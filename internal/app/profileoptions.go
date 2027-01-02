package app

import (
	"fmt"

	"hermit/internal/library"
)

// ProfileOptions are the choices a profile makes about what it shares with
// the game.
type ProfileOptions struct {
	// ProfileINIs is set when a Creation Engine game plays with the
	// profile's own INI files rather than its own.
	ProfileINIs bool `json:"profileInis"`
	// ProfileSaves is set when the profile keeps its saves.
	ProfileSaves bool `json:"profileSaves"`
}

// Options returns what a profile shares with the game.
func (s *ModListService) Options(gameID, profileID string) (ProfileOptions, error) {
	profile, err := s.lib.GetProfile(gameID, profileID)
	if err != nil {
		return ProfileOptions{}, err
	}
	profileDir, err := s.lib.ProfileDir(gameID, profileID)
	if err != nil {
		return ProfileOptions{}, err
	}
	return ProfileOptions{
		ProfileINIs:  !profile.GameINIs && hasINIs(profileDir),
		ProfileSaves: profile.ProfileSaves,
	}, nil
}

// SetProfileSaves has the profile keep its saves, or play with the game's.
func (s *ModListService) SetProfileSaves(gameID, profileID string, on bool) error {
	game, err := s.lib.GetGame(gameID)
	if err != nil {
		return err
	}
	if game.Engine != library.EngineCreation && game.Engine != library.EngineRED {
		return fmt.Errorf("Hermit does not know where %s keeps its saves", game.Name)
	}
	if err := notRunning(s.lib, gameID); err != nil {
		return err
	}
	_, err = s.lib.UpdateProfile(gameID, profileID, func(p *library.Profile) error {
		p.ProfileSaves = on
		return nil
	})
	return err
}
