package redengine

import (
	"bytes"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"hermit/internal/deploy"
)

// REDmod is CD Projekt Red's own modding tool, which comes with the game. Its
// mods are folders of mods in the game folder, each with an info.json. The
// game reads them once the tool has deployed them, into r6/cache/modded, and
// only when started with ModdedFlag.
const (
	modsDir  = "mods"
	infoFile = "info.json"
	// REDmodTool is the tool, slash-separated from the game folder.
	REDmodTool = "tools/redmod/bin/redMod.exe"
	// REDmodCache is where the tool puts what it makes of the mods.
	REDmodCache = "r6/cache/modded"
	ModdedFlag  = "-modded"
)

// infoName is the name the info.json in dir gives a REDmod mod.
func infoName(dir string) string {
	name, _ := deploy.FindFold(dir, infoFile)
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return ""
	}
	var info struct {
		Name string `json:"name"`
	}
	json.Unmarshal(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), &info)
	return info.Name
}

// REDmods are the folders of the REDmod mods in the game at gamePath, the
// one to win over the others first: those of the profile's mods, whose
// folders are modFolders from lowest to highest priority, then those the
// user keeps in the game folder.
func REDmods(gamePath string, modFolders []string) []string {
	inGame := redmodsIn(gamePath)
	var names []string
	add := func(name string) {
		same := func(n string) bool { return strings.EqualFold(n, name) }
		if i := slices.IndexFunc(inGame, same); i >= 0 && !slices.ContainsFunc(names, same) {
			names = append(names, inGame[i])
		}
	}
	for _, folder := range slices.Backward(modFolders) {
		for _, name := range redmodsIn(folder) {
			add(name)
		}
	}
	for _, name := range inGame {
		add(name)
	}
	return names
}

func redmodsIn(dir string) []string {
	mods, _ := deploy.FindFold(dir, modsDir)
	if mods == "" {
		return nil
	}
	entries, _ := os.ReadDir(filepath.Join(dir, mods))
	var names []string
	for _, e := range entries {
		if info, _ := deploy.FindFold(filepath.Join(dir, mods, e.Name()), infoFile); info != "" {
			names = append(names, e.Name())
		}
	}
	return names
}

// DeployArgs are the arguments REDmodTool deploys mods with in the game at
// gamePath, which Wine has on its Z: drive.
func DeployArgs(gamePath string, mods []string) []string {
	args := []string{"deploy", "-root=Z:" + path.Clean(filepath.ToSlash(gamePath))}
	for _, m := range mods {
		args = append(args, "-mod="+m)
	}
	return args
}
