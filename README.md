<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="frontend/src/shared/ui/logo-dark.svg">
    <img src="frontend/src/shared/ui/logo-light.svg" alt="Sectile POS" height="96">
  </picture>
</p>

# Sectile POS

A point of sale for small shops in Argentina. It is a Windows desktop app that runs entirely on the shop's own PCs: there
is no server and no account, and it keeps selling without internet.

The app is in Spanish.

## What it does

- **Sales.** Scan or search products, sell what is not loaded yet and add it later, charge in cash or by transfer, and look up or cancel past sales. Everything can be
  done from the keyboard, and most of it from the numpad alone.
- **Inventory.** Products with photos, barcodes and stock. Scanning a new barcode looks up its name and photo on the internet.
- **Prices with formulas.** A price can be `MARKUP + IVA` instead of a number, so changing one variable updates every
  product that uses it.
- **Excel.** Export products and sales to `.xlsx`, with the prices as formulas that Excel recalculates. Import the changes, or the
  list of another program, after seeing what would change.
- **Several PCs.** The PCs of a shop find each other on the local network and copy their data directly. Each one keeps
  working while the others are off.
- **Receipts** for the customer, with your logo and a design that you change while seeing it. For rolls of 58 mm, 80 mm or another width.
- **Electronic invoices** through ARCA, the Argentine tax agency.
- **Transfers.** With a connected Mercado Pago account, it shows when a customer's transfer arrives.
- **Updates** from GitHub, with one click.
- **Backups** to a folder you choose, every hour if something changed, and repair of a damaged database.

> [!NOTE]
> Invoices and Mercado Pago have only been tested against simulated servers, not with real accounts. Read
> [docs/risks.md](docs/risks.md) before relying on them.

## Install

Run `pos-installer.exe`, which you get by [building the installer](#build). It needs 64-bit Windows 10 or 11, and
administrator permission.

- It installs the app for every user of the PC, and lets the shop's other PCs connect through the Windows firewall.
- It downloads Microsoft's WebView2 if Windows does not have it. Only that step needs internet.
- It is not signed, so Windows SmartScreen may warn about an unknown publisher. Choose **More info**, then **Run anyway**.

When there is a newer [release](https://github.com/ichoco-milk/Sectile-POS/releases), the home screen offers to install it.
You can also close the app and run the newer installer. It keeps the shop's data, and refuses to replace a newer version with
an older one.

Uninstalling keeps the data too, unless you tick the option to delete it. The option shows how much space it takes up.

`pos.exe` also works on its own, without installing. It uses the same data as the installed app, but it needs WebView2 to be
there already.

Then open **Configuración → Copia de seguridad** and choose a folder for the backups, on another disk or in the cloud.
Without one, all the data is on a single disk.

## Build

You need:

| Tool | Version | Used for |
|------|---------|----------|
| [Go](https://go.dev/dl/) | 1.26 or newer | The backend |
| [Node.js](https://nodejs.org) | 22.13 or newer | The frontend |
| Wails CLI | 3.2.0 | Every command below |
| [NSIS](https://nsis.sourceforge.io) | 3 | Only the installer |

```sh
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.2.0
winget install NSIS.NSIS
```

If `wails3` is not found afterwards, add `%USERPROFILE%\go\bin` to your `PATH`.

Then, from the root of the repository, on Windows:

```sh
wails3 task build            # bin/pos.exe
wails3 task build:installer  # bin/pos-installer.exe, which includes the app
```

### Release

1. Commit what goes in it, and build it with its version, which has to be higher than the last one:

   ```sh
   wails3 task release VERSION=1.0.0
   ```

   It runs all the checks and tests first, and stops if something fails. In the end it makes a commit and a tag with the
   version, only in this PC, and says how to publish them.

2. Push them, create a GitHub release with that tag, and upload `bin/pos-installer.exe` and
   `bin/pos.exe`, the portable version. Keep those names.

If the tag is higher than the version of the installer, the app offers the same update again and again.

The app asks GitHub for the last release, so its repository has to be public. It does not see drafts nor pre-releases.

## Develop

```sh
wails3 task dev
```

This opens the app with hot reload: the frontend updates in place, and a change in Go or SQL rebuilds and restarts it.

By default it uses the same data as the installed app. To work on separate data, or while the installed app is open, set
these first (PowerShell):

```powershell
$env:POS_DATA_DIR = "$PWD\bin\dev-data"
$env:POS_NETWORK_ADDRESS = "127.0.0.1:43800"   # so the shop's PCs do not find it
wails3 task dev
```

| Command | What it does |
|---------|--------------|
| `wails3 task dev` | Runs the app with hot reload |
| `wails3 task serve` | Runs it without a window, on http://localhost:8080 |
| `wails3 task check` | Lints both sides and type-checks the frontend |
| `wails3 task test` | Runs the Go tests and the browser tests |
| `wails3 task test:e2e` | Runs only the browser tests, in Edge on Windows and Chrome elsewhere |
| `wails3 task generate` | Regenerates code after changing a migration, a query or the API contract |

To see the logs and add example products, turn on **Modo desarrollador** in **Configuración**.

### How it is built

One Go process owns a SQLite database and serves an HTTP API. A Svelte app, inside a [Wails](https://v3.wails.io) window, is
its client.

```
main.go      Creates everything and connects it
internal/    The backend, with one package per domain
frontend/    The Svelte app (src/) and the browser tests (e2e/)
build/       Icon, version and installer
docs/        How the project works
```

Do not edit `internal/store`, `frontend/src/contract` or `frontend/dist` by hand, because they are generated.

Before changing the code, read:

- [docs/architecture.md](docs/architecture.md): the domains, how the PCs share data, and how to add a domain.
- [docs/conventions.md](docs/conventions.md): the rules for data, API, texts, styles and keyboard.
- [docs/risks.md](docs/risks.md): what is easy to miss, and what is not covered yet.
- [AGENTS.md](AGENTS.md): the general engineering guide.

## Where the data is

Everything is in `%APPDATA%\POS`: the database (`pos.db`), the log (`pos.log`) and the automatic copies (`backups`). Close the
app before copying that folder by hand, because the latest changes may not be in `pos.db` yet.
