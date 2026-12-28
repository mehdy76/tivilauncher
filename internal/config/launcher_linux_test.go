package config

// A list of applications that was saved, and which one is Steam once it is read.
var savedLists = map[string]string{
	`{"id":"a","name":"A","exe":"a"}`:                       "steam",
	`{"id":"games","name":"Jeux","exe":"/usr/games/steam"}`: "games",
	`{"id":"steam","name":"Steam","exe":"/opt/other"}`:      "steam",
	`{"id":"notsteam","name":"Other","exe":"/opt/nosteam"}`: "steam",
}

var youtubePrograms = map[string]string{
	"/usr/bin/vacuumtube":                               SourceYouTube,
	"/var/lib/flatpak/exports/bin/rocks.shy.VacuumTube": SourceYouTube,
	"/usr/bin/firefox":                                  "", // cannot be told what to play
}

var photoFolders = []string{"/data/Photos", "/mnt/nas/Vacances"}
