// Package weather follows the forecast of one place with Open-Meteo, which needs
// no key. Its data must be credited where it is shown.
package weather

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"slices"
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

	forecastDays  = 7
	forecastHours = forecastDays * 24 // the hours of any day can be shown

	airTimeout = 5 * time.Second // the forecast does not wait longer for the air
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
// rather than a false zero. Units are °C, %, km/h, degrees and mm, unless said
// otherwise. The air quality index is the European one.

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
	Gusts         *float64  `json:"gusts"`
	Pressure      *float64  `json:"pressure"` // at sea level, in hPa
	Clouds        *float64  `json:"clouds"`   // cover, in %
	DewPoint      *float64  `json:"dewPoint"`
	Visibility    *float64  `json:"visibility"` // in metres
	UV            *float64  `json:"uv"`         // index
}

// Hour is the forecast of one hour.
type Hour struct {
	Time          string    `json:"time"`
	Condition     Condition `json:"condition"`
	Day           bool      `json:"day"`
	Temperature   *float64  `json:"temperature"`
	Precipitation *float64  `json:"precipitation"`
	Probability   *float64  `json:"probability"` // of precipitation
	Apparent      *float64  `json:"apparent"`
	WindSpeed     *float64  `json:"windSpeed"`
	Gusts         *float64  `json:"gusts"`
	WindDirection *float64  `json:"windDirection"`
	UV            *float64  `json:"uv"`
	AQI           *float64  `json:"aqi"`
}

// Day is the forecast of one day.
type Day struct {
	Date          string    `json:"date"` // "2006-01-02"
	Condition     Condition `json:"condition"`
	Min           *float64  `json:"min"`
	Max           *float64  `json:"max"`
	Probability   *float64  `json:"probability"` // of precipitation
	Sunrise       string    `json:"sunrise"`     // empty when unknown
	Sunset        string    `json:"sunset"`
	Precipitation *float64  `json:"precipitation"`
	Snowfall      *float64  `json:"snowfall"`  // in cm
	WindSpeed     *float64  `json:"windSpeed"` // highest
	Gusts         *float64  `json:"gusts"`
	WindDirection *float64  `json:"windDirection"` // dominant
	UV            *float64  `json:"uv"`            // highest
	Sunshine      *float64  `json:"sunshine"`      // in seconds
	AQI           *float64  `json:"aqi"`           // highest of the hours
	ApparentMin   *float64  `json:"apparentMin"`
	ApparentMax   *float64  `json:"apparentMax"`
	Humidity      *float64  `json:"humidity"` // this one and the next are means
	Pressure      *float64  `json:"pressure"`
	Visibility    *float64  `json:"visibility"`
	Clouds        *float64  `json:"clouds"`
}

// Air is what is in the air now. Concentrations are in µg/m³.
type Air struct {
	AQI     *float64 `json:"aqi"`
	PM25    *float64 `json:"pm25"`
	PM10    *float64 `json:"pm10"`
	NO2     *float64 `json:"no2"`
	Ozone   *float64 `json:"ozone"`
	Pollens []Pollen `json:"pollens"` // those present, highest first
}

// Pollen is the pollen of one plant, known in Europe only and in season.
type Pollen struct {
	Kind  string  `json:"kind"`
	Level float64 `json:"level"` // grains per m³
}

// Forecast is what was last received. It is never modified afterwards.
type Forecast struct {
	Updated   time.Time `json:"updated"`   // when it was received
	Timezone  string    `json:"timezone"`  // of all the other times
	UTCOffset int       `json:"utcOffset"` // in seconds, when received
	Current   Current   `json:"current"`
	Hourly    []Hour    `json:"hourly"` // from the current hour
	Daily     []Day     `json:"daily"`  // from today
	Air       *Air      `json:"air"`    // null when unavailable
}

type client struct {
	http        *http.Client
	forecastURL string
	searchURL   string
	airURL      string
	airTimeout  time.Duration
}

