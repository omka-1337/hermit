package redengine

import (
	"path"
	"strings"
)

// Framework is a mod other mods are made for: it reads files of theirs the
// game itself knows nothing of, which do nothing without it, or worse: one
// script that does not compile for want of it keeps the scripts of every
// mod from loading.
type Framework struct {
	Name string
	// Nexus is its mod on Nexus Mods.
	Nexus int
	// File is the file it cannot do without, in lower case as all here.
	File string
	// folder and exts are where the files it reads are and what they end in,
	// any file when there are none; no folder when that cannot be told.
	folder string
	exts   []string
}

// Frameworks are those of Cyberpunk 2077.
var Frameworks = []Framework{
	{Name: "RED4ext", Nexus: 2380, File: "red4ext/red4ext.dll", folder: "red4ext/plugins/", exts: []string{".dll"}},
	{Name: "redscript", Nexus: 1511, File: "engine/tools/scc.exe", folder: "r6/scripts/", exts: []string{".reds"}},
	{Name: "Cyber Engine Tweaks", Nexus: 107, File: "bin/x64/plugins/cyber_engine_tweaks.asi", folder: "bin/x64/plugins/cyber_engine_tweaks/mods/", exts: []string{".lua"}},
	{Name: "ArchiveXL", Nexus: 4198, File: "red4ext/plugins/archivexl/archivexl.dll", folder: "archive/pc/mod/", exts: []string{".xl"}},
	{Name: "TweakXL", Nexus: 4197, File: "red4ext/plugins/tweakxl/tweakxl.dll", folder: "r6/tweaks/", exts: []string{".yaml", ".yml", ".tweak"}},
	{Name: "Input Loader", Nexus: 4575, File: "red4ext/plugins/input_loader/input_loader.dll", folder: "r6/input/", exts: []string{".xml"}},
	{Name: "Audioware", Nexus: 12001, File: "red4ext/plugins/audioware/audioware.dll", folder: "r6/audioware/"},
	{Name: "Codeware", Nexus: 7780, File: "red4ext/plugins/codeware/codeware.dll"},
	{Name: "Mod Settings", Nexus: 4885, File: "red4ext/plugins/mod_settings/mod_settings.dll"},
}

// Reads reports whether a mod's file, slash-separated from the game folder
// and in lower case, is there for the framework to read.
func (f Framework) Reads(file string) bool {
	if f.folder == "" || !strings.HasPrefix(file, f.folder) {
		return false
	}
	if len(f.exts) == 0 {
		return true
	}
	for _, ext := range f.exts {
		if path.Ext(file) == ext {
			return true
		}
	}
	return false
}
