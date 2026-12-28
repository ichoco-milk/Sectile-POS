# Architecture

A desktop POS for Windows 10. One Go process owns the data and serves an HTTP API; a
Svelte app inside a Wails window is its client. Each PC of a shop has its own, with all the
data, and they [copy to each other](#network) what the user does.

```
Svelte (frontend/src)  --HTTP /api-->  internal/api  -->  domain packages  -->  internal/store  -->  SQLite
```

The frontend and the backend talk only over HTTP, never through Wails bindings. The same
UI therefore runs in the window and in a plain browser, which is how it is tested.

Read [risks.md](risks.md) before adding invoices or integrations, and before changing what
the PCs share.

## Domains

A domain has the same name everywhere it appears: Go package, API route, texts and
frontend feature. The inventory is the one exception: the screen is `inventory`, and what
it manages is `products`.

| Domain | Responsible for | Backend | Frontend |
|--------|-----------------|---------|----------|
| Sales | What the shop sells, with its history, and what it sold that is still not in the inventory | `internal/sales` | `features/sales` |
| Invoices | The invoices of the sales, that ARCA (the tax agency) authorizes | `internal/invoices`, `internal/arca` | `features/invoices` |
| Receipts | The design of the receipt that the customer takes, which is not an invoice | `internal/receipts` | `features/receipts` |
| Payments | How the shop charges, and seeing the transfers arrive | `internal/payments`, `internal/mercadopago` | `features/payments` |
| Inventory | The products, with their images and prices | `internal/products` | `features/inventory` |
| Barcodes | What a barcode identifies, according to the internet | `internal/barcodes` | `features/inventory` |
| Devices | The PCs that share the data, and copying it between them | `internal/devices`, `internal/replication`, `internal/network` | `features/devices` |
| Review | What the user has to decide, because two PCs said different things or added the same product | `internal/conflicts`, `internal/merge` | `features/review`, `features/merge` |
| Variables | The named pieces that the formulas of prices share, and the field to write formulas | `internal/variables`, `internal/formula` | `features/variables` |
| Excel | Taking the products and the sales to files of Excel, and bringing the products back | `internal/excel`, `internal/xlsx` | `features/excel` |
| Backup | The copies of the data in another place, coming back to one, and repairing a damaged database | `internal/backup`, `internal/rebuild` | `features/backup` |
| Logs | The technical record of both sides | `internal/applog` | `features/logs` |
| Updates | Finding a newer version of the app, and installing it | `internal/updates` | `features/updates` |
| Settings | The preferences of this PC | none | `features/settings` |
| Home | The entry point and the state of the database | `internal/database` | `features/home` |

Add a row when a domain gets its first code. Do not create empty folders in advance.

## Events

What the user does is kept as events, one row of `events` for each operation. The other tables
are what results from them, and change in the same transaction. The PCs of a shop send each
other their events, and each one makes its own tables from all of them.

- **The tables depend only on which events there are,** never on the order in which they arrived.
  That is why all the PCs end up the same. So what applies an event reads the current versions of
  each field (`events.ReadFields`), and not what the table had. After changing any of that, try
  many random histories: `go test ./internal/replication -run Random -histories 1000`.
- **Two PCs that are connected check it** every ten minutes, with a sum of what their tables say
  (`replication.Digest`). If they have the same events and show something else, both make their tables again.
- **An event never changes,** and neither does the format of its type, because another PC may
  already have it. A field can be added, but not renamed nor given another meaning. To
  correct something, add another event.
- **A run goes from one opening of the database to the next,** in one PC. It has a UUID, and its
  events are numbered 1, 2, 3. So restoring an old copy never gives a new event the name of another.
- **A change says which versions it replaces** (`field_versions`). That tells a change made
  after another from two made without seeing each other. Clocks cannot tell, since any may
  be wrong. They only choose which of those two is shown, and both stay in `field_versions`.
- **A deletion says what it saw.** If another PC changed the product without knowing, it stays,
  because nobody decided to lose that change.
- **What nobody decided is not stored apart.** It is a field with more than one version. Until somebody
  chooses, every PC shows the same one, so the shop goes on working. Choosing is one more event, which
  replaces all the versions that the user was seeing.
- **Two products can become one** (`joined_records`), because two PCs may add the same without knowing.
  What was said of any of them is then about one, under the lowest of their IDs, and their units are
  added. The other ID still leads to it, since a sale or another PC may use it. The same goes for the
  variables.
- **They can be two again,** if somebody joined them by mistake. The one that goes out is a new product, with
  what was said of it until it was joined (`separate.go`). Its old ID stays with the other one, because since then
  any of the two IDs was about both. Variables cannot be separated.
- **What adds up is not a change of a field.** The units that come in or go out are `moved`, and
  those of two PCs are added (`stock_moves`).
- **Each domain owns its events,** in its `change.go`: the type of the data, `record`, which adds
  one of this PC, and `Appliers`, which update the tables with those of any PC.
- **An operation is one event,** even if it changes the tables of other domains. That of a sale says
  what was sold, and `products.Move` takes it out of the stock without another one.
- **One that this version cannot apply, or not whole, is kept** (`unapplied_events`), to pass it on to the
  others. By the time that a newer version understands it, there are others after it. So that version makes all
  the tables again from the events (`internal/rebuild`), in another file and while the user goes on selling.
- **Something may be missing after a repair.** An event that could not be read leaves one of the type `lost` in
  its place, until another PC gives it back. Those that needed it wait, and `missing_events` lists all of them.
  The versions that they had replaced are in `replaced_versions`, so that what comes back late is not taken for
  something new.
- **What never leaves this PC has no events:** the examples and their sales, the preferences, the
  folder of the copies, how it gets to the other PCs (`memberships` and `peers`), its key for ARCA (`arca.key`)
  and its token of Mercado Pago (`mercadopago.key`).

## Network

There is no server. The PCs talk directly (`internal/network`), and each one works the same when it
is alone.

1. **They find each other** with a question that goes to the whole network by UDP. Anybody can
   answer it, so it only says where a PC may be.
2. **The user links them.** One shows a code of six digits, which they write in the other. CPace
   checks it without sending it. Then one signs that it lets the other in, and with that signature
   the new one can also connect with those that were off. If both ask each other at once, only one of
   them shows a code. If the firewall of the one that has to show it lets nobody in, the other one says so
   when it answers its questions, and that one connects instead (`forPairingBack`).
3. **If both have data, they are merged first** (`internal/merge`), because they may have the same
   products. The PC where the code was written adds the events of the other one to a copy of its own
   data (`merging.db`), and shows how both would be together. Once the user accepts, each one keeps
   what it had in `backups`, and the copy takes the place of the data. Until then the user sees no
   change in any of the two, and canceling is only deleting the copy.
4. **Each two of them keep a TLS connection.** The ID of a PC is its public key, so nobody else can
   use it.
5. **They copy the events.** Each one says up to which one it has of each run, and gets those that it
   lacks, also those of a third PC. A batch is one transaction, and the next one goes once it is
   confirmed. The photos go last, because nobody needs them to sell.

A PC sends the events in the order in which it got them, so none arrives before those that it knew
about. Only a database that was damaged can break this, because it may have lost some.

Any of them can take another one out, or leave. Both go on with the data that they have.

- **Who is in the network is in the events** (the view `members`). A PC is there while any version of its
  field `network` says so. So letting it in again wins over whoever took it out without knowing.
- **A PC learns that it is out from the first one that it meets.** What it knows of itself is in
  `memberships`, with the event that put it there. Until that event arrives, nothing tells that it is out.
- **One that leaves tells it to the others,** and the first one that hears it adds the event.
- **An admission is worth something only until its event arrives.** After that this PC knows more than what the
  signature says. So nobody comes back with an old one.

## Backend

| Package | Responsibility | May import |
|---------|----------------|------------|
| `main` | Creates everything, connects it and closes it | all |
| `internal/api` | HTTP only: decode, call the domain, encode. One file per domain | `contract`, domains, `database` |
| `internal/api/contract` | The JSON types and error codes | nothing |
| `internal/<domain>` | Rules and types of the domain | `store`, `events`, `formula`, and domains it is built on |
| `internal/events` | Records events, with the version that each field has | `store` |
| `internal/conflicts` | Puts side by side what several PCs said about something, for the user to choose | `events`, `store` |
| `internal/replication` | Which events another PC lacks, applying those that arrive, and whether both show the same. No connections | the domains that have events |
| `internal/merge` | How the data of two PCs are together, in a copy. No connections | `replication`, `products`, `variables`, `conflicts`, `events`, `formula`, `barcodes`, `database`, `store` |
| `internal/network` | Finds the other PCs, links them and copies the events | `replication`, `merge`, `devices`, `products`, `variables`, `events`, `database`, `store` |
| `internal/invoices` | What an invoice says, and sending it to ARCA from the background | `arca`, `secrets`, `sales`, `variables`, `events`, `database`, `store` |
| `internal/receipts` | The design of the receipt of the customer, one for all the PCs | `events`, `store` |
| `internal/arca` | Logs in to the web services of ARCA and asks them for invoices. No database. `arcatest` is an ARCA for the tests | nothing |
| `internal/payments` | How the shop charges, and which transfer is of which sale | `mercadopago`, `secrets`, `events`, `database`, `store` |
| `internal/mercadopago` | Reads which transfers arrived to an account. No database. `mercadopagotest` is a Mercado Pago for the tests | nothing |
| `internal/qr` | Draws a QR. Pure | nothing |
| `internal/secrets` | Encrypts what only this user of Windows may read | nothing |
| `internal/background` | Keeps a mistake in a background task from closing the app | nothing |
| `internal/formula` | Parser and calculator of formulas. Pure: no database, no HTTP | nothing |
| `internal/excel` | Writes the files with the data, and plans and does an import | `xlsx`, `products`, `sales`, `variables`, `formula`, `barcodes`, `events`, `store` |
| `internal/xlsx` | Reads and writes files of Excel, without libraries of others. Knows nothing about the shop. No database | nothing |
| `internal/barcodes` | Reads barcodes and asks websites about them. No database | nothing |
| `internal/updates` | Asks GitHub for the last release, downloads its installer and runs it. No database | nothing |
| `internal/rebuild` | Makes the tables again from the events, and recovers what can be read of a damaged file | `replication`, `products`, `photos`, `devices`, `events`, `database`, `store` |
| `internal/backup` | Copies the data while the app is open, puts a copy in its place, and notices the damages | `rebuild`, `photos`, `products`, `database`, `store` |
| `internal/photos` | Keeps the photos beside the copies, and gives a database those that it lacks | `products`, `store` |
| `internal/database` | Connection, migrations, whole copies of the file, and `.sql` queries | nothing |
| `internal/store` | Typed queries, generated by sqlc | nothing |

- **A domain has its own types.** It converts the rows of `store`, so that a change to a
  table stops there, and it knows nothing about HTTP.
- **Domains are plain functions** that receive the database. There are no repositories or
  interfaces over it, because there is only one database and tests use a real one.
- **`store` is a single package on purpose.** An operation that spans domains must run in
  one transaction: a sale saves the sale, its payment and the stock change, or nothing.
- **Dependencies between domains go one way,** from the operation to what it uses: sales use
  products, never the opposite. Go rejects the cycle.

## Frontend

```
src/
  app/        Entry point, screen for each route, design tokens (app.css)
  features/   One folder per domain
  shared/     Code that knows no domain: ui, api client, i18n, keyboard, routing, theme, money
  contract/   Generated from internal/api/contract
```

A feature holds its screen, its components, its API calls (`api.ts`) and an `index.ts`
that exports what the rest of the app may use.

| From | May import |
|------|------------|
| `app` | features, through their `index.ts`; `shared` |
| `features/*` | its own files; `shared`; `contract`; other features, through their `index.ts` |
| `shared` | `shared`; `contract` |

`wails3 task check` fails when an import breaks these rules (`frontend/eslint.config.js`).

- **Screens coordinate.** They load data and connect components. Drawing an item, or logic
  that can be named, goes in its own file.
- **A component moves to `shared/ui` when a second feature needs it** and it can be
  described without naming a domain.
- **Two things in `shared` name the domains:** the paths of the screens, because features
  link to each other, and the texts, so that translating a language means one folder.

## Adding a domain

1. Tables: a new file in `internal/database/migrations`.
2. Queries: `internal/database/queries/<domain>.sql`.
3. Rules, with tests: `internal/<domain>`. What it saves, as [events](#events), with their `Appliers` in
   those of `internal/replication`, and in its random histories. A table that no event says goes in `ownRows`
   (`internal/database/own.go`), or it is lost when the tables are made again. The test of `internal/rebuild`
   fails until its `fill` writes something in each table. What the others have to show the same goes in
   `replication.ReadDigest`.
4. JSON types: `internal/api/contract/<domain>.go`. Then run `wails3 task generate`.
5. Handlers, with tests: `internal/api/<domain>.go`, and their routes in `api.go`.
6. Texts: `frontend/src/shared/i18n/es/<domain>.ts`.
7. Screen: `frontend/src/features/<domain>`, its path in `shared/routing/paths.ts` and its
   entry in `app/App.svelte`.
8. The main journey: `frontend/e2e/<domain>.spec.ts`.
9. Its row in the table of domains above.
