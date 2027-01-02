package nexus

import "context"

// thumbnailsAtOnce is how many mods Thumbnails asks about in a query: the API
// answers about 80 at most, leaving out the rest without a word.
const thumbnailsAtOnce = 50

// Thumbnails returns the addresses of the small pictures of a game's mods,
// by mod; "" for one without a picture or no longer on Nexus Mods. When it
// fails part way, what it learnt until then comes with the error.
func (c *Client) Thumbnails(ctx context.Context, game string, mods []int) (map[int]string, error) {
	found := map[int]string{}
	if len(mods) == 0 {
		return found, nil
	}
	gameID, err := c.gameID(ctx, game)
	if err != nil {
		return found, err
	}
	for len(mods) > 0 {
		batch := mods[:min(len(mods), thumbnailsAtOnce)]
		mods = mods[len(batch):]
		var out struct {
			LegacyMods struct {
				Nodes []struct {
					ModID        int    `json:"modId"`
					ThumbnailURL string `json:"thumbnailUrl"`
				} `json:"nodes"`
			} `json:"legacyMods"`
		}
		err := c.graphql(ctx, `query Thumbnails($ids: [CompositeIdInput!]!, $count: Int) {
			legacyMods(ids: $ids, count: $count) { nodes { modId thumbnailUrl } }
		}`, map[string]any{"ids": compositeIDs(gameID, batch), "count": len(batch)}, &out)
		if err != nil {
			return found, err
		}
		for _, id := range batch {
			found[id] = ""
		}
		for _, mod := range out.LegacyMods.Nodes {
			found[mod.ModID] = mod.ThumbnailURL
		}
	}
	return found, nil
}

// compositeIDs names mods of a game the way the API asks for several.
func compositeIDs(gameID int, mods []int) []any {
	ids := make([]any, len(mods))
	for i, id := range mods {
		ids[i] = map[string]any{"gameId": gameID, "modId": id}
	}
	return ids
}
