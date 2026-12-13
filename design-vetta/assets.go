// Package vettaui embeds the Open Vetta design renderer and its Node.js helpers.
// Rebuild with "npm ci --ignore-scripts && npm run build" in this directory.
package vettaui

import (
	"embed"
	"io/fs"
)

//go:embed all:dist engine/index.html engine/package.json engine/package-lock.json engine/src engine/vite.config.mjs
var assets embed.FS

//go:embed history-runner/dist/runner.mjs
var history []byte

func subdir(dir string) fs.FS {
	fsys, err := fs.Sub(assets, dir)
	if err != nil {
		panic(err) // fixed, embedded paths only
	}
	return fsys
}

// Assets serves the renderer. Never serve Engine or History on this origin.
func Assets() fs.FS { return subdir("dist") }

// Engine is the isolated, pinned Vite template (no installed node_modules).
func Engine() fs.FS { return subdir("engine") }

// History returns the self-contained Node ESM history runner. Treat as read only.
func History() []byte { return history }
