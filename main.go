package main

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"pos/internal/api"
	"pos/internal/applog"
	"pos/internal/arca"
	"pos/internal/background"
	"pos/internal/backup"
	"pos/internal/barcodes"
	"pos/internal/database"
	"pos/internal/devices"
	"pos/internal/excel"
	"pos/internal/invoices"
	"pos/internal/mercadopago"
	"pos/internal/network"
	"pos/internal/payments"
	"pos/internal/rebuild"
	"pos/internal/updates"
)

const (
	appName = "Sectile POS"
	// databaseOpenTimeout leaves time to copy and migrate a large file on a slow disk. If it ran
	// out, the requests that try again after it would never have enough.
	databaseOpenTimeout = 2 * time.Minute
	windowName          = "main"
)

//go:embed all:frontend/dist
var assets embed.FS

// versionInfo is what Windows shows of the program, so there is only one place with the version.
//
//go:embed build/windows/info.json
var versionInfo []byte

func main() {
	if len(os.Args) == 2 && os.Args[1] == network.OpenFirewallCommand {
		// The app and the installer run it so as an administrator, for whom there is no data here.
		if err := network.OpenFirewall(); err != nil {
			slog.Error("firewall not opened", "error", err)
			os.Exit(1)
		}
		return
	}

	dir, err := dataDir()
	if err != nil {
		slog.Error("app stopped", "error", err)
		os.Exit(1)
	}

	logs := applog.New(filepath.Join(dir, "pos.log"))
	err = run(dir, logs)
	if err != nil {
		slog.Error("app stopped", "error", err)
	}
	logs.Close()
	if err != nil {
		os.Exit(1)
	}
}

func run(dir string, logs *applog.Log) error {
	logger := newLogger(logs)
	backendLogger := logger.With(applog.SourceKey, applog.SourceBackend)
	slog.SetDefault(backendLogger)

	identity, err := devices.LoadIdentity(dir)
	if err != nil {
		// It works until the app is closed, and selling does not need it at all.
		slog.Error("identity not kept", "error", err)
	}
	connection := database.NewConnection(filepath.Join(dir, "pos.db"), identity.ID)
	defer closeDatabase(connection)
	backups := backup.NewKeeper(connection, dir, backendLogger)
	address, err := networkAddress()
	if err != nil {
		return err
	}
	node, err := network.New(connection, identity, address, backendLogger)
	if err != nil {
		return fmt.Errorf("prepare the network: %w", err)
	}

	keyring, err := invoices.OpenKeyring(dir)
	if err != nil {
		// Selling does not need it.
		slog.Error("key of ARCA not read", "error", err)
	}
	office := invoices.NewOffice(connection, keyring, arca.NewClient, backendLogger)

	transfers, err := payments.OpenTransfers(connection, dir, mercadopago.NewClient(mercadopago.Address))
	if err != nil {
		// Selling does not need it.
		slog.Error("token of Mercado Pago not read", "error", err)
	}

	updater, err := newUpdater(backendLogger)
	if err != nil {
		return fmt.Errorf("prepare the updates: %w", err)
	}

	excelFiles, err := excel.NewFolder(filepath.Join(dir, "excel"))
	if err != nil {
		// Only what was left of another time stays there.
		slog.Error("files of Excel not deleted", "error", err)
	}

	apiHandler := api.NewHandler(api.Dependencies{
		Logger:         backendLogger,
		FrontendLogger: logger.With(applog.SourceKey, applog.SourceFrontend),
		Logs:           logs,
		Database:       connection,
		BarcodeFinder:  barcodes.NewFinder(http.DefaultClient, backendLogger),
		Backups:        backups,
		Excel:          excelFiles,
		Invoices:       office,
		Network:        node,
		Transfers:      transfers,
		Updates:        updater,
	})

	app := application.New(application.Options{
		Name:   appName,
		Logger: backendLogger,
		// Opening the app again shows the window that there is. Two of them would write the
		// same log, which Windows cannot rotate while another process has it open.
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: instanceID(dir),
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if window, ok := application.Get().Window.GetByName(windowName); ok {
					window.Focus()
				}
			},
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
			Middleware: func(next http.Handler) http.Handler {
				mux := http.NewServeMux()
				mux.Handle("/api/", apiHandler)
				mux.Handle("/", next)
				return mux
			},
			DisableLogging: true,
		},
	})

	// Only now, because the process of a second launch ends in application.New.
	openDatabase(connection)
	// The last copy is made with the window already closed, and after getting the last changes of the other PCs.
	defer backups.Start()()
	defer node.Start()()
	defer callUser(node.Requested())()
	defer office.Start()()
	defer rebuild.Start(connection, node.Doubts())()

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: windowName,
		// The page adds the name of each screen (shared/ui/TitleBar.svelte).
		Title:            appName,
		Width:            1024,
		Height:           700,
		MinWidth:         640,
		MinHeight:        480,
		BackgroundColour: canvas(),
		// The title bar is shared/ui/TitleBar.svelte.
		Frameless: true,
		URL:       "/",
	})

	return app.Run()
}

