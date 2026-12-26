// Package weather follows the forecast of one place with Open-Meteo, which needs
// no key. Its data must be credited where it is shown.
package weather

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	userAgent = "TiviLauncher"
	maxBody   = 1 << 20

	minQuery   = 2 // Open-Meteo finds nothing with less
	maxQuery   = 100
	maxResults = 10

	forecastHours = 24
	forecastDays  = 7
)

// Place is somewhere to follow.
type Place struct {
	Name      string  `json:"name"`
	Region    string  `json:"region"`   // empty when unknown
	District  string  `json:"district"` // within the region, for places of the same name
	Country   string  `json:"country"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Timezone  string  `json:"timezone"` // IANA name
}

func (p Place) valid() bool {
	// Written so that NaN is refused.
	return math.Abs(p.Latitude) <= 90 && math.Abs(p.Longitude) <= 180
}

// Condition is what the sky does. The interface translates it and picks an icon.
type Condition string

// The conditions there are.
const (
	Unknown      Condition = "unknown"
	Clear        Condition = "clear"
	PartlyCloudy Condition = "partly-cloudy"
	Cloudy       Condition = "cloudy"
	Fog          Condition = "fog"
	Drizzle      Condition = "drizzle"
	Rain         Condition = "rain"
	FreezingRain Condition = "freezing-rain"
	Snow         Condition = "snow"
	Showers      Condition = "showers"
	SnowShowers  Condition = "snow-showers"
	Thunderstorm Condition = "thunderstorm"
)

// condition reads a WMO weather code.
func condition(code *float64) Condition {
	if code == nil {
		return Unknown
	}
	switch *code {
	case 0:
		return Clear
	case 1, 2:
		return PartlyCloudy
	case 3:
		return Cloudy
	case 45, 48:
		return Fog
	case 51, 53, 55:
		return Drizzle
	case 56, 57, 66, 67:
		return FreezingRain
	case 61, 63, 65:
		return Rain
	case 71, 73, 75, 77:
		return Snow
	case 80, 81, 82:
		return Showers
	case 85, 86:
		return SnowShowers
	case 95, 96, 97, 99:
		return Thunderstorm
	}
	return Unknown
}

// Times are those of the clocks of the place, as "2006-01-02T15:04", so that
// showing them needs no time zone. A number is null when Open-Meteo gives none,
// rather than a false zero. Units are °C, %, km/h, degrees and mm.

// Current is the weather now.
type Current struct {
	Time          string    `json:"time"`
	Condition     Condition `json:"condition"`
	Day           bool      `json:"day"`
	Temperature   float64   `json:"temperature"`
	Apparent      *float64  `json:"apparent"`
	Humidity      *float64  `json:"humidity"`
	WindSpeed     *float64  `json:"windSpeed"`
	WindDirection *float64  `json:"windDirection"` // where it comes from
	Precipitation *float64  `json:"precipitation"`
}

// Hour is the forecast of one hour.
type Hour struct {
	Time          string    `json:"time"`
	Condition     Condition `json:"condition"`
	Day           bool      `json:"day"`
	Temperature   *float64  `json:"temperature"`
	Precipitation *float64  `json:"precipitation"`
	Probability   *float64  `json:"probability"` // of precipitation
}

// Day is the forecast of one day.
type Day struct {
	Date        string    `json:"date"` // "2006-01-02"
	Condition   Condition `json:"condition"`
	Min         *float64  `json:"min"`
	Max         *float64  `json:"max"`
	Probability *float64  `json:"probability"` // of precipitation
	Sunrise     string    `json:"sunrise"`     // empty when unknown
	Sunset      string    `json:"sunset"`
}

// Forecast is what was last received. It is never modified afterwards.
type Forecast struct {
	Updated   time.Time `json:"updated"`   // when it was received
	Timezone  string    `json:"timezone"`  // of all the other times
	UTCOffset int       `json:"utcOffset"` // in seconds, when received
	Current   Current   `json:"current"`
	Hourly    []Hour    `json:"hourly"` // from the current hour
	Daily     []Day     `json:"daily"`  // from today
}

type client struct {
	http        *http.Client
	forecastURL string
	searchURL   string
}

func newClient() client {
	return client{
		http:        &http.Client{Timeout: 15 * time.Second},
		forecastURL: "https://api.open-meteo.com/v1/forecast",
		searchURL:   "https://geocoding-api.open-meteo.com/v1/search",
	}
}

func (c client) search(ctx context.Context, query, language string) ([]Place, error) {
	query = strings.TrimSpace(query)
	if n := utf8.RuneCountInString(query); n < minQuery || n > maxQuery {
		return []Place{}, nil
	}
	params := url.Values{"name": {query}, "count": {strconv.Itoa(maxResults)}}
	// "fr-FR" is asked as "fr".
	if language, _, _ = strings.Cut(strings.ToLower(language), "-"); len(language) == 2 {
		params.Set("language", language)
	}
	var found struct {
		Results []struct {
			Name      string   `json:"name"`
			Region    string   `json:"admin1"`
			District  string   `json:"admin2"`
			Country   string   `json:"country"`
			Latitude  *float64 `json:"latitude"`
			Longitude *float64 `json:"longitude"`
			Timezone  string   `json:"timezone"`
		} `json:"results"` // absent when nothing matches
	}
	if err := c.get(ctx, c.searchURL+"?"+params.Encode(), &found); err != nil {
		return nil, err
	}
	places := []Place{}
	for _, r := range found.Results {
		if r.Name == "" || r.Latitude == nil || r.Longitude == nil || len(places) == maxResults {
			continue
		}
		place := Place{
			Name: r.Name, Region: r.Region, District: r.District, Country: r.Country,
			Latitude: *r.Latitude, Longitude: *r.Longitude, Timezone: r.Timezone,
		}
		if place.valid() {
			places = append(places, place)
		}
	}
	return places, nil
}

// coordinate keeps about a kilometre, enough for the weather and not the address.
func coordinate(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) }

// query is all that is sent about a place.
func query(p Place) url.Values {
	timezone := p.Timezone
	if timezone == "" {
		timezone = "auto"
	}
	return url.Values{
		"latitude": {coordinate(p.Latitude)}, "longitude": {coordinate(p.Longitude)}, "timezone": {timezone},
		"current": {"temperature_2m,apparent_temperature,relative_humidity_2m,wind_speed_10m," +
			"wind_direction_10m,precipitation,is_day,weather_code"},
		"hourly":         {"temperature_2m,precipitation,precipitation_probability,is_day,weather_code"},
		"daily":          {"weather_code,temperature_2m_min,temperature_2m_max,precipitation_probability_max,sunrise,sunset"},
		"forecast_hours": {strconv.Itoa(forecastHours)},
		"forecast_days":  {strconv.Itoa(forecastDays)},
	}
}

func (c client) forecast(ctx context.Context, p Place) (*Forecast, error) {
	var answer struct {
		Timezone  string `json:"timezone"`
		UTCOffset int    `json:"utc_offset_seconds"`
		Current   struct {
			Time          string   `json:"time"`
			Temperature   *float64 `json:"temperature_2m"`
			Apparent      *float64 `json:"apparent_temperature"`
			Humidity      *float64 `json:"relative_humidity_2m"`
			WindSpeed     *float64 `json:"wind_speed_10m"`
			WindDirection *float64 `json:"wind_direction_10m"`
			Precipitation *float64 `json:"precipitation"`
			IsDay         *float64 `json:"is_day"`
			Code          *float64 `json:"weather_code"`
		} `json:"current"`
		Hourly struct {
			Time          []string   `json:"time"`
			Temperature   []*float64 `json:"temperature_2m"`
			Precipitation []*float64 `json:"precipitation"`
			Probability   []*float64 `json:"precipitation_probability"`
			IsDay         []*float64 `json:"is_day"`
			Code          []*float64 `json:"weather_code"`
		} `json:"hourly"`
		Daily struct {
			Time        []string   `json:"time"`
			Code        []*float64 `json:"weather_code"`
			Min         []*float64 `json:"temperature_2m_min"`
			Max         []*float64 `json:"temperature_2m_max"`
			Probability []*float64 `json:"precipitation_probability_max"`
			Sunrise     []*string  `json:"sunrise"`
			Sunset      []*string  `json:"sunset"`
		} `json:"daily"`
	}
	if err := c.get(ctx, c.forecastURL+"?"+query(p).Encode(), &answer); err != nil {
		return nil, err
	}
	now := answer.Current
	if now.Time == "" || now.Temperature == nil {
		return nil, errors.New("incomplete forecast")
	}
	f := &Forecast{
		Timezone: answer.Timezone, UTCOffset: answer.UTCOffset,
		Current: Current{
			Time: now.Time, Condition: condition(now.Code), Day: isDay(now.IsDay),
			Temperature: *now.Temperature, Apparent: now.Apparent, Humidity: now.Humidity,
			WindSpeed: now.WindSpeed, WindDirection: now.WindDirection, Precipitation: now.Precipitation,
		},
		Hourly: []Hour{}, Daily: []Day{},
	}
	hours := answer.Hourly
	for i, t := range hours.Time[:min(len(hours.Time), forecastHours)] {
		f.Hourly = append(f.Hourly, Hour{
			Time: t, Condition: condition(at(hours.Code, i)), Day: isDay(at(hours.IsDay, i)),
			Temperature: at(hours.Temperature, i), Precipitation: at(hours.Precipitation, i),
			Probability: at(hours.Probability, i),
		})
	}
	days := answer.Daily
	for i, date := range days.Time[:min(len(days.Time), forecastDays)] {
		day := Day{
			Date: date, Condition: condition(at(days.Code, i)),
			Min: at(days.Min, i), Max: at(days.Max, i), Probability: at(days.Probability, i),
		}
		if i < len(days.Sunrise) && days.Sunrise[i] != nil {
			day.Sunrise = *days.Sunrise[i]
		}
		if i < len(days.Sunset) && days.Sunset[i] != nil {
			day.Sunset = *days.Sunset[i]
		}
		f.Daily = append(f.Daily, day)
	}
	return f, nil
}

// at reads a column that may be shorter than the others, or absent.
func at(values []*float64, i int) *float64 {
	if i < len(values) {
		return values[i]
	}
	return nil
}

// isDay takes the day when unknown, for the icons.
func isDay(v *float64) bool { return v == nil || *v != 0 }

func (c client) get(ctx context.Context, address string, out any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return withoutAddress(err)
	}
	request.Header.Set("User-Agent", userAgent)
	response, err := c.http.Do(request)
	if err != nil {
		return withoutAddress(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d from Open-Meteo", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxBody))
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out)
}

// withoutAddress keeps where the user lives, or what they typed, out of logs.
func withoutAddress(err error) error {
	var failure *url.Error
	if errors.As(err, &failure) {
		return failure.Err
	}
	return err
}
