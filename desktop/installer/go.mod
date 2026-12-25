// A module of its own, so PommelPorter stays out of the app and the server.
// The replace reads the data folder's location from the sources beside it.
module github.com/junkerderprovinz/bombvault/desktop/installer

go 1.26.10

require (
	github.com/junkerderprovinz/bombvault v0.0.0
	github.com/junkerderprovinz/pommelporter v1.3.4
	golang.org/x/sys v0.51.0
)

require (
	github.com/coder/websocket v1.8.16 // indirect
	github.com/ebitengine/purego v0.11.1 // indirect
	github.com/go-ole/go-ole v1.3.0 // indirect
	github.com/godbus/dbus/v5 v5.2.2 // indirect
	github.com/junkerderprovinz/parleyport v1.6.3 // indirect
	github.com/ncruces/go-sqlite3 v0.38.0 // indirect
	github.com/ncruces/go-sqlite3-wasm/v6 v6.7.35401 // indirect
	github.com/ncruces/julianday v1.0.0 // indirect
	github.com/wailsapp/wails/v3 v3.1.0 // indirect
	golang.org/x/crypto v0.62.0 // indirect
	golang.org/x/term v0.49.0 // indirect
	lukechampine.com/adiantum v1.1.1 // indirect
)

replace github.com/junkerderprovinz/bombvault => ../../
