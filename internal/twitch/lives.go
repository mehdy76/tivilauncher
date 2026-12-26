package twitch

// LivesFile is where the launcher tells the player who is live, in the local data of
// the user: the player has no session, and offers these channels from the remote.
const LivesFile = "twitch-lives.json"

// Live is a channel in LivesFile.
type Live struct {
	Login     string `json:"login"`
	Name      string `json:"name"`
	Title     string `json:"title"`
	Game      string `json:"game"`
	Viewers   int    `json:"viewers"`
	Thumbnail string `json:"thumbnail"`
}

// Lives is what LivesFile holds: nobody once the user has signed out.
func Lives(streams []Stream) []Live {
	lives := make([]Live, 0, len(streams))
	for _, s := range streams {
		lives = append(lives, Live{s.Login, s.Name, s.Title, s.Game, s.Viewers, s.Thumbnail})
	}
	return lives
}
