package home

import (
	"log/slog"

	esphome "github.com/ygelfand/go-esphome-device"

	"github.com/HuskerMinion/techo5/echod/internal/config"
)

// Temperature units as an entity: the setup page's choice beside the place (config.Home.Units), so Home
// Assistant and a second API client can set it too. Automatic is Fahrenheit in the U.S. and Celsius
// elsewhere (config.Home.Fahrenheit).

const (
	unitsAuto       = "Automatic"
	unitsCelsius    = "Celsius"
	unitsFahrenheit = "Fahrenheit"
)

var unitsSel = &esphome.Select{
	Base: esphome.Base{
		ObjectID: "temperature_units",
		Name:     "Temperature units",
		Icon:     "mdi:thermometer",
		Category: esphome.CategoryConfig,
	},
	Options: []string{unitsAuto, unitsCelsius, unitsFahrenheit},
}

func init() { unitsSel.OnCommand = setUnits }

// unitsOption is the select's value for what is saved.
func unitsOption(u string) string {
	switch u {
	case config.UnitsC:
		return unitsCelsius
	case config.UnitsF:
		return unitsFahrenheit
	}
	return unitsAuto
}

// optionUnits is what an option saves, and whether it is one.
func optionUnits(v string) (string, bool) {
	switch v {
	case unitsAuto:
		return "", true
	case unitsCelsius:
		return config.UnitsC, true
	case unitsFahrenheit:
		return config.UnitsF, true
	}
	return "", false
}

func setUnits(v string) {
	u, ok := optionUnits(v)
	if ok && u != config.Get().Home.Units {
		if err := config.Set().Home().Units(u); err != nil {
			slog.Error("saving a setting failed", "setting", unitsSel.ObjectID, "err", err)
		} else {
			slog.Info("setting changed", "setting", unitsSel.ObjectID, "units", v)
			shared.wake() // the weather is fetched again in the new units
		}
	}
	publishUnits()
}

// publishUnits shows the units saved, after a change from anywhere (Poke is the setup page's).
func publishUnits() { unitsSel.Set(unitsOption(config.Get().Home.Units)) }