func newClient() client {
	return client{
		http:        &http.Client{Timeout: 15 * time.Second},
		forecastURL: "https://api.open-meteo.com/v1/forecast",
		searchURL:   "https://geocoding-api.open-meteo.com/v1/search",
		airURL:      "https://air-quality-api.open-meteo.com/v1/air-quality",
		airTimeout:  airTimeout,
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
			"wind_direction_10m,precipitation,is_day,weather_code,wind_gusts_10m,pressure_msl,cloud_cover," +
			"dew_point_2m,visibility,uv_index"},
		"hourly": {"temperature_2m,precipitation,precipitation_probability,is_day,weather_code," +
			"apparent_temperature,wind_speed_10m,wind_gusts_10m,wind_direction_10m,uv_index"},
		"daily": {"weather_code,temperature_2m_min,temperature_2m_max,precipitation_probability_max,sunrise,sunset," +
			"precipitation_sum,snowfall_sum,wind_speed_10m_max,wind_gusts_10m_max,wind_direction_10m_dominant," +
			"uv_index_max,sunshine_duration,apparent_temperature_min,apparent_temperature_max," +
			"relative_humidity_2m_mean,pressure_msl_mean,visibility_mean,cloud_cover_mean"},
		"forecast_hours": {strconv.Itoa(forecastHours)},
		"forecast_days":  {strconv.Itoa(forecastDays)},
	}
}

// forecast asks for the weather and, at the same time, for the air. airErr only
// tells why a forecast has no air.
func (c client) forecast(ctx context.Context, p Place) (f *Forecast, airErr, err error) {
	airCtx, stop := context.WithTimeout(ctx, c.airTimeout)
	defer stop()
	var air *Air
	var hourly map[string]*float64
	done := make(chan struct{})
	go func() {
		defer close(done)
		air, hourly, airErr = c.air(airCtx, p)
	}()
	f, err = c.weather(ctx, p)
	if err != nil {
		stop()
	}
	<-done
	if err != nil {
		return nil, nil, err
	}
	if airErr == nil {
		addAir(f, air, hourly)
	}
	return f, airErr, nil
}

