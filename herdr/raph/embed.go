// Package raphmod embeds the Herdr mod in the Raph CLI release.
package raphmod

import "embed"

//go:embed mods/raph/main.js mods/raph/model.js mods/raph/mod.json
var Files embed.FS
