package platform

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallDesktopEntry(t *testing.T) {
	// No update-desktop-database or kbuildsycoca6 of the system's.
	t.Setenv("PATH", "")
	t.Setenv("FLATPAK_ID", "")
	t.Setenv("APPDIR", "")
	home, system := t.TempDir(), t.TempDir()
	// What an older Hermit put in place goes.
	old := filepath.Join(home, "applications", oldDesktopFile)
	os.MkdirAll(filepath.Dir(old), 0o755)
	os.WriteFile(old, []byte("[Desktop Entry]\nName=Hermit\nComment=Mod manager for Linux\nStartupWMClass=hermit\n"), 0o644)
	wrote, err := InstallDesktopEntry(home, []string{system}, "/opt/My Games/Hermit.AppImage", []byte("png"))
	if err != nil || !wrote {
		t.Fatalf("wrote %v, %v", wrote, err)
	}
	entry, _ := os.ReadFile(filepath.Join(home, "applications", DesktopFile))
	if !strings.Contains(string(entry), "Exec=\"/opt/My Games/Hermit.AppImage\"\n") || !strings.Contains(string(entry), "Icon=hermit\n") {
		t.Errorf("entry:\n%s", entry)
	}
	if _, err := os.Stat(old); err == nil {
		t.Error("the entry of an older Hermit is still there")
	}
	own := filepath.Join(t.TempDir(), oldDesktopFile)
	os.WriteFile(own, []byte("[Desktop Entry]\nName=My Hermit\n"), 0o644)
	if removeOldEntry(own) {
		t.Error("removed an entry Hermit did not make")
	}
	if icon, _ := os.ReadFile(filepath.Join(home, "icons/hicolor/512x512/apps/hermit.png")); string(icon) != "png" {
		t.Errorf("icon %q", icon)
	}
	if wrote, err := InstallDesktopEntry(home, []string{system}, "/opt/My Games/Hermit.AppImage", []byte("png")); wrote || err != nil {
		t.Errorf("wrote again: %v, %v", wrote, err)
	}

	// A package's entry is left to do the job.
	other := t.TempDir()
	os.MkdirAll(filepath.Join(system, "applications"), 0o755)
	os.WriteFile(filepath.Join(system, "applications", DesktopFile), nil, 0o644)
	if wrote, err := InstallDesktopEntry(other, []string{system}, "/usr/bin/hermit", []byte("png")); wrote || err != nil {
		t.Errorf("wrote beside the system's entry: %v, %v", wrote, err)
	}

	// The entry an AppImage carries inside is not the desktop's.
	image := t.TempDir()
	t.Setenv("APPDIR", image)
	share := filepath.Join(image, "usr", "share")
	os.MkdirAll(filepath.Join(share, "applications"), 0o755)
	os.WriteFile(filepath.Join(share, "applications", DesktopFile), nil, 0o644)
	if wrote, err := InstallDesktopEntry(t.TempDir(), []string{share}, "/opt/Hermit.AppImage", []byte("png")); !wrote || err != nil {
		t.Errorf("took the AppImage's own entry for a package's: %v, %v", wrote, err)
	}
	if wrote, err := InstallDesktopEntry(t.TempDir(), []string{share, system}, "/opt/Hermit.AppImage", []byte("png")); wrote || err != nil {
		t.Errorf("wrote beside the system's entry from an AppImage: %v, %v", wrote, err)
	}
}
