package barcodes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"pos/internal/background"
)

const (
	// findTimeout bounds a whole search. It is less than the frontend's own timeout.
	findTimeout = 8 * time.Second
	// requestTimeout keeps a slow site from using up the time of the others.
	requestTimeout   = 3 * time.Second
	maxResponseBytes = 4 << 20
	// The sites only learn which program asks, and for which barcode.
	userAgent = "POS/1.0"
)

// ErrUnreachable means that no site answered, as without internet.
var ErrUnreachable = errors.New("no site answered")

// Match is what the internet knows about a barcode. What it does not know is empty.
type Match struct {
	Name string
	// NameSource is the site that gave the name, to credit it.
	NameSource  string
	Image       []byte
	ImageSource string
}

// Finder looks for products on the internet.
type Finder struct {
	client *http.Client
	logger *slog.Logger

	mu sync.Mutex
	// pending has the sites that a search has not heard from, by barcode.
	pending map[string][]string
}

func NewFinder(client *http.Client, logger *slog.Logger) *Finder {
	return &Finder{client: client, logger: logger, pending: map[string][]string{}}
}

// Find returns the name and the photo of the product with a barcode, or as much of them
// as the sites know. It returns ErrUnreachable if none of them answers.
func (f *Finder) Find(ctx context.Context, barcode string) (Match, error) {
	barcode = Normalize(barcode)
	if !IsGlobal(barcode) {
		return Match{}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, findTimeout)
	// It also stops the requests that are no longer needed.
	defer cancel()

	defer f.setPending(barcode, nil)
	match, answered, failures := f.search(ctx, barcode)
	err := errors.Join(failures...)
	if !answered {
		return Match{}, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	if err != nil {
		f.logger.Warn("some sites failed to find a product", "barcode", barcode, "error", err)
	}
	return match, nil
}

// ListPending returns the sites that the search of a barcode is waiting for now, in order of preference. It is empty if
// there is no search.
func (f *Finder) ListPending(barcode string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.pending[Normalize(barcode)])
}

func (f *Finder) setPending(barcode string, sites []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(sites) == 0 {
		delete(f.pending, barcode)
		return
	}
	f.pending[barcode] = sites
}

// addPending puts a site before the others.
func (f *Finder) addPending(barcode, site string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pending[barcode] = append([]string{site}, f.pending[barcode]...)
}

func (f *Finder) removePending(barcode, site string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	// The search may have ended without waiting for this one.
	if _, isSearching := f.pending[barcode]; !isSearching {
		return
	}
	f.pending[barcode] = slices.DeleteFunc(f.pending[barcode], func(name string) bool { return name == site })
}

// search asks the sites until it has both the name and the photo. It also returns whether
// any site answered, and what failed.
func (f *Finder) search(ctx context.Context, barcode string) (match Match, answered bool, failures []error) {
	for _, round := range rounds {
		// In the order of the list, so that the result does not depend on which is faster.
		for _, pending := range f.ask(ctx, round, barcode) {
			answer := <-pending
			if answer.err != nil {
				failures = append(failures, fmt.Errorf("%s: %w", answer.site, answer.err))
				continue
			}
			answered = true
			if match.Name == "" && answer.name != "" {
				match.Name, match.NameSource = answer.name, answer.site
			}
			if match.Image == nil && answer.imageURL != "" {
				// Now it waits for the photo of this one.
				f.addPending(barcode, answer.site)
				image, err := fetchImage(ctx, f.client, answer.imageURL)
				f.removePending(barcode, answer.site)
				if err != nil {
					failures = append(failures, fmt.Errorf("photo of %s: %w", answer.site, err))
					continue
				}
				match.Image, match.ImageSource = image, answer.site
			}
			if match.Name != "" && match.Image != nil {
				return match, answered, failures
			}
		}
	}
	return match, answered, failures
}

type answer struct {
	site string
	finding
	err error
}

// ask asks several sites at once. Each one answers in its own channel.
func (f *Finder) ask(ctx context.Context, sites []site, barcode string) []chan answer {
	answers := make([]chan answer, len(sites))
	names := make([]string, len(sites))
	for i, site := range sites {
		names[i] = site.name
	}
	f.setPending(barcode, names)
	for i, site := range sites {
		// With room for the answer, so that it can be left unread.
		answers[i] = make(chan answer, 1)
		go func() {
			var found finding
			err := background.Contain(f.logger, "ask "+site.name, func() (err error) {
				found, err = site.find(ctx, f.client, barcode)
				return err
			})
			f.removePending(barcode, site.name)
			answers[i] <- answer{site.name, found, err}
		}()
	}
	return answers
}

// fetch returns the content of an address, or nil if it does not exist.
func fetch(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", userAgent)
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	if response.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if response.StatusCode/100 != 2 {
		return nil, fmt.Errorf("get %s: %s", url, response.Status)
	}
	content, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", url, err)
	}
	if len(content) > maxResponseBytes {
		return nil, fmt.Errorf("read %s: over %d bytes", url, maxResponseBytes)
	}
	return content, nil
}

// fetchJSON leaves the target as it is if the address does not exist.
func fetchJSON(ctx context.Context, client *http.Client, url string, target any) error {
	content, err := fetch(ctx, client, url)
	if err != nil || content == nil {
		return err
	}
	if err := json.Unmarshal(content, target); err != nil {
		return fmt.Errorf("decode %s: %w", url, err)
	}
	return nil
}

func fetchImage(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	content, err := fetch(ctx, client, url)
	if err != nil {
		return nil, err
	}
	if mediaType := http.DetectContentType(content); !strings.HasPrefix(mediaType, "image/") {
		return nil, fmt.Errorf("get %s: it is not an image but %s", url, mediaType)
	}
	return content, nil
}
