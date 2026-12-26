module tivilauncher

go 1.26.0

require golang.org/x/sys v0.51.0

require dllguard v0.0.0

replace dllguard => ./internal/dllguard

require (
	github.com/coder/websocket v1.8.14 // indirect
	github.com/ebitengine/purego v0.11.3 // indirect
	github.com/go-ole/go-ole v1.3.0
	github.com/godbus/dbus/v5 v5.2.2 // indirect
	github.com/wailsapp/wails/v3 v3.2.0
	golang.org/x/term v0.46.0 // indirect
)
