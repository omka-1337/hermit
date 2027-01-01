package launch

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"hermit/internal/library"
	"hermit/internal/modinstall"
	"hermit/internal/platform"
	"hermit/internal/redengine"
)

// Wrapper runs a game command (Steam's %command%) with the active profile of
// the game linked in.
type Wrapper struct {
	Lib       *library.Library
	Installer *modinstall.Installer
	// Notify shows a desktop notification; failures to set up mods are
	// reported through it because Steam hides the wrapper's output.
	Notify func(summary, body string)
}

var appIDArg = regexp.MustCompile(`^AppId=(\d+)$`)

// Run parses "[--game <id>] [--tool] -- <command...>", runs the command and
// returns its exit code. Mod setup problems never prevent the game from
// starting: the game is then launched without mods. --tool runs a modding
// tool rather than the game, with the profile in place all the same.
func (w *Wrapper) Run(args []string) int {
	gameID, tool, command, err := parseArgs(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}

	logOut := io.Writer(os.Stderr)
	// Inside the AppImage, give the game the environment Steam provided, not
	// the one AppRun prepared for Hermit's bundled GTK and WebKit.
	plan, setupErr := w.Prepare(gameID, command, platform.OriginalEnv(), os.Getpid(), &logOut, tool)
	logger := log.New(logOut, "[hermit] ", log.LstdFlags)
	switch {
	case setupErr != nil:
		logger.Printf("launching without mods: %v", setupErr)
		if w.Notify != nil {
			w.Notify("Mods were not loaded", setupErr.Error())
		}
	case !plan.Modded:
		logger.Printf("profile has no active BepInEx, launching without mods")
	default:
		logger.Printf("launching with profile %s: %q", plan.ProfileID, plan.Command)
	}

	dir := platform.OriginalWorkingDir()
	if tool {
		// Tools look for their own files next to themselves.
		dir = filepath.Dir(command[len(command)-1])
	}
	if setupErr == nil && plan.REDmod != nil {
		logger.Printf("deploying REDmod mods: %q", plan.REDmod)
		if code := runCommand(plan.REDmod, plan.Env, dir, logger); code == 0 {
			plan.Command = append(slices.Clone(plan.Command), redengine.ModdedFlag)
		} else {
			w.warn(logger, "REDmod mods were not loaded", fmt.Errorf("REDmod could not deploy them (exit code %d)", code))
		}
	} else if setupErr == nil && plan.REDmodErr != nil {
		w.warn(logger, "REDmod mods were not loaded", plan.REDmodErr)
	}
	code := runCommand(plan.Command, plan.Env, dir, logger)
	if plan.GameID != "" {
		if err := w.Cleanup(plan.GameID); err != nil {
			logger.Printf("cleanup: %v", err)
		}
	}
	return code
}

// warn tells the user of mods left out of a game that starts all the same.
func (w *Wrapper) warn(logger *log.Logger, summary string, err error) {
	logger.Printf("%s: %v", summary, err)
	if w.Notify != nil {
		w.Notify(summary, err.Error())
	}
}

func parseArgs(args []string) (gameID string, tool bool, command []string, err error) {
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--game":
			if i+1 >= len(args) {
				return "", false, nil, errors.New("--game needs a value")
			}
			gameID = args[i+1]
			i++
		case "--tool":
			tool = true
		case "--":
			command = args[i+1:]
			if len(command) == 0 {
				return "", false, nil, errors.New("no command after --")
			}
			return gameID, tool, command, nil
		default:
			return "", false, nil, fmt.Errorf("unexpected argument %q", args[i])
		}
	}
	return "", false, nil, errors.New(`usage: run [--game <id>] [--tool] -- <command...> (in Steam: run -- %command%)`)
}

// Plan is how a game should be started. Prepare fills it in fully only when
// mods can be loaded; on error the original command and environment are
// returned unchanged, so the game still starts.
type Plan struct {
	Command []string
	Env     []string
	// Modded is false when the profile has no active BepInEx.
	Modded bool
	// GameID and ProfileID are empty when the game could not be resolved;
	// GameID is what Cleanup needs to finish the session.
	GameID    string
	ProfileID string
	// REDmod is run before Command, which then gets redengine.ModdedFlag,
	// for a game with REDmod mods; REDmodErr says why it cannot be.
	REDmod    []string
	REDmodErr error
}

// nativeLaunchers are scripts that BepInEx packs for native Linux games ship in
// the profile root, in the order r2modman tries them. They take Steam's
// %command%, find the game executable in it and load BepInEx from their own
// directory, so nothing needs to be linked into the game folder.
var nativeLaunchers = []string{"run_bepinex.sh", "start_game_bepinex.sh"}

