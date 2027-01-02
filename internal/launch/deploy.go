package launch

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"hermit/internal/creation"
	"hermit/internal/deploy"
	"hermit/internal/library"
	"hermit/internal/platform"
	"hermit/internal/redengine"
)

// deployFile keeps what deploying a game's mods changed for its session in
// its data directory: a deployed profile can have tens of thousands of links,
// more than launch.json should carry. It holds a creation.State, which is a
// deploy.State with what a Creation Engine game is given besides; for the
// games of other engines only the deploy.State is set.
const deployFile = "deploy.json"

// deployMods links the enabled mods of a profile into a game whose mods are
// deployed, and gives the game the profile's saves, if it keeps its own, and
// a Creation Engine game the profile's plugin list and INI files. It returns
// the command and environment to run: Wine loads the DLLs mods put beside
// the game's executable instead of its own, and a Creation Engine game
// starts with its script extender instead of its launcher once the game
// folder has one, unless the user picked the file the game starts from or a
// tool runs instead of the game.
func deployMods(game library.Game, profile library.Profile, profileDir, dataDir string, command, env []string, tool bool) ([]string, []string, error) {
	modding, ok := game.Modding()
	if !ok {
		return nil, nil, fmt.Errorf("Hermit does not know how to put mods into %s (%s)", game.Name, game.Executable)
	}
	var mods []string
	for _, m := range profile.Mods {
		if m.Enabled && !m.Separator {
			mods = append(mods, m.ID)
		}
	}
	// Left by a session that could not be finished.
	if err := undeployMods(game, dataDir); err != nil {
		return nil, nil, fmt.Errorf("removing the mods of the last session: %w", err)
	}
	var state creation.State
	var err error
	begin := func(s deploy.State) error { return writeDeployState(dataDir, creation.State{State: s}) }
	cg, isCreation := creation.Find(game.Executable)
	isCreation = isCreation && game.Engine == library.EngineCreation
	if isCreation {
		var prefix creation.Prefix
		if compatData := compatDataDir(game, command, env); compatData != "" {
			prefix = creation.PrefixFor(compatData, cg)
			// The profile chooses whether the game plays with its INI files
			// or the game's, and keeps its saves or not.
			if profile.GameINIs {
				prefix.MyGames = ""
			}
			if profile.ProfileSaves {
				prefix.Saves = creation.GameSavesDir(creation.MyGamesDir(compatData, cg))
			}
		}
		state, err = creation.Deploy(game.Path, profileDir, mods, prefix, begin)
	} else {
		var root string
		if root, err = modsRoot(game, env); err == nil {
			state.State, err = deploy.Deploy(root, profileDir, mods, modding.Target, begin)
		}
		if err == nil && profile.ProfileSaves {
			var saves string
			if saves, err = savesDir(game, command, env); err == nil {
				state.Saves, err = deploy.SwapSaves(profileDir, saves)
			}
			if err != nil {
				undeployState(game, modding, state)
				err = fmt.Errorf("giving the game the profile's own saves: %w", err)
			}
		}
	}
	if err != nil {
		// Nothing is left to undo, unless undoing it failed too.
		return nil, nil, errors.Join(err, undeployMods(game, dataDir))
	}
	if err := writeDeployState(dataDir, state); err != nil {
		undeployState(game, modding, state)
		return nil, nil, err
	}
	env = withNativeDLLs(env, game, state.Links)
	if !isCreation || game.LaunchExecutable != "" || tool {
		return command, env, nil
	}
	return withLoader(command, game.Path, cg), env, nil
}

// redmodCommand is the command that has REDmod deploy the mods of its own a
// REDengine game has, those of the profile and the user's, before command
// starts the game; nil when there are none. What REDmod made for a session
// before is then removed, for the game not to have scripts of mods gone.
func redmodCommand(game library.Game, profile library.Profile, profileDir string, command []string) ([]string, error) {
	var mods []string
	for _, m := range profile.Mods {
		if m.Enabled && !m.Separator {
			mods = append(mods, m.ID)
		}
	}
	names := redengine.REDmods(game.Path, deploy.Folders(profileDir, mods))
	if len(names) == 0 {
		return nil, os.RemoveAll(filepath.Join(profileDir, deploy.OverwriteDir, filepath.FromSlash(redengine.REDmodCache)))
	}
	tool := filepath.Join(game.Path, filepath.FromSlash(redengine.REDmodTool))
	if _, err := os.Stat(tool); err != nil {
		return nil, errors.New("the game has no REDmod, which the mods in its mods folder need; install the REDmod DLC from Steam")
	}
	if _, ok := portProtonExe(command); ok {
		return nil, errors.New("Hermit cannot run REDmod, which the mods in the game's mods folder need, through PortProton")
	}
	modding, _ := game.Modding()
	i := executableIndex(command, game.Path, append([]string{filepath.Base(game.Executable)}, modding.Launchers...)...)
	if i < 0 {
		return nil, errors.New("the command does not say how to run REDmod, which the mods in the game's mods folder need")
	}
	// Steam takes its reaper's process for the game: REDmod runs without it.
	start := 0
	for j := 0; j+1 < i; j++ {
		if appIDArg.MatchString(command[j]) && command[j+1] == "--" {
			start = j + 2
		}
	}
	out := append([]string(nil), command[start:i]...)
	return append(append(out, tool), redengine.DeployArgs(game.Path, names)...), nil
}

