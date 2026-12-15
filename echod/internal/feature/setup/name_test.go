package setup

import (
	"testing"

	"github.com/HuskerMinion/techo5/echod/internal/config"
)

// Device name renames through rename: a new name goes to it and is shown; the name the device already
// has, or one rename refuses, changes nothing and shows the name the device has.
func TestTheDeviceNameEntityRenames(t *testing.T) {
	config.Started(config.Device{Name: "Kitchen"})
	var asked []string
	answer := ""
	restore := renameTo
	t.Cleanup(func() { renameTo = restore })
	renameTo = func(to string, ack bool) string {
		if !ack {
			t.Error("the API rename did not acknowledge")
		}
		asked = append(asked, to)
		return answer
	}

	setName("  Kitchen ")
	if len(asked) != 0 || nameText.Get() != "Kitchen" {
		t.Errorf("the same name: asked %v, shows %q", asked, nameText.Get())
	}

	setName(" Office ")
	if len(asked) != 1 || asked[0] != "Office" || nameText.Get() != "Office" {
		t.Errorf("a new name: asked %v, shows %q", asked, nameText.Get())
	}

	answer = "too long"
	setName("Something refused")
	if nameText.Get() != "Kitchen" {
		t.Errorf("a refused name left %q showing", nameText.Get())
	}
}
