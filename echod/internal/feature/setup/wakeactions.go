package setup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	esphome "github.com/ygelfand/go-esphome-device"

	"github.com/HuskerMinion/techo5/echod/internal/feature/wakeword"
	"github.com/HuskerMinion/techo5/echod/internal/lib/wake"
)

// The wake words of the owner's own as actions, so Home Assistant or a second API client (a fleet
// controller) can do what the page's Wake words card does without the page: add one, take one away,
// take away a stock word, put the stock words back.
//
// A model does not fit in an action: one message on the encrypted link is a noise frame, at most 64 KB,
// and a model may be a megabyte. So wake_word_install is given where to fetch the .json and the .tflite
// from, and the device fetches them, held to the page's limits and checks (wake.Lib AddOwn). The caller
// serves them for as long as it takes, at addresses only it knows.
//
// An action runs on its connection's own goroutine, which reads nothing else meanwhile: the fetch is
// bounded (fetchWithin) so a slow server cannot hold the link past the client's keepalive.

// fetchWithin is how long the two files may take together.
var fetchWithin = 20 * time.Second

// fetchClient fetches the files; a test swaps it.
var fetchClient = &http.Client{
	Timeout: fetchWithin,
	// A redirect could send the fetch somewhere the caller never named.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (f *Feature) wakeActions() []*esphome.Action {
	return []*esphome.Action{
		{
			Name:        "wake_word_install",
			Description: "Add a wake word of your own (a microWakeWord model): the device fetches its .json and .tflite from the two addresses, as if sent from the setup page",
			Args: []esphome.Arg{
				{Name: "manifest_url", Type: esphome.ArgString, Description: "http(s) address of the model's .json"},
				{Name: "model_url", Type: esphome.ArgString, Description: "http(s) address of the model's .tflite"},
			},
			Run: func(c esphome.Call) (any, error) {
				ctx, cancel := context.WithTimeout(context.Background(), fetchWithin)
				defer cancel()
				manifest, err := fetch(ctx, c.String("manifest_url"), wake.MaxOwnManifest)
				if err != nil {
					return nil, fmt.Errorf("the .json: %w", err)
				}
				model, err := fetch(ctx, c.String("model_url"), wake.MaxOwnModel)
				if err != nil {
					return nil, fmt.Errorf("the .tflite: %w", err)
				}
				// As the page keeps one (wakeword.Keep): replaced in place while a slot listens for it,
				// and Home Assistant asked again only when something changed.
				kept, err := wakeword.Keep(models(), manifest, model)
				if err != nil {
					slog.Warn("wake word from the API refused", "err", err)
					return nil, err
				}
				m := kept.Model
				slog.Info("wake word added from the API", "id", m.ID, "phrase", m.Phrase, "replaced", kept.Replaced)
				return map[string]any{"id": m.ID, "phrase": m.Phrase, "replaced": kept.Replaced}, nil
			},
			Answers: true,
		},
		{
			Name:        "wake_word_remove",
			Description: "Remove a wake word of your own, by id; one a slot listens for stays until another is chosen",
			Args:        []esphome.Arg{{Name: "id", Type: esphome.ArgString, Description: "The wake word's id"}},
			Run: func(c esphome.Call) (any, error) {
				if err := models().RemoveOwn(c.String("id"), listening); err != nil {
					return nil, err
				}
				whenIdle.ask()
				return nil, nil
			},
		},
		{
			Name:        "wake_word_remove_stock",
			Description: "Remove a wake word the image carried, by id, until the stock words are put back",
			Args:        []esphome.Arg{{Name: "id", Type: esphome.ArgString, Description: "The wake word's id"}},
			Run: func(c esphome.Call) (any, error) {
				if err := models().RemoveStock(c.String("id"), listening); err != nil {
					return nil, err
				}
				whenIdle.ask()
				return nil, nil
			},
		},
		{
			Name:        "wake_word_restore_stock",
			Description: "Put back every wake word the image carried that was removed",
			Run: func(esphome.Call) (any, error) {
				if msg := restoreStockWakeWords(); msg != "" {
					return nil, errors.New(msg)
				}
				return nil, nil
			},
		},
	}
}

// fetch reads one file of at most limit bytes from an http or https address.
func fetch(ctx context.Context, raw string, limit int) ([]byte, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("not an http or https address")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := fetchClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the server answered %s", resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(b) > limit {
		return nil, fmt.Errorf("bigger than %d KB", limit>>10)
	}
	return b, nil
}