// Prepare links the active profile of a game and returns how to launch it.
// The session is owned by pid: it is the process expected to run the game, so
// that a leftover session can be told from a running one. Whoever calls
// Prepare must call Cleanup once the game has exited. A tool, a program
// modding the game rather than the game, is run as it is given, never
// replaced by the file the game starts from.
func (w *Wrapper) Prepare(gameID string, command, env []string, pid int, logOut *io.Writer, tool bool) (Plan, error) {
	plan := Plan{Command: command, Env: env}
	if w.Lib == nil || w.Installer == nil {
		return plan, errors.New("mod manager data could not be opened")
	}
	game, err := w.findGame(gameID, plan.Command)
	if err != nil {
		return plan, err
	}
	plan.GameID = game.ID
	dataDir, err := w.Lib.GameDataDir(game.ID)
	if err != nil {
		return plan, err
	}
	if logOut != nil {
		if f, err := os.Create(filepath.Join(dataDir, "launch.log")); err == nil {
			*logOut = io.MultiWriter(os.Stderr, f)
		}
	}
	if game.Runtime != library.RuntimeProton && game.Runtime != library.RuntimeNative {
		return plan, fmt.Errorf("%s: could not tell whether the game runs natively or through Proton", game.Name)
	}

	prev, err := ReadSession(dataDir)
	if err != nil {
		return plan, err
	}
	if prev.Running() {
		return plan, fmt.Errorf("%s is already running (pid %d)", game.Name, prev.PID)
	}
	if prev != nil {
		// Left over from a session that did not exit cleanly.
		Unlink(game.Path, prev.Links, prev.linkRoot(w.Lib.Root()))
	}

	profile, err := w.Installer.Refresh(game.ID, game.ActiveProfile)
	if err != nil {
		return plan, err
	}
	profileDir, err := w.Lib.ProfileDir(game.ID, profile.ID)
	if err != nil {
		return plan, err
	}

	session := Session{ProfileID: profile.ID, PID: pid, StartedAt: time.Now(), Links: []string{}, ProfileDir: profileDir}
	if tool {
		session.Tool = strings.TrimSuffix(filepath.Base(command[len(command)-1]), filepath.Ext(command[len(command)-1]))
	}
	modded := false
	switch {
	case game.Engine.Deployed():
		if command, env, err = deployMods(game, profile, profileDir, dataDir, command, env, tool); err != nil {
			return plan, err
		}
		session.Deployed, modded = true, true
		if game.Engine == library.EngineRED && !tool {
			plan.REDmod, plan.REDmodErr = redmodCommand(game, profile, profileDir, command)
		}
	case game.Runtime == library.RuntimeNative:
		launcher, err := nativeLauncher(profileDir)
		if err != nil {
			return plan, err
		}
		if launcher != "" {
			command = append([]string{launcher}, command...)
			modded = true
		}
	default:
		session.Links, err = LinkProfile(game.Path, profileDir, profileDir)
		if err != nil {
			return plan, err
		}
		if len(session.Links) > 0 {
			env = withDLLOverride(env, "winhttp", "n,b")
			modded = true
			// PortProton ignores the environment for this and reads its own
			// settings file instead.
			if exe, ok := portProtonExe(command); ok {
				settings := PortProtonSettings(exe)
				if added, err := addPPDBOverride(settings, "winhttp", "n,b"); err != nil {
					Unlink(game.Path, session.Links, profileDir)
					return plan, fmt.Errorf("adding the winhttp override to PortProton's settings: %w", err)
				} else if added {
					session.PPDB = settings
				}
			}
		}
	}
	if game.Runtime == library.RuntimeProton && game.LaunchExecutable != "" && !tool {
		exe := filepath.Join(game.Path, filepath.FromSlash(game.LaunchExecutable))
		// Steam may start the game from a launcher of its own, as
		// Cyberpunk 2077's REDprelauncher.
		names := []string{filepath.Base(game.Executable)}
		if modding, ok := game.Modding(); ok {
			names = append(names, modding.Launchers...)
		}
		command = withExecutable(command, game.Path, exe, names...)
	}
	session.Modded = modded
	if err := writeSession(dataDir, session); err != nil {
		Unlink(game.Path, session.Links, profileDir)
		if session.Deployed {
			undeployMods(game, dataDir)
		}
		if session.PPDB != "" {
			removePPDBOverride(session.PPDB, "winhttp", "n,b")
		}
		return plan, err
	}

	plan.Command, plan.Env, plan.Modded, plan.ProfileID = command, env, modded, profile.ID
	return plan, nil
}

