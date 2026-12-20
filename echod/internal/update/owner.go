package update

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// An owner's own update server: a fleet controller that hands its devices builds of its own, signed
// with a key of its own. Both halves are stamped in at build time and are empty in every published
// release, so a release device never asks anyone but its channel:
//
//	go build -ldflags "-X '.../internal/update.ownerKey=<base64 ed25519 public key>'
//	                   -X '.../internal/update.ownerURL=http://controller:8790'"
//
// The URL is compiled in for the reason Channel gives: nothing Home Assistant can set aims a device at
// another server. And what the server sends is believed only with the owner key's signature over
// OwnerDomain and exactly the bytes served, as a release's is with the release key's; plain http is
// therefore enough on the owner's own network.
//
// The owner's server is asked first. A manifest from it is the answer, whatever the channel holds: a
// device running the owner's build is not offered the release it was built to replace. The server
// saying it has nothing for this device (404) hands the question to the channel as before. A server
// that cannot be reached, or answers with anything unsigned or malformed, is a failed check and not a
// reason to ask the channel: a controller being restarted must not let the release overwrite the
// owner's build on a device installing updates on its own.
var (
	ownerKey string
	ownerURL string
)

// OwnerDomain is what the owner's signature is made over, ahead of the manifest's bytes, so a
// signature made by that key for anything else never verifies as a manifest.
const OwnerDomain = "TECHO5 owner manifest v1\n"

// HasOwner is whether this build asks an owner's server for updates before its channel.
func HasOwner() bool { return ownerKey != "" && ownerURL != "" }

// OwnerManifestURL is where this device's manifest is on the owner's server: one per architecture,
// as a release's binaries are keyed.
func OwnerManifestURL() string {
	if !HasOwner() {
		return ""
	}
	return strings.TrimSuffix(ownerURL, "/") + "/fetch/firmware/" + arch + "/manifest.json"
}

// SignOwner is Sign for an owner's manifest, over OwnerDomain and the manifest (the tests; the
// controller signs the same way).
func SignOwner(manifest []byte, seed string) (string, error) {
	return Sign(append([]byte(OwnerDomain), manifest...), seed)
}

// fetchOwner is Fetch from the owner's server. errNoOwnerBuild is its saying it has nothing for this
// device, the only answer that lets the channel be asked.
func fetchOwner(ctx context.Context) (Manifest, error) {
	var m Manifest
	url := OwnerManifestURL()
	body, err := get(ctx, url, maxManifest)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return m, errNoOwnerBuild
		}
		return m, fmt.Errorf("update: the owner's server: %w", err)
	}
	sig, err := get(ctx, url+".sig", 1<<10)
	if err != nil {
		// Not wrapped: a manifest without its signature is a failure, never "nothing here".
		return m, fmt.Errorf("update: the owner's manifest has no signature: %v", err)
	}
	if err := verify(append([]byte(OwnerDomain), body...), sig, ownerKey); err != nil {
		return m, fmt.Errorf("update: the owner's manifest: %w", err)
	}
	if err := decodeManifest(body, url, &m); err != nil {
		return m, err
	}
	if err := m.notExpired(); err != nil {
		return Manifest{}, err
	}
	return m, m.Valid()
}

var errNoOwnerBuild = errors.New("update: the owner's server has no build for this device")
