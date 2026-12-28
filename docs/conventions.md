# Project conventions

What is specific to this project. General engineering rules are in `AGENTS.md`, and where
code goes is in [architecture.md](architecture.md).

## Setup

Go 1.26+, Node 22.13+ and the pinned Wails CLI:

```
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.2.0
```

`wails3 task` lists the available tasks. `wails3 task dev` rebuilds and restarts the app
when Go or SQL changes, and hot-reloads the frontend.

The browser tests use the installed browser: Edge on Windows, Chrome elsewhere.

**Only one window for each data folder.** Opening the app again shows the one that there is,
because Windows cannot rotate a log that two processes have open. To run `wails3 task dev`
while the real app is open, set `POS_DATA_DIR`, and `POS_NETWORK_ADDRESS` to `127.0.0.1:43800`
so that the PCs of the shop do not find it.

## Data

- **App data** is in `%APPDATA%\POS`: `pos.db`, `pos.db.made`, `pos.log`, `pos.log.old`, `backups` and
  `device.key`. Set `POS_DATA_DIR` to use another folder.
- **`device.key` is what tells this PC from the others.** Only the same user of the same PC can read
  it, so a folder that is copied to another PC gives that one an identity of its own.
- **Migrations** are applied in order when the app starts. Never edit one that has shipped:
  add another. Before them the app keeps a copy of the data, such as `backups/pos-v010.db`
  for version 10, and without that copy it does not migrate. It keeps the last five.
- **What there was before replacing the data** is also in `backups`: `pos-replaced-…` in the PC that got
  others, by restoring a copy, by a repair or by being linked, and `pos-before-linking-…` in the one with
  which it was linked. These are never deleted. Making the tables again leaves nothing there, since the new
  file has everything.
