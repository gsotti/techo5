package setup

import (
	"log/slog"
	"strings"

	esphome "github.com/ygelfand/go-esphome-device"

	"github.com/HuskerMinion/techo5/echod/internal/config"
)

// The device's name as an entity, so Home Assistant and a second API client rename the device itself
// rather than only their own label for it, which the device would announce again at its next start.
// It is rename, as the setup page does it: the same checks, the name written to the state partition,
// and the daemon restarted to announce it. Setting the name it already has changes nothing; a name
// rename refuses leaves the entity showing the name the device has.
var nameText = &esphome.Text{
	Base: esphome.Base{
		ObjectID: "device_name",
		Name:     "Device name",
		Icon:     "mdi:rename",
		Category: esphome.CategoryConfig,
	},
	MaxLength: nameLimit,
}

func init() { nameText.OnCommand = setName }

// renameTo is rename, a variable so a test can stand in for the write and the restart.
var renameTo = rename

func setName(to string) {
	to = strings.TrimSpace(to)
	have := config.Get().Device.Name
	if to == have {
		nameText.Set(have)
		return
	}
	if msg := renameTo(to, true); msg != "" {
		slog.Warn("rename from the API refused", "to", to, "why", msg)
		nameText.Set(have)
		return
	}
	slog.Warn("device renamed from the API; restarting to announce it", "from", have, "to", to)
	nameText.Set(to)
}