// callUser brings the window to the front each time that something in it needs the user, until the function that it returns
// is called. Windows may only light up its button in the taskbar, if the user is writing in another program.
//
// Stopping does not wait for the goroutine. It may be waiting for the thread of the window, which has already ended.
func callUser(needed <-chan struct{}) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-needed:
			}
			_ = background.Contain(slog.Default(), "call the user", func() error {
				window, isOpen := application.Get().Window.GetByName(windowName)
				if isOpen && !window.IsFocused() {
					window.Flash(true)
					window.Focus()
				}
				return nil
			})
		}
	}()
	return cancel
}

// canvas is the color of the window until the page paints: canvas in frontend/src/app/app.css. A user who chose
// another theme than that of Windows sees the other one for an instant, since only the page knows it.
func canvas() application.RGBA {
	if prefersDark() {
		return application.NewRGB(20, 26, 23)
	}
	return application.NewRGB(230, 234, 229)
}

// instanceID names the running app by its data folder, so that one with other data, such as
// that of a developer, can be open at the same time.
func instanceID(dir string) string {
	return fmt.Sprintf("pos-%x", sha256.Sum256([]byte(dir)))[:20]
}

// newLogger writes to the log file as JSON, which the Logs screen reads back, and to
// stderr as text for the developer. Each works even if the other fails.
func newLogger(logs *applog.Log) *slog.Logger {
	file := slog.NewJSONHandler(logs, &slog.HandlerOptions{
		ReplaceAttr: func(_ []string, attr slog.Attr) slog.Attr {
			// JSON would show a bare number of nanoseconds.
			if attr.Value.Kind() == slog.KindDuration {
				attr.Value = slog.StringValue(attr.Value.Duration().String())
			}
			return attr
		},
	})
	return slog.New(slog.NewMultiHandler(file, slog.NewTextHandler(os.Stderr, nil)))
}

// openDatabase opens the database before the window needs it, which leaves enough time
// for migrations. A failure does not stop the app: the window shows it, and every
// request that needs the database tries to open it again.
func openDatabase(connection *database.Connection) {
	ctx, cancel := context.WithTimeout(context.Background(), databaseOpenTimeout)
	defer cancel()

	start := time.Now()
	if _, err := connection.Get(ctx); err != nil {
		slog.Error("database not opened", "error", err, "duration", time.Since(start))
		return
	}
	slog.Info("database opened", "duration", time.Since(start))
}

func closeDatabase(connection *database.Connection) {
	if err := connection.Close(); err != nil {
		slog.Error("close database", "error", err)
	}
}

// networkAddress returns where the other PCs connect with this one, from any network. POS_NETWORK_ADDRESS overrides it,
// so that the tests stay in this PC. Otherwise they could find the others, and Windows would ask the user about them.
func networkAddress() (netip.AddrPort, error) {
	text := os.Getenv("POS_NETWORK_ADDRESS")
	if text == "" {
		return netip.AddrPortFrom(netip.IPv4Unspecified(), network.Port), nil
	}
	address, err := netip.ParseAddrPort(text)
	if err != nil {
		return netip.AddrPort{}, fmt.Errorf("read POS_NETWORK_ADDRESS: %w", err)
	}
	return address, nil
}

// newUpdater looks for newer versions of the app, unless POS_NO_UPDATES is set, as in the tests.
func newUpdater(logger *slog.Logger) (*updates.Updater, error) {
	var info struct {
		Fixed struct {
			Version string `json:"product_version"`
		} `json:"fixed"`
	}
	if err := json.Unmarshal(versionInfo, &info); err != nil {
		return nil, fmt.Errorf("read the version: %w", err)
	}
	client := http.DefaultClient
	if os.Getenv("POS_NO_UPDATES") != "" {
		client = nil
	}
	return updates.New(info.Fixed.Version, client, logger)
}

// dataDir returns the folder that holds the database and the log, creating it if
// needed. POS_DATA_DIR overrides the default, so tests never touch real data.
func dataDir() (string, error) {
	dir := os.Getenv("POS_DATA_DIR")
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return "", fmt.Errorf("locate data folder (set POS_DATA_DIR to choose one): %w", err)
		}
		dir = filepath.Join(base, "POS")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create data folder: %w", err)
	}
	return dir, nil
}