- **What the user does is saved as an event** (see [architecture.md](architecture.md#events)).
  Saving something as it was records nothing.
- **A new type of event, or a new field in one, comes with a migration,** even an empty one. When the version
  of the database changes, the app tries again the events that it did not understand (`unapplied_events`).
- **What applies an event returns `events.ErrMissing`** if it needs another one that is not here. It waits for
  that one, and is not taken for one that makes no sense.
- **IDs are UUIDs,** so that two PCs never give the same one.
- **Deleting hides.** `deleted_at` says when. The product stays in Productos eliminados, from
  where it can be restored as it was, and its barcode is free for another one meanwhile. A
  query for what the user has must leave out what was deleted.
- **SQL** lives only in `internal/database/queries`. sqlc checks it against the migrations.
  `internal/database` itself is the exception, since it runs before the schema exists.
- **SQLite does not know how large each table is.** A query that joins a small one with `events` or
  `field_versions` starts from the small one only with `CROSS JOIN`. An index on a part of the JSON
  (`data ->> 'id'`) is used only if what it is compared with has a `+` before (`= +record_id`). Look at the plan
  of such a query (`EXPLAIN QUERY PLAN`): `SCAN events` reads the whole history.
- **Tests** use a real temporary SQLite file, never a mock. That of a migration writes the file
  that the version before left, and checks what there is after it.

## Copies of the data

- **They go to a folder that the user chooses,** each hour if there were changes, when the app
  closes, and when the user asks. The last one of each day is kept, for the last 14 days that
  have one.
- **The photos are apart,** in `pos-photos`, each one once with its hash as its name (`internal/photos`). They are
  written before the copy that needs them. Copies from before that have them inside, and are restored the same way.
  None is deleted from there, because an old copy or one of another PC may need it.
- **A copy is made here first** (`copying.db`) and is then copied as any other file. SQLite does
  not trust the disks of other PCs, and somebody may take out a drive at any moment.
- **A copy is deleted only if this database has all that it has.** The folder may have those of a
  PC that broke and had the same name, or what there was before restoring another one.
- **Restoring loses nothing.** What there was is copied to the folder first, and its files stay
  in `backups` with the name `pos-replaced-…`. It works without a database too, because that is
  when it is needed.
- **The folder is never read to show the state** (`GET /api/backup`), since one of another PC may
  take long to answer.
- **In a network, restoring does not undo.** What the other PCs have comes back when they connect.

## A damaged database

- **It is looked for** when the app was not closed, as after a power failure, and while making each copy. Any answer
  with `database_damaged` counts too. Home warns, and the repair is in the screen Copia de seguridad.
- **A repair never needs the damaged file to open.** It reads its pages without SQLite (`internal/rebuild/pages.go`),
  because one bad page can hide all the others. It starts from the last copy, adds the events that it finds and
  makes the tables from them.
- **It always ends with a database that works,** even an empty one, and says what is missing. The other PCs give back
  what they have as soon as they connect.
- **After changing it, or the tables that it reads,** damage many files at random:
  `go test ./internal/rebuild -run RepairWith -damages 1500`.

## Several PCs

- **Nothing waits for another PC.** What the user does is saved here, and copied when it can be.
- **A form sends only what the user changed,** and the `revision` that it got when it opened. So
  saving never undoes what another PC did meanwhile, and what both changed is seen as such.
- **A screen with data that others change reads it again with `onArrival`** (`features/devices`),
  but never replaces what the user is writing. `ProductScreen` tells them instead.
- **What is right on each PC is kept.** One rejects a barcode or a name of a variable that it already
  has, but two can use the same without knowing. So a barcode gives a list of products, and the sale
  asks which one it is. Of two variables, one is shown as `IVA_2`.
- **Before what other PCs would see late or count twice,** such as deleting or counting, the screen
  says which ones are not connected (`network.missing`). It never stops the user.
- **`GET /api/network` is asked every two seconds** by every screen, so it only reads what this PC
  knows.
- **They use the port 43761,** by TCP and by UDP. A PC that is in no network listens only while its
  screen Equipos is open, unless Windows already lets the others connect. Otherwise Windows would ask
  everybody for a permission that most do not need.
- **The screen Equipos shows by itself the PCs that it hears.** Escanear is for those that do not appear: it explains why,
  and looks for one by its IP.
- **Nothing covers a code.** `PairingNotice` is a popover that opens again above each dialog, and `callUser` in `main.go`
  brings the window to the front, or lights up its button in the taskbar.
- **To know why two PCs were not linked,** look at the logs of both: `asking for a code` in one, `showing a code` in the
  other, and how each one ended. The code is never there.
- **What is decided from several reads needs `events.InSnapshot`,** such as whether a PC is in the network.
  The events that arrive in between would make them contradict each other.
- **The settings of the payments have no conflict.** They are few and easy to see, so the last ones that
  were saved stay.
- **Windows needs a rule** to let the others connect. The installer and a button in Equipos run
  `pos.exe open-firewall` as an administrator, which adds it for that program.
- **If the log says that the tables of two PCs with the same events are not the same,** there is a mistake in what
  applies an event. The PCs put it right by themselves, but it will happen again until somebody finds it.
- **In the tests,** `internal/replication` has the databases of several PCs, `internal/network` several
  PCs in one process, and `e2e/pcs.ts` starts two real ones.

## What the user has to decide

- **Two products may be the same** if they have the same barcode, or if two PCs added them with the
  same name (without looking at capitals nor accents) and one of them has no barcode. The user says
  whether they are, and `distinct_products` keeps that they are not, so that nobody is asked again.
- **Nothing is chosen for the user.** The screen marks what stays if they do not choose, which is what
  all the PCs already show. The units of two products have no such thing: they may be the same ones, or
  have to be added.
- **Joining two products by mistake has a way back:** Separar en dos, in the product. It shows how each one is
  left and asks how many units there are of each, because nobody else knows. That is why the photo that was left
  out when they were joined is not deleted.
- **Only linking two PCs joins many products at once:** those that are the same in all, and those with
  something different if the user says which PC is right. A code that is not of a manufacturer, such as
  `0001`, does not count if the names are different, because each shop makes up its own.
- **The variables come first,** because they change the prices of many products.
- **A decision sends the `revision` that the user was seeing.** If somebody decided first, the answer is
  `already_settled`, and the screen goes on with the next one.

## Installer

- `wails3 task build:installer` makes `bin/pos-installer.exe`, which is how the app gets to other PCs.
  It needs NSIS (`winget install NSIS.NSIS`).
- It installs for every user, adds the rule of the firewall, and gets WebView2 if Windows does not have
  it. To update a PC, close the app there and run the new one.
- It speaks English or Spanish, as Windows does. A new text needs both (`LangString` in `installer.nsi`).
- **It compares the version** with that of the installed `pos.exe`, and never puts an older one, because the migrations
  only go forward. So each release needs a new one, which `wails3 task release VERSION=1.0.0` writes.
- **Installing never touches the data.** Uninstalling keeps it unless the user ticks the option, which starts without a
  tick, and confirms it. It deletes `%APPDATA%\POS` and what the window keeps in `%APPDATA%\pos.exe`, but not the folder of
  the copies. A silent uninstall never deletes it.

## Updates

- **The app asks GitHub for the last release** when it opens, and then once a day (`internal/updates`). Without internet it
  says nothing. The repository has to be public. The tag has to be the version that the installer was built with, or the app offers the
  same update for ever.
- **It only offers.** The user reads the changes, updates or leaves it for the next time that the app opens. Only the home
  screen shows it, so it never interrupts a sale.
- **It runs only what it could check:** the `pos-installer.exe` of that release, with the SHA-256 that GitHub gives.
- **The installer replaces the app** (`pos-installer.exe /update`). It waits for it to be closed, and opens it again as the
  user. The portable version cannot do it, so it only leads to GitHub.
- **`POS_NO_UPDATES` turns it off,** as in the tests.

## What was released

Shops have data of every version, so an update must understand all of it.

- **`internal/rebuild/testdata/releases` has a database of each version,** with what it showed. The tests open each one with the
  version of now, make its tables again, and expect the same. `wails3 task release` adds that of the new version.
- **`internal/replication/testdata/formats` has the formats of each version:** its migrations, and the fields of its events. The
  tests fail if a migration that was released changes, or if a field goes away or gets another type.
- **A new field or type of event needs a new migration,** even if it only has a comment. A PC that got one before it was updated
  tries it again only when `SchemaVersion` changes. The tests notice it.
- **Never write those files again.** If a test fails, the change is what has to be different.
- **`1.0.2+4adf269` is what was built as 1.0.2 after its tag,** with one migration more. Since then, the release makes the tag.
- **When the app keeps something new,** add it to `fillForRelease` and `shown` in `internal/rebuild/release_test.go`.

## Background tasks

- **Whatever runs in a goroutine goes through `background.Contain`.** A panic there would close the app in the middle of a sale.
  It goes to the log, and the task goes on as if it had failed. What it holds has to be released with `defer`.
- **An event that makes `Apply` panic is kept apart,** as one that this version does not understand.

## Money and formulas

- **Whole numbers only.** Money is in cents (`$ 15,73` is `1573`) and percentages are in
  basis points (`21%` is `2100`), in the database, in Go and in the API. The names say so:
  `costCents`, `+2100bp`. A price is rounded once, at the end, to the cent.
- **A price is a formula,** such as `LAPICES + IVA` or just `1500`. Only the
  formula is stored, so changing a variable is one row and changes every price.
- **The order does not count.** With any percentage, the price is the cost with each
  percentage applied over the one before, plus the amounts: with a cost of 1000, both
  `20% + 3000` and `3000 + 20%` are 4200. With only amounts, it is a fixed price.
- **Percentages are not added together,** because taxes are charged on the price with the
  markup in it. The form shows what each one adds, which `/api/formulas/price` returns.
- **The names of variables are always in capitals,** however they are written.
- **A variable stands for its own terms,** as if they were written in its place, and may
  use other variables. One that leads back to itself is rejected when saving it.
- **Formulas are stored with the IDs** of the variables (`+{id} +2100bp`), so renaming one
  touches nothing else. Neither does deleting one: what used it goes on with what it stands
  for, and shows that in its place, so every price stays. If it was a tax, that part starts to
  count as profit.
- **There is a single parser,** `internal/formula`. It always returns the text split in
  tokens, with the first error if there is one. The frontend only paints them, and never
  reads or calculates a formula: it asks `/api/formulas/price` and `/api/formulas/variable`.
- **Prices are exact.** Rounding to the bills in use belongs to [cash payments](#payments), not to
  the product, because a transfer can pay any amount.
- **Taxes are not earned.** A variable can be a tax (`is_tax`), and then what it adds is
  left out of the profit. It is taken from the final price, as taxes are: with 21%, it is
  21 of every 121.
- **After changing the parser,** also run its test with random texts:
  `go test ./internal/formula -fuzz FuzzParse -fuzztime 30s`.
- **To read and show amounts,** use `shared/money.ts`. Like formulas, it accepts a point or
  a comma for the decimals, since numpads differ.

## Excel

- **The cost and the price are cells like any other.** A price with a formula goes out as one of Excel, so `LAPICES + IVA`
  is `=ROUND(C2*(1+LAPICES)*(1+IVA),2)`. The variables are names of the file, whose values are in its second sheet. So Excel
  calculates it by itself, and `formulas.go` brings it back to the POS. It also reads those that people write, such as
  `=C2*1.3`, and texts as in the POS, such as `30% + IVA`.
- **What the POS cannot have is never lost without saying it.** Of a formula such as `=ROUNDUP(C2*1.5,-2)` the result stays, as a
  fixed price. The cost is always a number, so of its formula only the result stays.
- **Only what the user changed is imported.** A hidden column says what each product had when the file was made (`exported`). Files
  that people still have were written with it, so a field can be added there, but not renamed nor given another meaning.
- **A quantity that the user changed is a move,** by the difference with what the file had. What was sold meanwhile is not lost.
  In a file of another program nothing says what it had, so the user chooses whether its quantities are a count.
- **Nothing is deleted.** A product that is not in the file stays as it is.
- **The user sees what an import does before it happens.** The preview has a `Digest`, and the import does nothing if it would be
  another one by then. It is one transaction, and before it the app keeps a copy (`backups/pos-before-import-…`, the last 5).
- **Nothing is whole in memory.** An export reads the products or the sales in batches (`products.All`, `sales.go`), all of them in one
  snapshot, so that what changes meanwhile is not half there. It goes to a file of `excel.Folder`, and is sent once it is
  complete. An import reads its files row by row, several times. What it does keep in memory are the products of the shop, to find each row.
- **An export can be divided** (`excel.Split`), and several files go in a `.zip`. Each one can be imported alone. A sale is never cut.
- **The parts of a list are imported together,** as if they were one after the other, in the same transaction. They need the same
  columns. A row that is in two of them is a problem that the user sees.
- **While it runs, this PC does nothing else** (`ProgressDialog`). An export can be cancelled, and an import has to end. That is
  for people: what protects the data are the snapshot and the transaction, because other PCs go on.
- **Without a barcode, only the user knows** whether a row with the name of a product is that one. It is asked once for all.
- **Excel damages barcodes.** As a number it takes the zeros from the start, which are found again by the products that there are. One such
  as `7,79E+12` lost its digits, so that row is not imported.
- **The file is for people, so its texts are in Spanish** and are in `internal/excel`. Changing a title breaks the files that people
  have, unless the old one stays in `titles`.

## Quantity

- **Counting is not the same as moving.** Writing `12` is a count: there are 12. Writing `+3` or
  `-1` is a move: 3 came in, or 1 went out. The API receives which one it was, and never just
  the result, because something may be sold meanwhile. A move is added to that, and a count
  keeps what `moved` was, to know what came after it. The stock is the last count plus what
  moved since then.
- What the user writes is a whole number. The operations apply from left to right: `+1` to the
  quantity that there is, and `3+1` starts again (`features/inventory/quantity.ts`). While the user
  writes them, the result goes beside the label.
- **The stock goes below 0 when more is sold than what was counted.** The user cannot count nor
  take out that much, but can add less than what it lacks. Its field shows `−2` with another
  character than the `-` of the keyboard, because `-2` takes out 2.

## Sales

- **What the customer has in the hand can always be sold:** without stock, deleted since it was
  added, or with a barcode that nobody loaded. The app asks what it needs and never says no.
- **What is not in the inventory is sold with Vender sin cargar** (`UnlistedForm`), which asks only for a name, how many and the
  price. The item is `is_unlisted`, and its product ID is already the one that the product will have. So adding it later joins its
  sales and its units to it. The same thing sold again gets the same ID, by its barcode or its name (`unlisted.ts`).
- **Until somebody adds it, it is pending** (`sales.ListPending`). The inventory counts them on the button for a new product, and
  its form goes through them one by one. Scanning one there also opens it. The user can take one out without adding it
  (`pending_product_dismissed`), which does not change its sales.
- **A sale keeps what it needs of each product:** the name and the price that the customer saw, and
  in its event also the cost and the taxes of that day. Changing the product later does not touch it.
- **It is never changed nor deleted.** It is cancelled, once, which gives back the stock and keeps it
  in the history.
- **The screen makes its ID,** with its first product. After losing an answer it asks again with the
  same one, and the sale is saved once. If the user changed it meanwhile, the answer is
  `sale_exists`.
- **The ticket (`A-0012`) is for people.** Its letter is that of the PC, which gets it when it is
  linked. If two got the same, because they did not see each other, the last one changes its own. What
  tells two sales apart is the ID.
- **Its day is the date that it was in the shop,** which is saved with it. Do not calculate it again
  from the time.
- **The one that is being made** (`features/sales/cart.svelte.ts`) is in the storage of the browser,
  like the preferences. It stays until it is charged or emptied.
- **A sale of only examples is an example too,** and is deleted with them.

## Receipts

- **A receipt is not an invoice.** It never asks ARCA for anything, and it always has a notice that says so. The shop can
  change its words, but not leave it empty.
- **A design is a list of components.** Each type is in two files of `features/receipts/components`: its fields, and its view.
  The editor makes the form from the fields. To add a type, add those files, its name in the texts and its line in
  `components/index.ts`. The backend does not change.
- **What shipped stays.** The shops have designs with the names of the types, the fields and the values, so none is renamed, taken
  out nor given another meaning. A new field has an initial value that leaves the old designs as they were.
- **A design never stops a receipt.** A field that is missing or cannot be has its initial value. A type that this version does not
  know is kept and not shown. A component that fails is left out. What every receipt needs is added if it lacks, and a design that
  cannot be read is replaced by that of the app.
- **`internal/receipts/testdata` has a design of each format that shipped.** When a release adds to the format, add another file.
  Never change those that are there.
- **An image has its own event** (`receipt_image_added`), so that changing a text does not send the images again. It never changes.
- **The design is one for all the PCs.** If two of them change it without seeing each other, the last one stays whole.
- **The user chooses the order, not the exact place,** because a receipt grows with the products of the sale. The products, the
  total and the notice are once in every receipt. The backend checks it too.
- **`Receipt.svelte` draws it everywhere:** in the editor, in the sale and on the paper. So what is seen is what is printed.
- **Everything that is printed goes in `shared/ui/Paper.svelte`,** which knows the width of the roll and the margins that the
  printer cannot reach. The invoices use the same width.

## Invoices

- **Charging does not invoice.** The user asks for the invoice from the sale, with "Ticket de ARCA". `lacksInvoice` marks in the
  list the sales that have none.
- **Selling never waits for ARCA.** Asking for an invoice only saves it as pending. `invoices.Office` sends it from
  the background, one at a time, and tries again while there is no internet or ARCA is down, which is common.
- **A sale is invoiced once.** Its number is saved (`invoice_sent`) before it is sent. If the answer is lost, the
  office first asks ARCA what it has with that number, and only then sends it again, with the same one. Any change here
  has to pass `TestALostAnswerDoesNotInvoiceTwice` and those around it.
- **Only the PC where it was asked for sends it.** Each one has its own point of sale, so two of them never want the
  same number.
- **An invoice is never changed nor deleted.** The one that ARCA rejected is worth nothing, and the sale can be invoiced
  again. An authorized one is undone with a credit note, which the app asks for when the sale is cancelled.
- **It says what the customer paid.** The cash that was rounded lowers the total, and the IVA with it.
- **The IVA of a product comes from the taxes in its price,** by their name: `IVA`, or one that starts so, such as
  `IVA_REDUCIDO`, and `EXENTO`. One without them has that of the settings. It uses the taxes of the day of the sale.
- **Tests and real invoices never mix.** ARCA has an environment for each, with its own certificate and numbers. A PC
  starts in that of the tests, and what is done there says that it is worth nothing.
- **There is no library for ARCA,** nor for the QR, on purpose: one that was tampered with could take the key and invoice for
  the shop. The signature (`internal/arca/cms.go`) uses only the standard library of Go, and the tests check it with openssl.
- **Ayuda says what each option does** (`help` in the texts of `invoices`). Change it with the option.
- **It prints with the dialog of Windows,** in the width of the roll that the receipt has. What must not be printed has `print:hidden`.

## Payments

- **Only cash is rounded, and always down.** By law (DNU 274/2019, art. 74) the difference is for the
  customer, and the shop has to say so in a sign. What it is rounded to is a setting, which starts
  at $ 10.
- The backend does not reject a sale that was rounded in another way, because the setting may have
  changed after the customer was told how much to pay. It only checks that it is less than the
  largest step.
- **The app sees a transfer only if the account is of Mercado Pago,** and connected in this PC. No bank tells
  the shops what arrives in a common way. In any other case, or without internet, who charges checks it. They can
  always charge without waiting.
- **Mercado Pago does not say whose a transfer is.** Only the exact amount and the time tell it. The app charges by
  itself if there is one that arrived after the cashier started to wait, and nobody else can be waiting for it:
  the shop has one PC, and no sale of the same amount was charged in the last half hour without seeing its transfer.
  Otherwise it shows them, and the cashier says. Any change here has to pass `internal/payments/transfers_test.go`.
- **A transfer pays one sale.** Its ID is saved with the payment. It can pay another one only if the first was cancelled.
- **The times are those of Mercado Pago,** because the clock of the PC may be wrong.
- **There is no library for Mercado Pago,** on purpose, as with ARCA. The client only reads.
- The methods are in `internal/payments/payments.go`. The sales keep them, so their values never
  change.

## Search

- `products.search_name` holds the name in lower case and without accents, as `Searchable`
  writes it. SQLite cannot compare that way by itself. Whatever changes a name has to write
  both, and changing `Searchable` needs a migration.
- A product is found by words of its name or by its whole barcode, so scanning also works.
- `features/inventory/highlight.ts` marks in the names what was found. It has to compare
  letters as `Searchable` does.
- What is searched is in the address, like the page, so that coming back keeps it.

## Barcodes

- **A scanner is a keyboard** that writes the code and presses Enter. That is why Enter in
  the barcode field looks for the code and goes on to the next field, instead of saving.
- **Scanning works from where a day starts.** In the home screen it starts a sale with the product. In
  the inventory it opens the product, or the form to add it.
- **Any code is accepted,** but only those that mean the same in every shop (EAN and UPC,
  with a right check digit) are looked for on the internet.
- **A QR of GS1 is the same product as its barcode.** It has a link with the number inside, and
  `barcodes.Normalize` keeps only that. The lot and the expiry date that it may have are ignored. Any other
  link is a code like the rest. The GS1 DataMatrix, as in medicines, is not read yet.
- **`internal/barcodes/sites.go` lists the sites,** in rounds and by preference. Those of a
  round are asked at once, and the next round only if the name or the photo is missing. To
  add one, write its find function and choose its place.
- **A site can fail or disappear.** It is skipped, and the log says why. The supermarkets
  have a public catalog, but do not offer it as a service, and may close it at any time.
- **Each site has its icon** in `features/inventory/sites.ts`, by its name in the backend. It is inside the app, so showing it
  asks nothing. While a search goes on, `ListPending` says which sites it waits for, and the form shows them.
- **The prices are asked store by store** (`internal/barcodes/prices.go`), so that the screen shows which ones are missing.
  What is suggested is the median, which an offer or a mistake of one store does not move. It is never put without
  the user. The price of the list of VTEX is not used, because that of some stores is wrong.
- **Mind the limits.** Per minute, Open Food Facts allows 15 searches and BarrasAR 60,
  which is why they are only asked for what the supermarkets do not know. The supermarkets
  do not publish theirs.
- **Only the barcode, or the name that is searched, leaves this PC,** never anything about the shop. Open Food Facts would
  like a contact address in the `User-Agent`: add one when the app has it.
- **What the user wrote is never replaced.** The form says which site each thing came
  from, as their licenses ask.
- **Tests never use the internet.** In Go, the client gets a fake transport; in the browser
  tests, use `fakeInternet`.

## Photos

- **A photo is known by its content.** Its address is its SHA-256, so the same photo is stored
  once, and another one has another address.
- A photo is a square of 512 pixels. A file with another shape opens `CropDialog`, whose
  canvas is already the result. From afar the whole photo fits, with white margins.
- That of the camera is the square that the dialog shows, so what the user sees is what they get.
- The camera is on only while its dialog is open, and the last one used is remembered.
- Windows gives access without asking, since Wails allows it when `Permissions` is empty in
  `main.go`. If anything is added there, add the camera too.
- `e2e/camera.spec.ts` uses the pretend cameras of the browser.

## API

- **The contract** is `internal/api/contract`. The frontend's types are generated from it.
- **Errors** carry a code. The frontend translates it in `shared/i18n/es/errors.ts`, and
  the type check fails if a code has no text. The message is for developers.
- In the contract, the constants of an enum start with the name of its type
  (`ErrorCodeNotFound`), or tygo does not generate a union.

## Texts

- Never write a text in a component: use `i18n.t`.
- Spanish (`shared/i18n/es`) defines which texts exist. A new language is another folder
  with the same shape, listed in `i18n.svelte.ts`; the type check reports what it lacks.
- Format dates and numbers with `Intl` and `i18n.language`.

## Window

- **Every screen is a `shared/ui/Screen.svelte`,** which puts its title, Volver and its
  main actions in the title bar. The window has no frame of its own (`Frameless` in
  `main.go`), so the bar also moves, maximizes and closes it.
- **The window is called as its screen,** such as `Inventario - Sectile POS`, which is what the taskbar shows. The title of
  `Screen` is enough. The home screen has none, so it shows the logo and the window is only `Sectile POS`.
- **The icon is in two files:** `frontend/public/icon.svg`, and `build/windows/icon.ico`, made from it with sizes from 16 to 256.
- What can be clicked in the bar does not move the window. For a new kind of control, add
  it to the two lists in `TitleBar.svelte`.
- **It has to fit in the smallest window,** 640 × 480, where the search gets
  narrower. `e2e/window.spec.ts` checks every screen: add the new ones there.
- In a browser there are no window buttons, and `shared/appWindow.ts` must not be called.

## Buttons

- **In the title bar they are only an icon** (`iconOnly`), which says what it does on hover
  or with the focus. So are those over a photo.
- What saves, charges, confirms or opens a section always has its text, because a wrong
  guess there is costly. Nor does an icon alone replace a text that nobody would guess.
- `primary` is for the action that a screen or dialog is for: one at most.
- The help of a field shows only while the focus is in it. What the user has to see from
  elsewhere, such as the answer of a search, is its `status`.

## Styles

Colors are the tokens in `app/app.css`, which define the light and the dark theme. Never
use a raw color in a component.

- **Neither theme uses pure white or black,** because the app is looked at all day. Text has a contrast of
  at least 4.5 with what is behind it, and the border of a field (`field`) at least 3. Check both
  themes when a token changes.
- `surface` is for what lies on the `canvas`, `raised` for what floats over it, such as a dialog or a
  list, and `selected` for the chosen row.
- `danger` is for errors, losses and what deletes. `warning` is for what can wait, such as a stock of 0.
- A button is at least 44 px high, so that a finger does not miss it.

## Keyboard

Everything can be done without a mouse, and nothing has to be memorized: each button shows
its key, and F1 lists those of the screen. Those with only an icon show it on hover, and all
at once while Ctrl is held.

**Screens name an action, never a key.** `shared/keyboard/actions.ts` says which keys each
action has, so that a key means the same everywhere:

| Action | Keys |
|--------|------|
| Move | Arrows, 8 4 6 2 |
| Accept | Enter, which clicks the focused button |
| Go back or cancel | Escape, 0, /. Not 0 where there is something to write |
| Do what is most frequent in the screen | * |
| Open what the home screen warns about | 0 |
| Explain the screen | F4 |
| Add | + |
| Remove | - |
| Change how many are being sold | + and - |
| Empty the sale | F9 |
| Take to Excel, or bring from it | F10 |
| Change page | Page Up and Page Down, 9 and 3 |
| Change day | Left and right, 4 and 6 |
| Move in a form | Arrows. In the list of a field, up and down choose from it. Left and right leave a text from its edges |
| Show the variables | F4 |
| Sell what is not in the inventory | F2 |
| Search | F3. Enter goes to the results, and Escape clears it |
| Show what was deleted | F8. There, + restores |
| Refresh, copy | F2, F3 |
| Zoom a photo | + and - |
| Update the app, see what changes | F6, F7 |
| List the shortcuts | F1 |

What a digit does depends on the kind of screen:

- **Menu:** it chooses the option in that position. Use `KeypadGrid`: the digits of an
  option decide both its place and its key, so the screen always matches the numpad.
- **List:** it moves or changes page, as printed on the numpad. Use `moveFocus`, mark the
  selected item with `aria-current`, and keep one selected at all times. `scrollArea` is
  for content with nothing to select.
- **Field:** it writes, and so do + and -. Only Escape and the / of the numpad go back:
  use `isForm` in the `Screen`, or `leaveForm` in a dialog. Enter saves, with `submits`,
  except in the field for a barcode.
  - `moveInForm` in the `<form>` makes the arrows go to the nearest field or button, and `focusFirst`
    puts the focus where they start.
  - Each one has a `digit`, shown beside its name, and is placed as on the numpad when
    the form is a grid, as in the product. 3 saves. While writing it needs Ctrl
    (Ctrl + 5), because alone it is part of the text. Alt does not work: Windows uses it to
    write characters by their number.

**The numpad is enough** to sell, charge, add stock and load what has a barcode:

- **Its / is Escape,** also in a field. The / of the letters is a part of the text, and so is any / in a date.
  To divide in a quantity, use the one of the letters.
- **Its arrows work without Num Lock,** also in a field.
- **In a field for money, + writes three zeros:** 5+ is 5000.
- **\* belongs to the button with the action `quick`,** which always shows it. In a `Choice` with
  `quickLabel` it goes to the next option. It writes in a field, unless the field is marked with `data-leaves-quick`.
- In the tests, Playwright presses the numpad without Num Lock. `e2e/numpad.spec.ts` has how to press it with it on.

Rules:

- **A shortcut is a click.** Give `action` to a `Button`. Its keys work while it is on the
  screen and do nothing while it is disabled. There are no shortcuts without a button.
- **No key deletes or charges on its own.** Such an action opens a `ConfirmDialog`, where
  Enter confirms. A held key acts once, so one press never opens and confirms. If the action takes long, give
  it a `progress`: the dialog says that and cannot be closed until it ends.
- **A scanner out of a field does nothing.** It writes like a keyboard, so its digits would
  click buttons, its `-` would ask to delete and its Enter would accept. Out of a field, a
  character waits 50 ms for another one: three in a row are a scan and are ignored, and so is
  an Enter that comes that soon. In the tests, press such keys with `pressSlowly` (`e2e/keys.ts`).
- **A screen that is for scanning listens with `onScan`** (`shared/keyboard/scanner.ts`). It gets the
  code wherever the focus is, even in a dialog, and the field that had the focus stays as it was.
- **Leaving a form asks first** if something written would be lost: give `onback` to the
  `Screen`. What a scanner filled in does not count, because scanning again brings it back.
- **An option that does nothing yet is `disabled`** and says so. The arrows skip it.
- **F5 is not available,** because it reloads the page.
- An open dialog blocks the shortcuts behind it. Two buttons with the same key are an
  uncaught error, which fails the browser tests.

## Preferences

Language and theme belong to each PC, so they live in its browser storage and not in the
database. The theme is that of Windows until the user chooses one.

**Developer mode** (`shared/developerMode.svelte.ts`) is another one. What is not for who
runs a shop, such as the logs, shows in the settings only while it is on. It also adds
example products (`internal/products/examples.go`), which are marked so that they can be
deleted without touching the rest. Saving one makes it a product like any other.

## Logs

- One file holds both sides. `source` says which one wrote each entry.
- Entries are in English and are not translated. Uncaught frontend errors are sent on
  their own; the backend logs an error once, where it handles it.
- **The log is not a business record.** It rotates and the user can clear it. Facts such as
  a completed sale go in the database; the log gets at most a technical line about them.
