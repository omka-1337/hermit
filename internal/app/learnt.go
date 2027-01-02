package app

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"hermit/internal/library"
)

// learntAge is how long what Nexus Mods said of a mod is taken as it is.
const learntAge = 7 * 24 * time.Hour

// learnt keeps something Nexus Mods says of mods in a file of the game's
// folder of the library, so that it is asked once a week and a list of mods
// shows it at once, and without a connection too.
type learnt[T any] struct {
	file string
	mu   sync.Mutex
}

type learntOf[T any] struct {
	Checked time.Time `json:"checked"`
	Value   T         `json:"value"`
}

// of returns what is known of a game's mods, by their numbers on Nexus Mods,
// calling ask about those it has not been asked about lately.
func (l *learnt[T]) of(ctx context.Context, lib *library.Library, gameID string, mods []int, ask func(context.Context, []int) (map[int]T, error)) map[int]T {
	l.mu.Lock()
	defer l.mu.Unlock()

	dataDir, err := lib.GameDataDir(gameID)
	if err != nil {
		return nil
	}
	file := filepath.Join(dataDir, l.file)
	known := map[int]learntOf[T]{}
	if data, err := os.ReadFile(file); err == nil {
		if err := json.Unmarshal(data, &known); err != nil {
			known = map[int]learntOf[T]{}
		}
	}
	var unknown []int
	for _, id := range mods {
		if age := time.Since(known[id].Checked); age < 0 || age > learntAge {
			unknown = append(unknown, id)
		}
	}
	if len(unknown) > 0 {
		found, err := ask(ctx, unknown)
		if err != nil && !errors.Is(err, context.Canceled) {
			log.Printf("asking Nexus Mods about mods: %v", err)
		}
		for id, value := range found {
			known[id] = learntOf[T]{Checked: time.Now(), Value: value}
		}
		if len(found) > 0 {
			if data, err := json.Marshal(known); err == nil {
				if err := os.WriteFile(file, data, 0o644); err != nil {
					log.Printf("keeping what Nexus Mods said of mods: %v", err)
				}
			}
		}
	}
	out := map[int]T{}
	for _, id := range mods {
		if k, ok := known[id]; ok {
			out[id] = k.Value
		}
	}
	return out
}
