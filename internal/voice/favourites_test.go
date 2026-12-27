package voice

import "testing"

func TestFavourites(t *testing.T) {
	const allocine, monde, recipes = "https://www.allocine.fr/", "https://www.lemonde.fr/", "https://www.marmiton.org/recettes/"
	list := []Favourite{
		{"AlloCiné : Cinéma, séries, BO de films et séries, vidéos", allocine},
		{"Le Monde.fr - Actualités et Infos en France", monde},
		{"Mes recettes", recipes},
	}
	for text, want := range map[string]Intent{
		"Ouvre Allociné.":            {Kind: Site, Text: allocine},
		"va sur allo ciné":           {Kind: Site, Text: allocine},
		"Ouvre mes recettes":         {Kind: Site, Text: recipes},
		"va sur le site de Marmiton": {Kind: Site, Text: recipes},
		"va sur arte.tv":             {Kind: Site, Text: "https://www.arte.tv/fr/"},
		"Ouvre YouTube.":             {Kind: Open, App: "youtube"}, // an application comes first
	} {
		if got := Parse(text, testApps, list...); got != want {
			t.Errorf("%q gave %+v", text, got)
		}
	}
	for _, text := range []string{"Qu'est-ce qu'Allociné ?", "mes recettes", "Ouvre la recette de la tarte"} {
		if got := Parse(text, testApps, list...); got.Kind != Ask {
			t.Errorf("%q gave %+v", text, got)
		}
	}
	if address, ok := FavouriteNamed("Le Monde", list); !ok || address != monde {
		t.Errorf("%q", address)
	}
	if _, ok := FavouriteNamed("le", list); ok {
		t.Error("an article is no name")
	}
}
