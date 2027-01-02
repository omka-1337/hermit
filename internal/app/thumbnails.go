package app

import (
	"context"
	"slices"
	"strings"
	"time"

	"hermit/internal/library"
	"hermit/internal/nexus"
	"hermit/internal/thunderstore"
)

// Thumbnails are the addresses of the small pictures of a profile's mods, by
// the mods' ids: of those with a page on Nexus Mods that has a picture.
func (s *NexusService) Thumbnails(ctx context.Context, gameID, profileID string) (map[string]string, error) {
	pictures := map[string]string{}
	game, err := s.lib.GetGame(gameID)
	if err != nil {
		return nil, err
	}
	modding, ok := game.Modding()
	if !ok || modding.Nexus == "" {
		return pictures, nil
	}
	profile, err := s.lib.GetProfile(gameID, profileID)
	if err != nil {
		return nil, err
	}
	pages := nexusPages(profile.Mods, modding.Nexus)
	var ask []int
	for _, id := range pages {
		if !slices.Contains(ask, id) {
			ask = append(ask, id)
		}
	}
	found := s.thumbnails.of(ctx, s.lib, gameID, ask, func(ctx context.Context, mods []int) (map[int]string, error) {
		return s.client.Thumbnails(ctx, modding.Nexus, mods)
	})
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for mod, id := range pages {
		if found[id] != "" {
			pictures[mod] = found[id]
		}
	}
	return pictures, nil
}

// nexusPages are the numbers on Nexus Mods of the mods that came from there,
// by the mods' ids; domain is the game's part of it.
func nexusPages(mods []library.Mod, domain string) map[string]int {
	pages := map[string]int{}
	for _, m := range mods {
		if game, id, ok := nexus.ParseModURL(m.Source.URL); ok && strings.EqualFold(game, domain) {
			pages[m.ID] = id
		}
	}
	return pages
}

// findPicture gives a download from Nexus Mods its mod's picture. It is not
// part of the download, which neither waits for it nor takes it along when
// it ends.
func (s *DownloadService) findPicture(c *nexus.Client, d *Download) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	found, err := c.Thumbnails(ctx, d.link.Game, []int{d.link.ModID})
	if err != nil || found[d.link.ModID] == "" {
		return
	}
	s.mu.Lock()
	d.Picture = found[d.link.ModID]
	s.mu.Unlock()
	s.changed()
}

// thunderstoreIcon is the address of a package's icon, "" when its version
// is not known.
func thunderstoreIcon(ref thunderstore.PackageRef) string {
	if ref.Validate() != nil {
		return ""
	}
	return "https://gcdn.thunderstore.io/live/repository/icons/" + ref.Namespace + "-" + ref.Name + "-" + ref.Version + ".png"
}
