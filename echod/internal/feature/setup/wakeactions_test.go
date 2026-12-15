package setup

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/lib/wake"
)

// A wake word added through the API: the device fetches the two files from where it is told, held to the
// page's limits, and keeps the model as the page would; the remove actions take it away again.
func TestAWakeWordIsInstalledByTheAction(t *testing.T) {
	config.Use(filepath.Join(t.TempDir(), "state.json"))
	dir := ownModels(t)
	var reconnects atomic.Int32
	was := whenIdle
	whenIdle = &idleReconnect{busy: func() bool { return false }, emit: func() { reconnects.Add(1) }, look: time.Millisecond}
	t.Cleanup(func() { whenIdle = was })

	model := stopModel(t)
	manifest := `{"type":"micro","wake_word":"Hey Computer","micro":{"sliding_window_size":5,"feature_step_size":10}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/m.json":
			w.Write([]byte(manifest))
		case "/m.tflite":
			w.Write([]byte(model))
		case "/huge.tflite":
			w.Write([]byte(strings.Repeat("x", wake.MaxOwnModel+1)))
		case "/away":
			http.Redirect(w, r, "/m.tflite", http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	f := build()
	install := action(f, "wake_word_install")
	if install == nil || !install.Answers || action(f, "wake_word_remove") == nil ||
		action(f, "wake_word_remove_stock") == nil || action(f, "wake_word_restore_stock") == nil {
		t.Fatal("the wake word actions are not all there")
	}
	run := func(manifestURL, modelURL string) (any, error) {
		return install.Run(call(t, map[string]any{"manifest_url": manifestURL, "model_url": modelURL}))
	}

	for name, urls := range map[string][2]string{
		"not http":       {"file:///etc/passwd", srv.URL + "/m.tflite"},
		"no such file":   {srv.URL + "/m.json", srv.URL + "/gone"},
		"too big":        {srv.URL + "/m.json", srv.URL + "/huge.tflite"},
		"redirected":     {srv.URL + "/m.json", srv.URL + "/away"},
		"not a model":    {srv.URL + "/m.json", srv.URL + "/m.json"},
		"empty manifest": {"", srv.URL + "/m.tflite"},
	} {
		if _, err := run(urls[0], urls[1]); err == nil {
			t.Errorf("%s: installed", name)
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) > 1 {
		t.Fatalf("kept %d files from refused installs", len(entries)-1)
	}

	got, err := run(srv.URL+"/m.json", srv.URL+"/m.tflite")
	if err != nil {
		t.Fatalf("a good model: %v", err)
	}
	if a, _ := got.(map[string]any); a["id"] != "hey_computer" || a["phrase"] != "Hey Computer" {
		t.Errorf("answer %v", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "hey_computer.tflite")); err != nil {
		t.Error(err)
	}
	for range 1000 {
		if reconnects.Load() > 0 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if reconnects.Load() != 1 {
		t.Errorf("reconnected %d times, want once so a client sees the new word", reconnects.Load())
	}

	if _, err := action(f, "wake_word_remove").Run(call(t, map[string]any{"id": "hey_computer"})); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "hey_computer.tflite")); !os.IsNotExist(err) {
		t.Error("the model is still there after remove")
	}
	if _, err := action(f, "wake_word_remove").Run(call(t, map[string]any{"id": "okay_nabu"})); err == nil {
		t.Error("remove took a stock word as one of the owner's own")
	}
}
