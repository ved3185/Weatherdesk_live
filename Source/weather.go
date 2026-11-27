package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type place struct {
	Name      string  `json:"name"`
	Region    string  `json:"admin1"`
	Country   string  `json:"country"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

func (p place) String() string {
	parts := []string{p.Name}
	for _, name := range []string{p.Region, p.Country} {
		if name != "" && name != parts[len(parts)-1] {
			parts = append(parts, name)
		}
	}
	return strings.Join(parts, ", ")
}

type conditions struct {
	Epoch       int64    `json:"time"`
	Interval    float64  `json:"interval"`
	Code        *int     `json:"weather_code"`
	Day         int      `json:"is_day"`
	Temperature float64  `json:"temperature_2m"`
	Rain        float64  `json:"rain"`
	Showers     float64  `json:"showers"`
	Snow        float64  `json:"snowfall"`
	Total       float64  `json:"precipitation"`
	CloudCover  *float64 `json:"cloud_cover"`
	Gusts       float64  `json:"wind_gusts_10m"`
	Wind        float64  `json:"wind_speed_10m"`
	Direction   float64  `json:"wind_direction_10m"`
	Reported    time.Time
	LocalMonth  time.Month
}

type atmosphere struct {
	sun, clouds, mist, storm, frost, night float64
}

func (a atmosphere) visible() bool { return a != (atmosphere{}) }

type scene struct {
	atmosphere
	name                     string
	snow, rain, hail, leaves float64
	windX, gusts             float64
	drizzle, snowGrains      bool
	bolt                     bool
}

func (s scene) animated() bool {
	return s.snow+s.rain+s.hail+s.leaves+s.gusts > 0 || (s.storm > 0 && s.bolt)
}

var weatherClient = &http.Client{Timeout: 12 * time.Second}

func getJSON(ctx context.Context, endpoint string, query url.Values, response any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+query.Encode(), nil)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", "Weatherdesk/1.3")
	result, err := weatherClient.Do(request)
	if err != nil {
		return err
	}
	defer result.Body.Close()
	if result.StatusCode != http.StatusOK {
		return fmt.Errorf("weather service returned HTTP %d", result.StatusCode)
	}
	return json.NewDecoder(result.Body).Decode(response)
}

func findPlaces(ctx context.Context, term string) ([]place, error) {
	query := url.Values{"name": {term}, "count": {"10"}, "language": {"en"}}
	var result struct{ Results []place }
	err := getJSON(ctx, "https://geocoding-api.open-meteo.com/v1/search", query, &result)
	return result.Results, err
}

func currentWeather(ctx context.Context, location place) (conditions, error) {
	query := url.Values{
		"latitude":   {strconv.FormatFloat(location.Latitude, 'f', 4, 64)},
		"longitude":  {strconv.FormatFloat(location.Longitude, 'f', 4, 64)},
		"timezone":   {"auto"},
		"timeformat": {"unixtime"},
		"current":    {"temperature_2m,is_day,precipitation,rain,showers,snowfall,weather_code,cloud_cover,wind_speed_10m,wind_gusts_10m,wind_direction_10m"},
	}
	var result struct {
		Offset  int        `json:"utc_offset_seconds"`
		Current conditions `json:"current"`
	}
	if err := getJSON(ctx, "https://api.open-meteo.com/v1/forecast", query, &result); err != nil {
		return conditions{}, err
	}
	c := result.Current
	if c.Epoch <= 0 || c.Code == nil {
		return conditions{}, errors.New("weather service omitted the current conditions")
	}
	c.Reported = time.Unix(c.Epoch, 0).In(time.FixedZone("local weather", result.Offset))
	c.LocalMonth = c.Reported.Month()
	return c, nil
}

func clamp(value, low, high float64) float64 {
	return math.Min(high, math.Max(low, value))
}

type intensity struct{ low, high float64 }

func (band intensity) at(rate, strongRate float64) float64 {
	if band.high == 0 {
		if rate <= 0 {
			return 0
		}
		return clamp(math.Sqrt(rate/strongRate), .10, 1)
	}
	if rate <= 0 {
		return band.low
	}
	return band.low + (band.high-band.low)*math.Sqrt(clamp(rate/strongRate, 0, 1))
}

var (
	lightRain = intensity{.21, .39}
	rainfall  = intensity{.43, .73}
	heavyRain = intensity{.77, 1}
	flurries  = intensity{.17, .35}
	snowfall  = intensity{.41, .74}
	heavySnow = intensity{.80, 1}
)

type weatherKind struct {
	name       string
	rain, snow intensity
	atmosphere
	hail                float64
	drizzle, snowGrains bool
}

// Open-Meteo weather interpretation codes, including model-specific 97.
var weatherKinds = map[int]weatherKind{
	0:  {name: "Clear sky", atmosphere: atmosphere{sun: .93}},
	1:  {name: "Mainly clear", atmosphere: atmosphere{sun: .69, clouds: .11}},
	2:  {name: "Partly cloudy", atmosphere: atmosphere{sun: .42, clouds: .36}},
	3:  {name: "Overcast", atmosphere: atmosphere{clouds: .80}},
	45: {name: "Fog", atmosphere: atmosphere{mist: .78}},
	48: {name: "Freezing fog", atmosphere: atmosphere{mist: .87, frost: .56}},
	51: {name: "Light drizzle", rain: intensity{.12, .23}, drizzle: true},
	53: {name: "Moderate drizzle", rain: intensity{.25, .39}, drizzle: true},
	55: {name: "Dense drizzle", rain: intensity{.45, .70}, drizzle: true},
	56: {name: "Light freezing drizzle", rain: intensity{.16, .29}, atmosphere: atmosphere{frost: .38}, drizzle: true},
	57: {name: "Dense freezing drizzle", rain: intensity{.44, .72}, atmosphere: atmosphere{frost: .72}, drizzle: true},
	61: {name: "Light rain", rain: lightRain},
	63: {name: "Moderate rain", rain: rainfall},
	65: {name: "Heavy rain", rain: heavyRain},
	66: {name: "Light freezing rain", rain: lightRain, atmosphere: atmosphere{frost: .50}},
	67: {name: "Heavy freezing rain", rain: heavyRain, atmosphere: atmosphere{frost: .93}},
	71: {name: "Light snow", snow: flurries},
	73: {name: "Moderate snow", snow: snowfall},
	75: {name: "Heavy snow", snow: heavySnow},
	77: {name: "Snow grains", snow: intensity{.26, .48}, snowGrains: true},
	80: {name: "Light rain showers", rain: lightRain, atmosphere: atmosphere{clouds: .31}},
	81: {name: "Moderate rain showers", rain: rainfall, atmosphere: atmosphere{clouds: .49}},
	82: {name: "Violent rain showers", rain: intensity{.93, 1}, atmosphere: atmosphere{clouds: .90}},
	85: {name: "Light snow showers", snow: flurries, atmosphere: atmosphere{clouds: .30}},
	86: {name: "Heavy snow showers", snow: heavySnow, atmosphere: atmosphere{clouds: .63}},
	95: {name: "Thunderstorm", atmosphere: atmosphere{storm: .61}},
	96: {name: "Thunderstorm with light hail", atmosphere: atmosphere{storm: .64}, hail: .38},
	97: {name: "Heavy thunderstorm", atmosphere: atmosphere{storm: 1}},
	99: {name: "Thunderstorm with heavy hail", atmosphere: atmosphere{storm: 1}, hail: .92},
}

func weatherScene(c conditions, latitude float64, seasonal, lightning bool) scene {
	code := -1
	if c.Code != nil {
		code = *c.Code
	}
	kind, known := weatherKinds[code]
	s := scene{atmosphere: kind.atmosphere, name: kind.name, hail: kind.hail,
		bolt: lightning && kind.storm > 0, drizzle: kind.drizzle, snowGrains: kind.snowGrains}
	if !known {
		s.name = "Current weather"
	}
	if c.Day == 0 && s.sun > 0 {
		s.night = s.sun * .65
		s.sun = 0
		if code <= 1 {
			s.name = "Clear night"
		}
	}
	if c.CloudCover != nil && s.clouds > 0 {
		s.clouds = .7*s.clouds + .3*clamp(*c.CloudCover/100, 0, 1)
	}

	interval := c.Interval
	if interval <= 0 {
		interval = 900
	}
	perHour := 3600 / math.Max(60, interval)
	rain := (c.Rain + c.Showers) * perHour
	snow := c.Snow * perHour
	// Total precipitation can stand in for a missing split only when the code identifies liquid rain.
	if kind.rain.low > 0 && rain == 0 && snow == 0 {
		rain = c.Total * perHour
	}
	s.rain = kind.rain.at(rain, 12)
	s.snow = kind.snow.at(snow, 3.2)
	if s.rain+s.snow+s.hail > 0 {
		s.sun, s.night = 0, 0
		if kind.storm == 0 && kind.frost == 0 {
			switch {
			case s.rain > 0 && s.snow > 0:
				s.name = "Rain and snow"
			case kind.snow.low == 0 && s.snow > 0:
				s.name = "Snow"
			case kind.rain.low == 0 && s.rain > 0:
				s.name = "Rain"
			}
		}
	}

	wind := math.Max(c.Wind, c.Gusts*.80)
	s.windX = clamp(-math.Sin(c.Direction*math.Pi/180)*wind/35, -1.7, 1.7)
	if s.storm > 0 {
		s.storm = max(s.storm, .88)
		s.rain = max(s.rain, .93)
		s.gusts = 1
		direction := s.windX
		if math.Abs(direction) < .08 {
			direction = 1
		}
		s.windX = math.Copysign(max(1.45, math.Abs(s.windX)), direction)
	} else if wind >= 36 {
		s.name += " · windy"
		if s.rain+s.snow+s.hail == 0 {
			s.gusts = clamp((wind-28)/43, .22, 1)
		}
	}
	autumn := c.LocalMonth >= time.September && c.LocalMonth <= time.November
	if latitude < 0 {
		autumn = c.LocalMonth >= time.March && c.LocalMonth <= time.May
	}
	if seasonal && autumn && s.rain+s.snow+s.hail+s.storm == 0 {
		s.leaves = clamp(.20+wind/57, .20, .88)
	}
	return s
}

func makePreviews() []scene {
	codes := []int{71, 73, 75, 85, 86, 77, 61, 63, 65, 80, 81, 82, 51, 53, 55, 56, 57, 66, 67,
		95, 96, 97, 99, 0, 1, 2, 3, 45, 48}
	previews := make([]scene, 0, len(codes)+4)
	for _, code := range codes {
		c := conditions{Code: &code, Day: 1, Interval: 900, Wind: 13, Direction: 250}
		if weatherKinds[code].storm > 0 {
			c.Showers, c.Wind = 1.9, 30
		}
		s := weatherScene(c, 43, false, true)
		if code == 0 {
			s.name = "Sunny"
		}
		previews = append(previews, s)
	}
	clear := 0
	for _, c := range []conditions{
		{Code: &clear},
		{Code: &clear, Day: 1, Wind: 48, Gusts: 69, Direction: 270},
		{Code: &clear, Day: 1, Wind: 14, Snow: .13, Rain: .24},
	} {
		previews = append(previews, weatherScene(c, 43, false, true))
	}
	previews[len(previews)-2].name = "Windy"
	return append(previews, scene{name: "Autumn leaves", leaves: .68, windX: .39, atmosphere: atmosphere{sun: .30}})
}

var previewScenes = makePreviews()

const previewDuration = 45 * time.Second
const maxWeatherAge = time.Hour

func durationForPreview(s scene) time.Duration {
	if s.snow+s.leaves > 0 {
		return 3 * time.Minute
	}
	return previewDuration
}

func chooseScene(now, previewEnds time.Time, preview int, live conditions, ready bool, location place,
	seasonal, lightning bool) scene {
	if preview >= 0 && now.Before(previewEnds) {
		s := previewScenes[preview]
		s.bolt = s.bolt && lightning
		return s
	}
	if !ready || now.Sub(live.Reported) >= maxWeatherAge {
		return scene{}
	}
	return weatherScene(live, location.Latitude, seasonal, lightning)
}

func weatherRefreshDue(now, last time.Time, failed bool) bool {
	interval := 5 * time.Minute
	if failed {
		interval = time.Minute
	}
	return !now.Before(last.Add(interval))
}
