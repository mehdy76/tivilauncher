package voice

import "slices"

var (
	radioVerbs  = set("mets met mettre mettez lance lancer ecoute ecouter allume allumer joue jouer play start put")
	radioStops  = set("arrete arreter arretez coupe couper coupez stoppe stop eteins eteindre ferme turn off")
	radioFiller = set("la le les a the radio station sur on moi nous")
)

// ParseRadio finds an order about the radio: "mets France Inter", "arrête la
// radio". It goes before Parse, which would take "coupe" for the sound. Text is
// the ID of the station, "" for the last one.
func ParseRadio(text string, stations []App) (Intent, bool) {
	said := trimPolite(words(text))
	if len(said) == 0 {
		return Intent{}, false
	}
	radio := slices.ContainsFunc(said, func(w word) bool { return w.plain == "radio" })
	if slices.Contains(radioStops, said[0].plain) {
		if radio && len(skip(said[1:], append(radioStops, radioFiller...))) == 0 {
			return Intent{Kind: RadioStop}, true
		}
		return Intent{}, false
	}
	rest, ordered := said, false
	if slices.Contains(radioVerbs, said[0].plain) {
		rest, ordered = said[1:], true
	}
	// "Radio Nova" is a name: the word is only left out if that fails.
	if id, ok := closest(rest, stations, ordered); ok {
		return Intent{Kind: Radio, Text: id}, true
	}
	name := skip(rest, radioFiller)
	if ordered && len(name) == 0 && radio {
		return Intent{Kind: Radio}, true
	}
	if id, ok := closest(name, stations, ordered); ok && (ordered || radio) {
		return Intent{Kind: Radio, Text: id}, true
	}
	return Intent{}, false
}