// Cleanup finishes the session Prepare started: it writes the report of the
// game session and removes the links from the game folder. It is safe to call
// when there is no session, and from a different process than Prepare.
func (w *Wrapper) Cleanup(gameID string) error {
	if w.Lib == nil {
		return errors.New("mod manager data could not be opened")
	}
	game, err := w.Lib.GetGame(gameID)
	if err != nil {
		return err
	}
	dataDir, err := w.Lib.GameDataDir(game.ID)
	if err != nil {
		return err
	}
	session, err := ReadSession(dataDir)
	if err != nil || session == nil {
		return err
	}

	var reportErr error
	if session.Deployed {
		// The session stays while the mods are not out of the game folder,
		// so they are not forgotten there.
		if err := undeployMods(game, dataDir); err != nil {
			return fmt.Errorf("removing the mods from the game folder: %w", err)
		}
	} else if session.Modded {
		profileDir, err := w.Lib.ProfileDir(game.ID, session.ProfileID)
		if err != nil {
			return err
		}
		profile, err := w.Lib.GetProfile(game.ID, session.ProfileID)
		if err != nil {
			return err
		}
		reportErr = SaveReport(dataDir, BuildReport(profileDir, *session, profile.Mods))
	}
	var ppdbErr error
	if session.PPDB != "" {
		ppdbErr = removePPDBOverride(session.PPDB, "winhttp", "n,b")
	}
	return errors.Join(reportErr, ppdbErr, Unlink(game.Path, session.Links, session.linkRoot(w.Lib.Root())), os.Remove(sessionPath(dataDir)))
}

// nativeLauncher returns the BepInEx launcher script of a profile, made
// executable, or "" when the profile has no active loader.
func nativeLauncher(profileDir string) (string, error) {
	if _, err := os.Stat(filepath.Join(profileDir, "BepInEx", "core")); err != nil {
		return "", nil
	}
	for _, name := range nativeLaunchers {
		script := filepath.Join(profileDir, name)
		fi, err := os.Stat(script)
		if err != nil {
			continue
		}
		// Archives usually lose the executable bit.
		if fi.Mode()&0o111 != 0o111 {
			if err := os.Chmod(script, fi.Mode()|0o755); err != nil {
				return "", err
			}
		}
		return script, nil
	}
	return "", errors.New("the installed BepInEx pack has no Linux launcher (run_bepinex.sh or start_game_bepinex.sh); this game may only support BepInEx through Proton")
}

// findGame resolves the game from --game, Steam's SteamAppId variable, or the
// AppId=<n> argument Steam passes to its reaper process.
func (w *Wrapper) findGame(gameID string, command []string) (library.Game, error) {
	if gameID != "" {
		return w.Lib.GetGame(gameID)
	}
	appID := os.Getenv("SteamAppId")
	if appID == "" {
		for _, arg := range command {
			if m := appIDArg.FindStringSubmatch(arg); m != nil {
				appID = m[1]
				break
			}
		}
	}
	if appID == "" {
		return library.Game{}, errors.New("cannot tell which game is launched; pass --game <id>")
	}
	return w.Lib.FindGameBySteamAppID(appID)
}

// withExecutable starts exe in place of the game file in command, the file
// Steam or PortProton runs: the first argument that is an .exe in the game
// folder, or one of names wherever it is, for a game folder Steam reaches by
// another path.
func withExecutable(command []string, gamePath, exe string, names ...string) []string {
	i := executableIndex(command, gamePath, names...)
	if i < 0 {
		return command
	}
	out := append([]string(nil), command...)
	out[i] = exe
	return out
}

// executableIndex is where the game file withExecutable replaces is in
// command, -1 when it is not there.
func executableIndex(command []string, gamePath string, names ...string) int {
	inGame := filepath.Clean(gamePath) + string(filepath.Separator)
	return slices.IndexFunc(command, func(arg string) bool {
		base := filepath.Base(arg)
		named := slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(n, base) })
		return named || (strings.HasPrefix(arg, inGame) && strings.EqualFold(filepath.Ext(arg), ".exe"))
	})
}

// withDLLOverride adds a Wine DLL override unless the DLL is already configured.
func withDLLOverride(env []string, dll, mode string) []string {
	const key = "WINEDLLOVERRIDES="
	for i, kv := range env {
		value, ok := strings.CutPrefix(kv, key)
		if !ok {
			continue
		}
		for _, entry := range strings.Split(value, ";") {
			names, _, _ := strings.Cut(entry, "=")
			for _, name := range strings.Split(names, ",") {
				if strings.EqualFold(strings.TrimSpace(name), dll) {
					return env
				}
			}
		}
		if value != "" {
			value += ";"
		}
		out := append([]string(nil), env...)
		out[i] = key + value + dll + "=" + mode
		return out
	}
	return append(env, key+dll+"="+mode)
}

func runCommand(command, env []string, dir string, logger *log.Logger) int {
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Env = env
	cmd.Dir = dir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		logger.Printf("start %s: %v", command[0], err)
		return 127
	}

	// Forward termination signals so stopping the game from Steam works, while
	// the wrapper stays alive to clean up.
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	done := make(chan struct{})
	go func() {
		for {
			select {
			case s := <-sigs:
				_ = cmd.Process.Signal(s)
			case <-done:
				return
			}
		}
	}()

	err := cmd.Wait()
	signal.Stop(sigs)
	close(done)
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &exitErr):
		return exitErr.ExitCode()
	default:
		logger.Printf("wait: %v", err)
		return 1
	}
}
