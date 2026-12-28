// Package folders says where TiviLauncher keeps the files of the user. Neither
// path ends with "TiviLauncher": the caller adds it.
package folders

import "os"

// Config is the folder of the settings, %APPDATA%.
func Config() (string, error) { return os.UserConfigDir() }

// Data is the folder of everything else, %LOCALAPPDATA%.
func Data() (string, error) { return os.UserCacheDir() }
