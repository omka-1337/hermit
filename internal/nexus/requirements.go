package nexus

import (
	"context"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// Requirement is a mod another one's page lists among those it needs.
type Requirement struct {
	ModID int    `json:"modId"`
	Name  string `json:"name"`
	// Notes are the author's words about it.
	Notes string `json:"notes,omitempty"`
}

// requirementsAtOnce is how many mods Requirements asks about in a query:
// the API refuses queries it finds too complex, as one of 50 mods.
const requirementsAtOnce = 25

// Requirements returns the mods of the same game each of the mods needs, as
// their pages on Nexus Mods list them, by mod. Mods that are no longer on
// Nexus Mods need none. When it fails part way, what it learnt until then
// comes with the error.
func (c *Client) Requirements(ctx context.Context, game string, mods []int) (map[int][]Requirement, error) {
	found := map[int][]Requirement{}
	if len(mods) == 0 {
		return found, nil
	}
	gameID, err := c.gameID(ctx, game)
	if err != nil {
		return found, err
	}
	for len(mods) > 0 {
		batch := mods[:min(len(mods), requirementsAtOnce)]
		mods = mods[len(batch):]
		ids := make([]any, len(batch))
		for i, id := range batch {
			ids[i] = map[string]any{"gameId": gameID, "modId": id}
		}
		var out struct {
			LegacyMods struct {
				Nodes []struct {
					ModID           int `json:"modId"`
					ModRequirements struct {
						NexusRequirements struct {
							Nodes []struct {
								ModID   int    `json:"modId,string"`
								GameID  int    `json:"gameId,string"`
								ModName string `json:"modName"`
								URL     string `json:"url"`
								Notes   string `json:"notes"`
							} `json:"nodes"`
						} `json:"nexusRequirements"`
					} `json:"modRequirements"`
				} `json:"nodes"`
			} `json:"legacyMods"`
		}
		err := c.graphql(ctx, `query Requirements($ids: [CompositeIdInput!]!, $count: Int) {
			legacyMods(ids: $ids, count: $count) { nodes { modId modRequirements {
				nexusRequirements(count: 50) { nodes { modId gameId modName url notes } }
			} } }
		}`, map[string]any{"ids": ids, "count": len(batch)}, &out)
		if err != nil {
			return found, err
		}
		for _, id := range batch {
			found[id] = []Requirement{}
		}
		for _, mod := range out.LegacyMods.Nodes {
			for _, n := range mod.ModRequirements.NexusRequirements.Nodes {
				id := n.ModID
				if n.GameID != gameID {
					// One given as an address, which can be a file of a mod.
					domain, linked, ok := ParseModURL(html.UnescapeString(n.URL))
					if !ok || !strings.EqualFold(domain, game) {
						continue
					}
					id = linked
				}
				found[mod.ModID] = append(found[mod.ModID], Requirement{ModID: id, Name: n.ModName, Notes: strings.TrimSpace(n.Notes)})
			}
		}
	}
	return found, nil
}

// Authors list mods that only go well with theirs among the ones it needs,
// and say so in the notes, in their own words.
var (
	notNeeded = regexp.MustCompile(`(?i)\boptional|\bnot\b[^.,;]{0,20}\b(required|requirement|needed|necessary|mandatory)\b|\bonly (if|for|when)\b|\bif you (use|want|have|play|are)\b`)
	needed    = regexp.MustCompile(`(?i)\b(required|requirement|needed|necessary|mandatory|obligatory|must)\b`)
	suggested = regexp.MustCompile(`(?i)\brecommend|\bsuggest|\b(pick|choose) one\b|\bcompatib`)
)

// Optional tells a requirement whose notes say the mod works without it.
func (r Requirement) Optional() bool {
	return notNeeded.MatchString(r.Notes) || suggested.MatchString(r.Notes) && !needed.MatchString(r.Notes)
}

// ParseModURL reads the address of a mod's page on Nexus Mods, of the game
// whose part of nexusmods.com is game.
func ParseModURL(address string) (game string, id int, ok bool) {
	u, err := url.Parse(address)
	if err != nil {
		return "", 0, false
	}
	if host := strings.ToLower(u.Hostname()); host != "nexusmods.com" && !strings.HasSuffix(host, ".nexusmods.com") {
		return "", 0, false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if parts[0] == "games" {
		parts = parts[1:]
	}
	if len(parts) < 3 || parts[1] != "mods" {
		return "", 0, false
	}
	id, err = strconv.Atoi(parts[2])
	return strings.ToLower(parts[0]), id, err == nil && id > 0
}
