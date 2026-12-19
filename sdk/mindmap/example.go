// Package mindmap provides an installable example using the same manifest and WASM ABI as external packages.
package mindmap

import "embed"

//go:embed manifest.json layout.wasm.hex
var Files embed.FS
