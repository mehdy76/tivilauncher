package mpv

// args are what mpv is always started with, then those of the system. It only draws
// and plays: the keyboard, the menus and the messages are those of the player.
func args(pipe string, system []string) []string {
	return append([]string{
		"--no-config", "--no-terminal", "--idle=yes", "--input-ipc-server=" + pipe,
		"--force-window=yes", "--no-osc", "--osd-level=0", "--no-osd-bar", "--load-scripts=no",
		"--load-stats-overlay=no", "--ytdl=no",
		"--input-default-bindings=no", "--input-builtin-drag-and-drop=no",
		"--input-vo-keyboard=no", "--input-cursor=no",
		"--audio-client-name=TiviLauncher",
		// The last picture stays until the user chooses what comes next.
		"--keep-open=yes",
		"--vo=gpu-next,gpu", "--hwdec=auto-safe",
		// For the disks of the network, and those that sleep.
		"--cache=yes", "--demuxer-max-bytes=128MiB", "--demuxer-max-back-bytes=32MiB",
		"--sub-auto=exact", "--sub-file-paths=Subs;Subtitles;Sous-titres",
		// A name says nothing of what a file holds. A list of addresses that is called
		// film.mkv must not send mpv to the network, nor to other files: see Open.
		"--demuxer-lavf-o=protocol_whitelist=file", "--sub-demuxer=lavf", "--audio-demuxer=lavf",
		"--access-references=no", "--ordered-chapters=no",
	}, system...)
}
