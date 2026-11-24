# Built bridge package

`build.ps1` writes the built Community package here, as `fshub-bridge/`
(`manifest.json`, `layout.json`, `modules/fshub_bridge.wasm`). It is
committed so that every fshub build carries it: the `wasm` Go package
embeds this folder, and fshub installs it into the MSFS 2024 Community
folder at startup (`msfs/bridge/install`).

Until a build is committed here, fshub installs nothing.
