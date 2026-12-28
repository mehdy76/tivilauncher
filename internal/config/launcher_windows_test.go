package config

// A list of applications that was saved, and which one is Steam once it is read.
var savedLists = map[string]string{
	`{"id":"a","name":"A","exe":"a"}`:                           "steam",
	`{"id":"games","name":"Jeux","exe":"D:\\Steam\\Steam.exe"}`: "games",
	`{"id":"steam","name":"Steam","exe":"C:\\other.exe"}`:       "steam",
	`{"id":"notsteam","name":"Other","exe":"C:\\notsteam.exe"}`: "steam",
}

var youtubePrograms = map[string]string{
	`%LOCALAPPDATA%\\Programs\\VacuumTube\\VacuumTube.exe`: SourceYouTube,
	`C:\\browser.exe`: "", // cannot be told what to play
}

var photoFolders = []string{`D:\Photos`, `\\nas\partage\Vacances`}
