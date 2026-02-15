package static

import (
	_ "embed"
)

//go:embed tonconnect-manifest.json
var TonconnectManifest []byte

//go:embed icon.png
var Icon []byte

//go:embed index.html
var IndexHTML []byte
