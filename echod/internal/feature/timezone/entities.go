package timezone

import (
	"log/slog"
	"strings"

	esphome "github.com/ygelfand/go-esphome-device"

	"github.com/HuskerMinion/techo5/echod/internal/config"
)

// The zone and the time server as entities, so Home Assistant and a second API client can set what the
// setup page sets, without it.
//
// Time zone is a zone name ("Europe/Vienna") or a POSIX rule, chosen on the device as the setup page and
// the screen choose one; empty gives the zone back to Home Assistant (Follow). It reads empty while it
// follows Home Assistant, so a client that set nothing sees nothing set. A new zone restarts the daemon
// (apply), and the connection with it; the same zone again changes nothing.
//
// Time server is the setup page's time server: a name or an address, empty for the internet's only.

var (
	zoneText = &esphome.Text{
		Base: esphome.Base{
			ObjectID: "time_zone",
			Name:     "Time zone",
			Icon:     "mdi:map-clock",
			Category: esphome.CategoryConfig,
		},
		MaxLength: 64,
	}
	serverText = &esphome.Text{
		Base: esphome.Base{
			ObjectID: "time_server",
			Name:     "Time server",
			Icon:     "mdi:clock-check-outline",
			Category: esphome.CategoryConfig,
		},
		MaxLength: 253,
	}
)

// The commands are wired here rather than above: they publish to the same entities, which a variable's
// own initializer may not refer back to.
func init() {
	zoneText.OnCommand = setZone
	serverText.OnCommand = setServer
}

// Entities is the time zone, and the time server where this device's ntpd can be told one.
func (z *Zone) Entities() []esphome.Entity {
	if ServerSettable {
		return []esphome.Entity{zoneText, serverText}
	}
	return []esphome.Entity{zoneText}
}

// Restore shows the zone and the server saved on userdata.
func (z *Zone) Restore(config.Config) { publish() }

// publish shows what is in force, after a change from anywhere: Home Assistant, the setup page, the
// screen.
func publish() {
	zoneText.Set(chosenZone())
	serverText.Set(Server())
}

// chosenZone is the zone chosen on the device, empty while Home Assistant's is followed.
func chosenZone() string {
	if !shared.SetHere() {
		return ""
	}
	return shared.Current()
}

func setZone(v string) {
	v = strings.TrimSpace(v)
	var err error
	switch {
	case v == "":
		err = shared.Follow()
	case v == chosenZone():
		// chosen already: nothing to write, and no restart
	default:
		err = shared.Choose(v)
	}
	if err != nil {
		slog.Warn("time zone from the API not applied", "zone", v, "err", err)
	}
	publish()
}

func setServer(v string) {
	if err := SetServer(v); err != nil {
		slog.Warn("time server from the API not saved", "server", v, "err", err)
	}
	publish()
}
