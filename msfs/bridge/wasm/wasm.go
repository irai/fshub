// Package wasm carries the built fshub-bridge Community package (the C
// sources and build script live beside it). build.ps1 writes the package to
// release/fshub-bridge, which is committed and embedded here, so fshub can
// install it without the MSFS SDK on the user's machine.
package wasm

import (
	"embed"
	"io/fs"
)

//go:embed all:release
var release embed.FS

// PackageName is the Community folder name of the bridge package.
const PackageName = "fshub-bridge"

// Package returns the built package (its root holds manifest.json), or
// false when no build has been committed yet.
func Package() (fs.FS, bool) {
	sub, err := fs.Sub(release, "release/"+PackageName)
	if err != nil {
		return nil, false
	}
	for _, f := range []string{"manifest.json", "layout.json", "modules/fshub_bridge.wasm"} {
		if _, err := fs.Stat(sub, f); err != nil {
			return nil, false
		}
	}
	return sub, true
}