func (c client) weather(ctx context.Context, p Place) (*Forecast, error) {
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
			Gusts         *float64 `json:"wind_gusts_10m"`
			Pressure      *float64 `json:"pressure_msl"`
			Clouds        *float64 `json:"cloud_cover"`
			DewPoint      *float64 `json:"dew_point_2m"`
			Visibility    *float64 `json:"visibility"`
			UV            *float64 `json:"uv_index"`
		} `json:"current"`
		Hourly struct {
			Time          []string   `json:"time"`
			Temperature   []*float64 `json:"temperature_2m"`
			Precipitation []*float64 `json:"precipitation"`
			Probability   []*float64 `json:"precipitation_probability"`
			IsDay         []*float64 `json:"is_day"`
			Code          []*float64 `json:"weather_code"`
			Apparent      []*float64 `json:"apparent_temperature"`
			WindSpeed     []*float64 `json:"wind_speed_10m"`
			Gusts         []*float64 `json:"wind_gusts_10m"`
			WindDirection []*float64 `json:"wind_direction_10m"`
			UV            []*float64 `json:"uv_index"`
		} `json:"hourly"`
		Daily struct {
			Time          []string   `json:"time"`
			Code          []*float64 `json:"weather_code"`
			Min           []*float64 `json:"temperature_2m_min"`
			Max           []*float64 `json:"temperature_2m_max"`
			Probability   []*float64 `json:"precipitation_probability_max"`
			Sunrise       []*string  `json:"sunrise"`
			Sunset        []*string  `json:"sunset"`
			Precipitation []*float64 `json:"precipitation_sum"`
			Snowfall      []*float64 `json:"snowfall_sum"`
			WindSpeed     []*float64 `json:"wind_speed_10m_max"`
			Gusts         []*float64 `json:"wind_gusts_10m_max"`
			WindDirection []*float64 `json:"wind_direction_10m_dominant"`
			UV            []*float64 `json:"uv_index_max"`
			Sunshine      []*float64 `json:"sunshine_duration"`
			ApparentMin   []*float64 `json:"apparent_temperature_min"`
			ApparentMax   []*float64 `json:"apparent_temperature_max"`
			Humidity      []*float64 `json:"relative_humidity_2m_mean"`
			Pressure      []*float64 `json:"pressure_msl_mean"`
			Visibility    []*float64 `json:"visibility_mean"`
			Clouds        []*float64 `json:"cloud_cover_mean"`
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
			Gusts: now.Gusts, Pressure: now.Pressure, Clouds: now.Clouds, DewPoint: now.DewPoint,
			Visibility: now.Visibility, UV: now.UV,
		},
		Hourly: []Hour{}, Daily: []Day{},
	}
	hours := answer.Hourly
	for i, t := range hours.Time[:min(len(hours.Time), forecastHours)] {
		f.Hourly = append(f.Hourly, Hour{
			Time: t, Condition: condition(at(hours.Code, i)), Day: isDay(at(hours.IsDay, i)),
			Temperature: at(hours.Temperature, i), Precipitation: at(hours.Precipitation, i),
			Probability: at(hours.Probability, i), Apparent: at(hours.Apparent, i),
			WindSpeed: at(hours.WindSpeed, i), Gusts: at(hours.Gusts, i),
			WindDirection: at(hours.WindDirection, i), UV: at(hours.UV, i),
		})
	}
	days := answer.Daily
	for i, date := range days.Time[:min(len(days.Time), forecastDays)] {
		day := Day{
			Date: date, Condition: condition(at(days.Code, i)),
			Min: at(days.Min, i), Max: at(days.Max, i), Probability: at(days.Probability, i),
			Precipitation: at(days.Precipitation, i), Snowfall: at(days.Snowfall, i),
			WindSpeed: at(days.WindSpeed, i), Gusts: at(days.Gusts, i),
			WindDirection: at(days.WindDirection, i), UV: at(days.UV, i), Sunshine: at(days.Sunshine, i),
			ApparentMin: at(days.ApparentMin, i), ApparentMax: at(days.ApparentMax, i),
			Humidity: at(days.Humidity, i), Pressure: at(days.Pressure, i),
			Visibility: at(days.Visibility, i), Clouds: at(days.Clouds, i),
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

// air asks for the air now, and for the index of each hour by its time.
func (c client) air(ctx context.Context, p Place) (*Air, map[string]*float64, error) {
	var answer struct {
		Current struct {
			Time    string   `json:"time"`
			AQI     *float64 `json:"european_aqi"`
			PM25    *float64 `json:"pm2_5"`
			PM10    *float64 `json:"pm10"`
			NO2     *float64 `json:"nitrogen_dioxide"`
			Ozone   *float64 `json:"ozone"`
			Alder   *float64 `json:"alder_pollen"`
			Birch   *float64 `json:"birch_pollen"`
			Grass   *float64 `json:"grass_pollen"`
			Mugwort *float64 `json:"mugwort_pollen"`
			Olive   *float64 `json:"olive_pollen"`
			Ragweed *float64 `json:"ragweed_pollen"`
		} `json:"current"`
		Hourly struct {
			Time []string   `json:"time"`
			AQI  []*float64 `json:"european_aqi"`
		} `json:"hourly"`
	}
	// The place is told as for the forecast.
	params := query(p)
	for _, name := range []string{"daily", "forecast_hours"} {
		params.Del(name)
	}
	params.Set("current", "european_aqi,pm2_5,pm10,nitrogen_dioxide,ozone,"+
		"alder_pollen,birch_pollen,grass_pollen,mugwort_pollen,olive_pollen,ragweed_pollen")
	params.Set("hourly", "european_aqi")
	if err := c.get(ctx, c.airURL+"?"+params.Encode(), &answer); err != nil {
		return nil, nil, err
	}
	now := answer.Current
	if now.Time == "" {
		return nil, nil, errors.New("incomplete air quality")
	}
	air := &Air{AQI: now.AQI, PM25: now.PM25, PM10: now.PM10, NO2: now.NO2, Ozone: now.Ozone, Pollens: []Pollen{}}
	for _, pollen := range []struct {
		kind  string
		level *float64
	}{
		{"alder", now.Alder}, {"birch", now.Birch}, {"grass", now.Grass},
		{"mugwort", now.Mugwort}, {"olive", now.Olive}, {"ragweed", now.Ragweed},
	} {
		if pollen.level != nil && *pollen.level > 0 {
			air.Pollens = append(air.Pollens, Pollen{Kind: pollen.kind, Level: *pollen.level})
		}
	}
	slices.SortStableFunc(air.Pollens, func(a, b Pollen) int { return cmp.Compare(b.Level, a.Level) })
	hourly := map[string]*float64{}
	for i, t := range answer.Hourly.Time {
		hourly[t] = at(answer.Hourly.AQI, i)
	}
	return air, hourly, nil
}

// addAir completes a forecast that nothing else reads yet.
func addAir(f *Forecast, air *Air, hourly map[string]*float64) {
	f.Air = air
	for i := range f.Hourly {
		f.Hourly[i].AQI = hourly[f.Hourly[i].Time]
	}
	for i := range f.Daily {
		day := &f.Daily[i]
		for t, aqi := range hourly {
			if aqi != nil && strings.HasPrefix(t, day.Date+"T") && (day.AQI == nil || *aqi > *day.AQI) {
				day.AQI = aqi
			}
		}
	}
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
