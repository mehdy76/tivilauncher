package voice

import "testing"

func TestNoise(t *testing.T) {
	for text, want := range map[string]string{
		"Fais un bruit de vache":                     "bruit de vache",
		"fais-moi le cri du gibbon s'il te plaît":    "cri du gibbon",
		"Tu peux faire le bruit d'une Ferrari ?":     "bruit d'une Ferrari",
		"génère un bruitage de porte qui grince":     "bruitage de porte qui grince",
		"imite un chien enroué":                      "chien enroué",
		"make a cow noise":                           "cow noise",
		"make the sound of a laser":                  "sound of a laser",
		"bruit de pet":                               "bruit de pet",
		"un bruit de tondeuse":                       "bruit de tondeuse",
		"refais le bruit":                            "",
		"encore le même bruit":                       "",
		"quel bruit fait la vache":                   "-",
		"mets Le Bruit des glaçons":                  "-",
		"Le bruit des glaçons":                       "-",
		"fais un peu moins de bruit":                 "-",
		"mets le son à 30":                           "-",
		"coupe le son":                               "-",
		"fais le son plus fort":                      "-",
		"joue la suite":                              "-",
		"play the next song":                         "-",
		"encore":                                     "-",
		"fais une recherche sur les bruits de Paris": "-",
		"fais un bruit de pluie sur YouTube":         "-",
		"":                                           "-",
	} {
		got, ok := ParseNoise(text)
		if ok != (want != "-") || ok && (got.Kind != Noise || got.Text != want) {
			t.Errorf("%q: got %+v, %v", text, got, ok)
		}
	}
}
