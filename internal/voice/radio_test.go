package voice

import "testing"

func TestRadio(t *testing.T) {
	stations := []App{{ID: "franceinter", Name: "France Inter"}, {ID: "franceinfo", Name: "franceinfo"}, {ID: "fip", Name: "FIP"}, {ID: "nova", Name: "Radio Nova"},
		{ID: "culture", Name: "France Culture"}, {ID: "classique", Name: "Radio Classique"}}
	for text, want := range map[string]Intent{
		"mets France Inter":                {Kind: Radio, Text: "franceinter"},
		"Mets France Info s'il te plaît":   {Kind: Radio, Text: "franceinfo"},
		"écoute la radio FIP":              {Kind: Radio, Text: "fip"},
		"mets Radio Nova":                  {Kind: Radio, Text: "nova"},
		"FIP":                              {Kind: Radio, Text: "fip"},
		"mets la radio":                    {Kind: Radio},
		"mets radio":                       {Kind: Radio},
		"arrête la radio":                  {Kind: RadioStop},
		"coupe la radio":                   {Kind: RadioStop},
		"turn off the radio":               {Kind: RadioStop},
		"ouvre la radio":                   {},
		"mets YouTube":                     {},
		"coupe le son":                     {},
		"qui a inventé la radio":           {},
		"mets France":                      {},
		"arrête la vidéo":                  {},
		"quelles sont les infos":           {},
		"arrête la radio et la télé aussi": {},
	} {
		got, ok := ParseRadio(text, stations)
		if got != want || ok != (want.Kind != "") {
			t.Errorf("%q: got %+v, %v", text, got, ok)
		}
	}
}