// withNativeDLLs has Wine load the DLLs linked beside the game's executable
// from there rather than its own builtin ones, as the loaders of mods need:
// Cyber Engine Tweaks comes as version.dll, RED4ext as winmm.dll.
func withNativeDLLs(env []string, game library.Game, links []string) []string {
	exeDir := filepath.Dir(filepath.FromSlash(game.Executable))
	for _, link := range links {
		name := filepath.Base(link)
		if strings.EqualFold(filepath.Dir(link), exeDir) && strings.EqualFold(filepath.Ext(name), ".dll") {
			env = withDLLOverride(env, strings.ToLower(strings.TrimSuffix(name, filepath.Ext(name))), "n,b")
		}
	}
	return env
}

// undeployMods finishes what deployMods started. deploy.json stays until
// that succeeds, so a later session tries again.
func undeployMods(game library.Game, dataDir string) error {
	data, err := os.ReadFile(filepath.Join(dataDir, deployFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var state creation.State
	if err := json.Unmarshal(data, &state); err != nil {
		return err
	}
	modding, ok := game.Modding()
	if !ok {
		return fmt.Errorf("Hermit does not know how to take the mods out of %s (%s)", game.Name, game.Executable)
	}
	if err := undeployState(game, modding, state); err != nil {
		return err
	}
	return os.Remove(filepath.Join(dataDir, deployFile))
}

func undeployState(game library.Game, modding library.Modding, state creation.State) error {
	var err error
	if game.Engine == library.EngineCreation {
		_, err = creation.Undeploy(game.Path, state)
	} else {
		root := state.Root
		if root == "" {
			root = game.Path
		}
		_, err = deploy.Undeploy(root, modding.Target, state.State)
		err = errors.Join(err, state.Saves.Restore())
	}
	return err
}

// modsRoot is where the mods of a session go, made if need be: the game's
// folder, or The Sims 4's Mods folder in the Wine prefix the session's
// environment names, Steam's or a launcher's, or the game's own.
func modsRoot(game library.Game, env []string) (string, error) {
	root, err := game.ModsRoot(envPrefix(env))
	if err != nil {
		return "", err
	}
	modding, _ := game.Modding()
	return root, os.MkdirAll(filepath.Join(root, modding.Target.Data), 0o755)
}

// envPrefix is the Wine prefix a session's environment names, Steam's or a
// launcher's, "" when it names none.
func envPrefix(env []string) string {
	for _, kv := range env {
		for _, key := range []string{"STEAM_COMPAT_DATA_PATH=", "WINEPREFIX="} {
			if v, ok := strings.CutPrefix(kv, key); ok && v != "" {
				return v
			}
		}
	}
	return ""
}

// savesDir is where a REDengine game keeps its saves, in the Wine prefix the
// session runs in: the one its environment names, PortProton's, or the one
// Steam keeps next to the game.
func savesDir(game library.Game, command, env []string) (string, error) {
	rg, ok := redengine.Find(game.Executable)
	if !ok || game.Engine != library.EngineRED {
		return "", fmt.Errorf("Hermit does not know where %s keeps its saves", game.Name)
	}
	prefix := envPrefix(env)
	if exe, ok := portProtonExe(command); ok && prefix == "" {
		prefix = platform.PortProtonPrefix(exe)
	} else if prefix == "" {
		prefix = creation.SteamCompatData(game.Path, game.SteamAppID)
	}
	if prefix == "" {
		return "", fmt.Errorf("Hermit did not find the Wine prefix %s runs in", game.Name)
	}
	return rg.SavesDir(prefix)
}

func writeDeployState(dataDir string, s creation.State) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	// Never half written: without it the mods could not be taken out.
	file := filepath.Join(dataDir, deployFile)
	if err := os.WriteFile(file+".new", data, 0o644); err != nil {
		return err
	}
	return os.Rename(file+".new", file)
}

// DeployedLinks are the files of mods a game's session under way, or one that
// did not finish, has in the folder the mods go into, relative to it, by
// their slash-separated paths in lower case. dataDir is the game's folder of
// the library.
func DeployedLinks(dataDir string) map[string]bool {
	links := map[string]bool{}
	data, err := os.ReadFile(filepath.Join(dataDir, deployFile))
	if err != nil {
		return links
	}
	var state deploy.State
	if json.Unmarshal(data, &state) != nil {
		return links
	}
	for _, rel := range state.Links {
		links[strings.ToLower(filepath.ToSlash(rel))] = true
	}
	return links
}

// compatDataDir finds the Proton prefix the game runs in: Steam says where
// in the environment, and for a game started some other way it is the one
// Steam keeps next to the game, unless PortProton, with prefixes of its
// own, runs it.
func compatDataDir(game library.Game, command, env []string) string {
	for _, kv := range env {
		if dir, ok := strings.CutPrefix(kv, "STEAM_COMPAT_DATA_PATH="); ok && dir != "" {
			return dir
		}
	}
	if _, ok := portProtonExe(command); ok {
		return ""
	}
	return creation.SteamCompatData(game.Path, game.SteamAppID)
}

// withLoader replaces the game's launcher in command with its script
// extender's loader when the game folder has one, from a mod or put there by
// hand.
func withLoader(command []string, gamePath string, g creation.Game) []string {
	entries, err := os.ReadDir(gamePath)
	if err != nil {
		return command
	}
	loader := ""
	for _, e := range entries {
		if strings.EqualFold(e.Name(), g.Loader) {
			loader = e.Name()
		}
	}
	if loader == "" {
		return command
	}
	return withExecutable(command, gamePath, filepath.Join(gamePath, loader), g.Launchers...)
}
