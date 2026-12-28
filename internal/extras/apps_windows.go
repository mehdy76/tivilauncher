package extras

// VacuumTube shows YouTube. It installs for the current account, without
// administrator rights, and then updates itself.
var VacuumTube = Extra{
	ID: "youtube", Name: "VacuumTube",
	url:  "https://github.com/shy1132/VacuumTube/releases/download/v2.1.1/VacuumTube-Setup.exe",
	size: 241085193,
	hash: "bb9299b7712a2d1d32c02e1165e3a6776cfa2e80dfa05e098049892decac7b1d",
	args: []string{"/S", "/currentuser"},
}

// Jellyfin is Jellyfin Media Player, for all accounts: it needs administrator
// rights. Its successor, Jellyfin Desktop, only has pre-releases and installs
// elsewhere.
var Jellyfin = Extra{
	ID: "jellyfin", Name: "Jellyfin Media Player",
	url:  "https://github.com/jellyfin/jellyfin-desktop/releases/download/v1.12.0/JellyfinMediaPlayer-1.12.0-windows-x64.exe",
	size: 156347542,
	hash: "ad1e39a997bcaca481e54f026f04bca324aecf7a84d00da1e7c43d1eb5ee7014",
	args: []string{"/install", "/quiet", "/norestart"},
}

// Ollama runs the model of the assistant. It installs for the current account,
// starts, and then updates itself.
var Ollama = Extra{
	Name: "Ollama",
	url:  "https://github.com/ollama/ollama/releases/download/v0.40.26/OllamaSetup.exe",
	size: 2109369192,
	hash: "c9863bd8abebee1edc956b10513ee80e553e8a9e23c23b3b2ba342e9d4ffcd66",
	args: []string{"/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART"},
}

// VoiceRuntime is what Microsoft gives to programs written in C++, among them
// whisper.cpp. It needs administrator rights.
var VoiceRuntime = Extra{
	Name: "Visual C++ runtime",
	url: "https://download.visualstudio.microsoft.com/download/pr/78d061c5-9ef3-42ab-98ed-3309d1095dc4/" +
		"9C02C9ED120F671B900E6B9471D890E3B2414117A7E53F4AE2E855466FA2B7C9/VC_redist.x64.exe",
	size: 18863624,
	hash: "9c02c9ed120f671b900e6b9471d890e3b2414117a7e53f4ae2e855466fa2b7c9",
	args: []string{"/install", "/quiet", "/norestart"},
}
