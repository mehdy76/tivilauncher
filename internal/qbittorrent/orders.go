package qbittorrent

import (
	"strings"
	"time"

	"tivilauncher/internal/module"
)

func set(list string) []string { return strings.Fields(list) }

// "Télécharge", "download" and "arrête" are not there: they ask for something else
// than to look. Neither is "vitesse", which may be that of the Internet.
var (
	fillers = set("ouvre ouvrir affiche afficher montre montrer regarde regarder voir va moi donne ou en est sont ce que qu il y a t " +
		"quel quelle quels quelles etat avancement progression liste page ecran la le les l de du des d mes mon ma nos notre cours actuellement moment " +
		"open show me see check go to the my our list of status progress state what whats s is are how going on now current currently " +
		"q qbit cubit bit cue")

	orders = []module.Order{
		{Groups: [][]string{set("telechargement telechargements torrent torrents qbittorrent bittorrent downloads downloading")}, Fillers: fillers, Number: none},
		{Groups: [][]string{set("telecharge telechargent"), set("quoi qu qui")}, Fillers: set("est ce qui se en moment actuellement"), Number: none},
	}
)

func none([]string, time.Time) int { return 0 }
