package programs

// Linux has no console to hide: the names "without a window" are the same programs.
const (
	Bridge           = "tivilauncher-bridge"
	BridgeWindowless = Bridge
	Launcher         = "tivilauncher"
	TwitchPlayer     = "tivilauncher-twitch"
	Browser          = "tivilauncher-browser"
	VideoPlayer      = "tivilauncher-video"
	Shell            = "tivilauncher-shell"
	ShellWindowless  = Shell
	Updater          = "tivilauncher-update"
	Config           = "tivilauncher-config"
)

// All lists every installed program.
var All = []string{Bridge, Launcher, TwitchPlayer, Browser, VideoPlayer, Shell, Updater, Config}

// Dir returns the installation directory, where the package puts the programs.
func Dir() (string, error) { return "/usr/lib/tivilauncher", nil }

// SharedDir returns a directory where every account can write. The package must
// make it with the mode 1777: its parent belongs to root.
func SharedDir() (string, error) { return "/var/lib/tivilauncher/shared", nil }
