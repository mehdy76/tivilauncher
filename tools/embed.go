// Package tools embeds the scripts that the setup also runs.
package tools

import _ "embed"

// InstallVoice is install-voice.ps1.
//
//go:embed install-voice.ps1
var InstallVoice []byte
