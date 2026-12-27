// Package updates looks for a newer version of the app in its releases on GitHub, and installs it. Whoever could change
// what it downloads would run a program as an administrator, so it only trusts what GitHub says of that repository.
package updates

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	repository = "ichoco-milk/Sectile-POS"
	pages      = "https://github.com/" + repository + "/releases"
	// latestAddress leaves out the drafts and those marked as a pre-release.
	latestAddress = "https://api.github.com/repos/" + repository + "/releases/latest"
	// installerName is what the build calls it. A release has it with the same name.
	installerName = "pos-installer.exe"

	// Without an account, GitHub answers 60 times per hour to all the PCs of a shop.
	checkEvery      = 24 * time.Hour
	retryEvery      = 10 * time.Minute
	checkTimeout    = 10 * time.Second
	downloadTimeout = 10 * time.Minute
	maxAnswerBytes  = 4 << 20
	// maxInstallerBytes is far more than what it weighs.
	maxInstallerBytes = 200 << 20
)

var (
	// ErrNone means that there is nothing to install.
	ErrNone = errors.New("no update to install")
	// ErrRefused means that the user did not let Windows run the installer.
	ErrRefused = errors.New("the user refused")
)

// Update is a version newer than this one.
type Update struct {
	Version string
	// PageURL is where its changes are.
	PageURL string
	// CanInstall is false if the user has to download it, as with the portable version.
	CanInstall bool
}

// release is what GitHub says of a version.
type release struct {
	version version
	pageURL string
	// installerURL is empty if it has no installer that can be checked.
	installerURL string
	installerSum string
}

// Updater knows which is the last version.
type Updater struct {
	current version
	client  *http.Client
	logger  *slog.Logger
	// folder is where the installer is downloaded.
	folder string
	// isInstalled tells whether the installer put this program where it is.
	isInstalled bool
	// run starts the installer, and returns once Windows has let it.
	run func(installer string) error

	// installing is held during an installation, so that there is only one.
	installing sync.Mutex

	mu        sync.Mutex
	latest    *release
	nextCheck time.Time
}

// New returns an Updater for the version that is running. Without a client it never looks for others.
func New(current string, client *http.Client, logger *slog.Logger) (*Updater, error) {
	parsed, err := parseVersion(current)
	if err != nil {
		return nil, err
	}
	return &Updater{
		current:     parsed,
		client:      client,
		logger:      logger,
		folder:      filepath.Join(os.TempDir(), "sectile-pos-update"),
		isInstalled: isInstalled(),
		run:         runInstaller,
	}, nil
}

// isInstalled looks for what only the installer leaves beside the program.
func isInstalled() bool {
	program, err := os.Executable()
	if err != nil {
		return false
	}
	_, err = os.Stat(filepath.Join(filepath.Dir(program), "uninstall.exe"))
	return err == nil
}

// Find returns the last version if it is newer than this one, or nil. It asks GitHub once a day. If it cannot, which is
// common without internet, it goes on with what it knew and tries again later.
func (u *Updater) Find(ctx context.Context) *Update {
	found := u.find(ctx)
	if found == nil {
		return nil
	}
	return &Update{
		Version:    found.version.String(),
		PageURL:    found.pageURL,
		CanInstall: u.isInstalled && found.installerURL != "",
	}
}

func (u *Updater) find(ctx context.Context) *release {
	if u.client == nil {
		return nil
	}
	u.mu.Lock()
	latest, isDue := u.latest, !time.Now().Before(u.nextCheck)
	if isDue {
		// Until there is an answer, the others go on with what there was.
		u.nextCheck = time.Now().Add(retryEvery)
	}
	u.mu.Unlock()

	if isDue {
		start := time.Now()
		answer, err := u.fetchLatest(ctx)
		if err != nil {
			u.logger.Info("updates not checked", "error", err, "duration", time.Since(start))
		} else {
			latest = answer
			u.mu.Lock()
			u.latest, u.nextCheck = answer, time.Now().Add(checkEvery)
			u.mu.Unlock()
		}
	}
	if latest == nil || !latest.version.isAfter(u.current) {
		return nil
	}
	return latest
}

func (u *Updater) fetchLatest(ctx context.Context) (*release, error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	body, err := u.get(ctx, latestAddress)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	var answer struct {
		Tag    string `json:"tag_name"`
		Assets []struct {
			Name   string `json:"name"`
			URL    string `json:"browser_download_url"`
			Digest string `json:"digest"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(body, maxAnswerBytes)).Decode(&answer); err != nil {
		return nil, fmt.Errorf("decode the last release: %w", err)
	}
	parsed, err := parseVersion(strings.TrimPrefix(answer.Tag, "v"))
	if err != nil {
		return nil, fmt.Errorf("read the last release: %w", err)
	}
	latest := &release{version: parsed, pageURL: pages + "/tag/" + url.PathEscape(answer.Tag)}
	for _, asset := range answer.Assets {
		sum, hasSum := strings.CutPrefix(asset.Digest, "sha256:")
		if asset.Name == installerName && hasSum && strings.HasPrefix(asset.URL, pages+"/download/") {
			latest.installerURL, latest.installerSum = asset.URL, sum
		}
	}
	return latest, nil
}

// Install downloads the last version and starts its installer, which waits for this program to be closed.
func (u *Updater) Install(ctx context.Context) error {
	u.installing.Lock()
	defer u.installing.Unlock()
	latest := u.find(ctx)
	if latest == nil || latest.installerURL == "" || !u.isInstalled {
		return ErrNone
	}
	start := time.Now()
	installer, err := u.download(ctx, latest)
	if err != nil {
		return fmt.Errorf("download version %s: %w", latest.version, err)
	}
	u.logger.Info("update downloaded", "version", latest.version.String(), "duration", time.Since(start))
	if err := u.run(installer); err != nil {
		return fmt.Errorf("run the installer of version %s: %w", latest.version, err)
	}
	return nil
}

// download returns the path of the installer, once it is sure that it is the one that GitHub has.
func (u *Updater) download(ctx context.Context, latest *release) (_ string, err error) {
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	body, err := u.get(ctx, latest.installerURL)
	if err != nil {
		return "", err
	}
	defer body.Close()

	// The one of the last time is replaced, so only one is left.
	if err := os.MkdirAll(u.folder, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(u.folder, installerName)
	file, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			os.Remove(path)
		}
	}()
	hash := sha256.New()
	_, err = io.Copy(io.MultiWriter(file, hash), io.LimitReader(body, maxInstallerBytes))
	if err := errors.Join(err, file.Close()); err != nil {
		return "", err
	}
	if sum := hex.EncodeToString(hash.Sum(nil)); !strings.EqualFold(sum, latest.installerSum) {
		return "", fmt.Errorf("its SHA-256 is %s and not %s", sum, latest.installerSum)
	}
	return path, nil
}

func (u *Updater) get(ctx context.Context, address string) (io.ReadCloser, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	// GitHub asks for the name of the app.
	request.Header.Set("User-Agent", "Sectile-POS/"+u.current.String())
	response, err := u.client.Do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return nil, fmt.Errorf("get %s: status %d", address, response.StatusCode)
	}
	return response.Body, nil
}
