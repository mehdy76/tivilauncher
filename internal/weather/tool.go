package weather

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"tivilauncher/internal/module"
)

const maxDays = 7

// NewTool tells the forecast to the assistant. look is Service.Look.
func NewTool(look func(ctx context.Context, name, language string) (Place, *Forecast, error), language string) module.Tool {
	w := words{french: language != "en"}
	return module.Tool{
		Name:        "weather",
		Description: "The weather forecast for the next 7 days. Use it for any question about the weather, in any town, but not to open the weather application.",
		Texts:       map[string]string{"town": "Only if the user names a town"},
		Advice:      w.say("Pour le temps qu'il fait ou qu'il fera, appelle weather. ", "For the weather, now or later, call weather. "),
		Call: func(ctx context.Context, arguments json.RawMessage) (string, bool) {
			var a struct{ Town string }
			if err := json.Unmarshal(arguments, &a); err != nil {
				return "Unreadable arguments.", false
			}
			town := strings.TrimSpace(a.Town)
			place, forecast, err := look(ctx, town, language)
			switch {
			case errors.Is(err, ErrNoPlace) && town == "":
				return "The user has not chosen a town. Ask which one.", true
			case errors.Is(err, ErrNoPlace):
				return "There is no such town. Tell the user.", true
			case err != nil || forecast == nil:
				return "The forecast cannot be had now. Tell the user.", false
			}
			return w.report(place, forecast), true
		},
	}
}

// words writes a forecast for a model to read, in the language of its answer.
type words struct{ french bool }

func (w words) say(french, english string) string {
	if w.french {
		return french
	}
	return english
}

func (w words) report(place Place, forecast *Forecast) string {
	var b strings.Builder
	fmt.Fprintf(&b, w.say("Météo à %s. Maintenant : %.0f °C, %s.\n", "Weather in %s. Now: %.0f °C, %s.\n"),
		strings.Join(strings.Fields(place.Name), " "), forecast.Current.Temperature, w.sky(forecast.Current.Condition))
	for i, day := range forecast.Daily[:min(len(forecast.Daily), maxDays)] {
		b.WriteString(w.day(i, day) + "\n")
	}
	return b.String()
}

var (
	frenchDays = strings.Fields("dimanche lundi mardi mercredi jeudi vendredi samedi")
	skies      = map[Condition][2]string{
		Clear: {"ciel clair", "clear"}, PartlyCloudy: {"éclaircies", "partly cloudy"}, Cloudy: {"nuageux", "cloudy"},
		Fog: {"brouillard", "fog"}, Drizzle: {"bruine", "drizzle"}, Rain: {"pluie", "rain"},
		FreezingRain: {"pluie verglaçante", "freezing rain"}, Snow: {"neige", "snow"}, Showers: {"averses", "showers"},
		SnowShowers: {"averses de neige", "snow showers"}, Thunderstorm: {"orages", "thunderstorms"},
	}
)

func (w words) sky(c Condition) string {
	if name, ok := skies[c]; ok {
		return w.say(name[0], name[1])
	}
	return w.say("temps inconnu", "unknown")
}

// day is a line such as "demain, lundi 28 : pluie, de 4 à 9 °C, risque de pluie 80 %".
func (w words) day(i int, d Day) string {
	line := d.Date
	if date, err := time.Parse("2006-01-02", d.Date); err == nil {
		line = fmt.Sprintf("%s %d", w.say(frenchDays[date.Weekday()], date.Weekday().String()), date.Day())
	}
	switch i {
	case 0:
		line = w.say("aujourd’hui, ", "today, ") + line
	case 1:
		line = w.say("demain, ", "tomorrow, ") + line
	}
	line += w.say(" : ", ": ") + w.sky(d.Condition)
	if d.Min != nil && d.Max != nil {
		line += fmt.Sprintf(w.say(", de %.0f à %.0f °C", ", %.0f to %.0f °C"), math.Round(*d.Min), math.Round(*d.Max))
	}
	if d.Probability != nil {
		line += fmt.Sprintf(w.say(", risque de pluie %.0f %%", ", chance of rain %.0f %%"), *d.Probability)
	}
	if d.WindSpeed != nil && *d.WindSpeed >= 40 {
		line += fmt.Sprintf(w.say(", vent %.0f km/h", ", wind %.0f km/h"), *d.WindSpeed)
	}
	return line
}
