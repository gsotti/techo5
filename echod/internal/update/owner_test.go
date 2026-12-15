package update

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// An owner's server, on a build that has one, is asked before the channel: its signed manifest is the
// answer; its 404 hands the question to the channel; anything else (unreachable, unsigned, signed by
// another key or for something else) fails the check rather than letting the release in.
func TestTheOwnersServerIsAskedFirst(t *testing.T) {
	ownerSeed, ownerPub := testKey(t)
	releaseSeed, releasePub := testKey(t)
	hash := strings.Repeat("a", 64)
	manifest := func(v string) []byte {
		return fmt.Appendf(nil, `{"version":%q,"binaries":{%q:{"url":"http://x/echod","sha256":%q,"size":1}}}`, v, arch, hash)
	}

	ownerBody := manifest("1.0.105-sglabs.1")
	ownerSig, _ := SignOwner(ownerBody, ownerSeed)
	ownerStatus := http.StatusOK
	releaseBody := manifest("1.0.106")
	releaseSig, _ := Sign(releaseBody, releaseSeed)

	mux := http.NewServeMux()
	mux.HandleFunc("/fetch/firmware/"+arch+"/manifest.json", func(w http.ResponseWriter, _ *http.Request) {
		if ownerStatus != http.StatusOK {
			w.WriteHeader(ownerStatus)
			return
		}
		_, _ = w.Write(ownerBody)
	})
	mux.HandleFunc("/fetch/firmware/"+arch+"/manifest.json.sig", func(w http.ResponseWriter, _ *http.Request) {
		if ownerSig == "" {
			http.NotFound(w, nil)
			return
		}
		_, _ = w.Write([]byte(ownerSig))
	})
	mux.HandleFunc("/release/manifest.json", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(releaseBody) })
	mux.HandleFunc("/release/manifest.json.sig", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(releaseSig)) })
	srv := httptest.NewServer(mux)
	defer srv.Close()

	restore := []any{releaseKey, ownerKey, ownerURL, clockSet, channelURL}
	t.Cleanup(func() {
		releaseKey, ownerKey, ownerURL = restore[0].(string), restore[1].(string), restore[2].(string)
		clockSet, channelURL = restore[3].(func() bool), restore[4].(func(Channel) string)
	})
	releaseKey, ownerKey, ownerURL = releasePub, ownerPub, srv.URL+"/"
	clockSet = func() bool { return true }
	channelURL = func(Channel) string { return srv.URL + "/release/manifest.json" }

	fetch := func() (Manifest, error) { return Fetch(context.Background(), Stable) }

	if m, err := fetch(); err != nil || m.Version != "1.0.105-sglabs.1" {
		t.Fatalf("the owner's build: %q, %v", m.Version, err)
	}

	ownerStatus = http.StatusNotFound
	if m, err := fetch(); err != nil || m.Version != "1.0.106" {
		t.Fatalf("nothing on the owner's server should leave it to the channel: %q, %v", m.Version, err)
	}

	ownerStatus = http.StatusBadGateway
	if m, err := fetch(); err == nil {
		t.Errorf("an owner's server that fails let %q in", m.Version)
	}

	ownerStatus = http.StatusOK
	ownerSig = ""
	if _, err := fetch(); err == nil || errors.Is(err, ErrNotFound) {
		t.Errorf("an unsigned owner's manifest: %v", err)
	}

	ownerSig, _ = Sign(ownerBody, ownerSeed) // the bare bytes, not over OwnerDomain
	if _, err := fetch(); err == nil {
		t.Error("an owner's signature made without its domain was taken")
	}

	ownerSig, _ = SignOwner(ownerBody, releaseSeed)
	if _, err := fetch(); err == nil {
		t.Error("an owner's manifest signed by another key was taken")
	}

	// A build without an owner never asks one.
	ownerKey = ""
	if m, err := fetch(); err != nil || m.Version != "1.0.106" {
		t.Fatalf("a build without an owner: %q, %v", m.Version, err)
	}
	if OwnerManifestURL() != "" {
		t.Error("a build without an owner names a URL")
	}
}
