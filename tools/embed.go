// Package tools embeds the scripts that the setup also runs.
package tools

import "embed"

// InstallVoice is install-voice.ps1.
//
//go:embed install-voice.ps1
var InstallVoice []byte

// Speech is install-speech.ps1 and the voices that it installs.
//
//go:embed install-speech.ps1 voices/*.wav
var Speech embed.FS
