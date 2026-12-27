package weather

import (
	"slices"
	"strings"
	"time"

	"tivilauncher/internal/module"
)

func set(list string) []string { return strings.Fields(list) }

var (
	fillers = set("quel quelle quels quelles est sont ce que qu il elle t y a la le les l de du des d au aujourd hui demain " +
		"apres midi matin soir nuit week end weekend semaine lundi mardi mercredi jeudi vendredi samedi dimanche prochain monday tuesday wednesday thursday friday saturday sunday next dehors exterieur actuellement en moment cette pour va vat donne dis moi montre affiche regarde " +
		"voir ouvre previsions prevision fait fera faire like c s is the what whats how it going to will be today tomorrow tonight " +
		"this week outside show me give now for")

	orders = []module.Order{
		{Groups: [][]string{set("meteo weather forecast pleuvoir pleut pluie temperature temperatures rain")}, Fillers: fillers, Number: dayOf},
		{Groups: [][]string{set("temps"), set("fait fera faire")}, Fillers: fillers, Number: dayOf},
	}

	weekdays = [][]string{
		set("dimanche sunday"), set("lundi monday"), set("mardi tuesday"), set("mercredi wednesday"),
		set("jeudi thursday"), set("vendredi friday"), set("samedi saturday"),
	}
)

// dayOf is how many days from today a sentence speaks of.
func dayOf(said []string, today time.Time) int {
	for i, w := range said {
		switch w {
		case "demain", "tomorrow":
			if i >= 2 && said[i-1] == "apres" {
				return 2
			}
			if i == 1 && said[0] == "apres" {
				return 2
			}
			return 1
		case "weekend":
			return daysUntil(time.Saturday, today)
		case "week":
			if i+1 < len(said) && said[i+1] == "end" {
				return daysUntil(time.Saturday, today)
			}
		}
		for day, names := range weekdays {
			if slices.Contains(names, w) {
				return daysUntil(time.Weekday(day), today)
			}
		}
	}
	return 0
}

func daysUntil(day time.Weekday, today time.Time) int {
	return (int(day-today.Weekday()) + 7) % 7
}
