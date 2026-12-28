# What must not be forgotten

Facts that are easy to miss and costly to learn late. How the code is written is in
[conventions.md](conventions.md). Update an entry when it stops being true.

## The data of the shop is in one place

- **Without a folder for the copies there is no backup.** Everything is in `%APPDATA%\POS` of one
  PC, and if its disk fails it is lost. The app cannot choose the folder by itself, so home warns
  until the user does, and when the last copy is more than a day old. The folder `backups` is not
  a backup: it is on the same disk.
- **Up to an hour of work may be only in this PC,** and more if the drive is not there. The copy of
  when the app closes does not happen if Windows shuts down or the power goes off before.
- **Another PC is not a backup.** It covers a disk that breaks, but what is deleted by mistake is
  deleted in all of them, and a fire or a theft can take them all.
- **A copy without the folder `pos-photos` has no photos.** Whoever moves a copy to another place has to take that
  folder too. Restoring says how many are missing, and works again once they are there. Each photo is there only
  once, so one that the drive damages is lost for all the copies, unless the PC still has it.
- **A version from before December 26, 2026 restores the new copies without photos,** and does not say it.
- **The copies are not encrypted.** Who has the drive or the account of the cloud can read them: the
  costs, the profits and the sales. That is one more reason to keep tokens and keys out of
  `pos.db`.
- **Copying only `pos.db` loses data.** While the app is open, the latest changes are in
  `pos.db-wal`: a copy of `pos.db` alone was tried, and it opened without the product that
  had just been saved. Close the app before copying the folder. From the code, use
  `VACUUM INTO`, which writes a whole copy with the app open.
- **Migrations go only forward.** They run when the app opens, and the version before can no
  longer read the file. A migration that fails leaves everything as it was. For one that is
  wrong and does not fail, the way back is the copy that the app made before it, in `backups`:
  close the app, delete `pos.db`, `pos.db-wal` and `pos.db-shm`, put the copy in their place with
  the name `pos.db`, and open the version before. What was done after the copy is lost. The daily
  copies only help if they are older than the new version.
- **`pos.db.made` tells that there was a database.** If `pos.db` is gone, such as because an antivirus took it, the app says so
  instead of opening with nothing. Deleting both files is starting again. A PC has it since the first time that it opens a
  version from after December 28, 2026.
- **The last seconds of a sale that is being made can be lost** if the power goes off, because the
  browser takes a while to write its storage to the disk. One that was charged is not lost.

## What the sales do not know yet

- **Quantities are whole.** What is sold by weight (cheese, cold cuts, bread) does not fit
  yet, nor do the codes that scales print, which start with 2 and carry the weight or the
  price.
- **A ticket can be repeated.** After restoring an old copy, the next sales use again the numbers of
  those that were lost, which some customers may have. An invoice has its own number, which
  ARCA gives. It also happens with two PCs that got the same letter, until they see each other.
- **A tax is only "a tax".** `is_tax` leaves it out of the profit, but only its name says that it is
  IVA, and the invoices need that. Deleting such a variable leaves its percentage in
  the prices as a common one, which then counts as profit. The app warns about it.

## Receipts

- **They have not been printed on a real printer yet.** The width was checked in PDFs of 58 and 80 mm. Each printer has its own
  margins, so the first thing is "Imprimir prueba".
- **The shop can change the notice that a receipt is not an invoice.** ARCA asks for the usual words in the remitos (RG 1415), and
  whether it does for this receipt was not confirmed with an accountant.
- **A receipt does not replace the invoice.** The app marks the sales without one, but it does not stop anybody from leaving them so.
- **All the PCs share the width of the paper.** A shop with printers of two widths has to choose one.

## Invoices

- **The real ARCA has not answered to this app yet.** It was written from its manuals, and tested with a server that follows them
  (`internal/arca/arcatest`). Before the first real invoice, each kind that the shop uses has to be made in the
  environment for tests, and an accountant should look at one.
- **The key of a PC is not in the copies** nor goes to the other PCs. A new PC, another user of Windows or a new installation
  needs another certificate. It is free and takes minutes. A certificate lasts two years, and the app warns before it ends.
- **An invoice waits for the PC where it was asked for.** If that one breaks before sending it, no other one sends it. It
  shows as pending in all of them, and it can be discarded there only if it did not get a number.
- **Two PCs that do not see each other can invoice the same sale,** each with its own point of sale. Both are valid, and one
  needs a credit note.
- **ARCA accepts an invoice of products only up to 5 days late.** After that long without internet, it goes with the date on
  which it is sent, and not with that of the sale.
- **Not covered:** internal taxes, which count as part of the base of the IVA, perceptions, invoices M and those in dollars, credit
  notes for a part of a sale, and the CAEA for shops without internet. The paper of an invoice to a final consumer tells the
  IVA (law 27.743), but not other national taxes.
- **The city of Buenos Aires asks for the Ingresos Brutos in the ticket** from January 1, 2027 (AGIP 169/2026 and 339/2026), of those
  that are not monotributistas. It is not there yet.
- **The rules change.** From which total the customer has to be identified is a setting for that reason.

## What the PCs share

- **A PC with an older version shows less than the others.** It keeps the events that it does not understand and
  passes them on, but does not show what they say until it is updated. Then it makes its tables again by itself.
  If a new type changes the stock, the two versions show different quantities meanwhile, so say it in the notes of
  that version.
- **What is already in other PCs cannot be changed:** the format of the events, that of the admissions
  (`Admission.message`) and what an event does. A rule that changes gives different stocks in two PCs
  until both are updated.
- **PCs with another `protocol` do not connect** (`internal/network/message.go`). Going up means
  updating all of them on the same day, so only do it when they could not understand each other.
- **Taking a PC out of the network does not delete what it has.** One that was stolen keeps the costs, the
  profits and the sales on its disk, and only the encryption of Windows (BitLocker) would protect them. It
  also goes on sharing with those that do not know yet that it is out, and what it tells them stays.
- **Joining two variables cannot be undone,** nor can linking two PCs. The way back is the copy that each one
  kept in `backups`, and what was sold later is not there.
- **Separating two products is not as if they had never been joined.** Cancelling a sale of the one that goes out,
  from before, gives the units to the one that stays. What another PC said of any of them without knowing also goes
  to that one, and may show as something to review. If two PCs separate them without seeing each other, the one that
  goes out is there twice, and the app asks to join them.
- **The copies of `backups` from before linking, restoring or repairing stay for ever,** each one as large as the
  data. Whoever needs the space can delete them by hand.
- **Two variables can lead to each other** if two PCs changed them without seeing each other. The
  products that use them have no price, and the sale asks for it, until somebody changes one.
- **Two PCs with the same disk, because it was cloned, take each other for themselves.** They never find each other. In
  one of them, close the app, delete `device.key` and open it again: it gets an identity of its own, and can be linked.
- **A repair recovers what can be read, and nothing else.** Without a copy nor another PC, what was in a damaged page is
  lost. If the last changes are lost, nothing tells how many they were. It does not notice a letter or a digit that
  changed inside a text either. The examples that the copy does not have are lost, and maybe the network, so that the PC
  has to be linked again.
- **Counting while another PC is not connected can be wrong.** What it sold before the count is taken
  out of it once it arrives, although those units were no longer on the shelf. The form warns.
- **Who knows the code gets everything,** the costs and the profits too. There are no users yet.
- **Who gets into the GitHub account of the app can run anything in every PC,** because the updates come from there and
  run as an administrator. That account needs two-factor authentication.
- **Windows says that it does not know the installer** (SmartScreen), because it is not signed. That
  needs a certificate, which is paid every year.
- **Two real PCs were not linked yet.** Those of a shop found each other, but the code did not arrive. The tests pass on
  Linux and in an emulator of Windows, which says nothing about the firewall, the wifi or the camera.

## Excel

- **The files were only opened with LibreOffice** and with openpyxl, a library of Python, not with the Excel of Microsoft. Try one
  there before relying on it.
- **An import stops this PC from selling while it saves.** 20,000 new products took 13 seconds.
- **What an import and an export need was measured** on December 27, 2026, on Linux. Exporting 330,000 sales with 990,000 things took
  12 seconds and 11 MB of memory, and 150,000 products 4 seconds and 17 MB. The preview of 150,000 products took 12 to 16 seconds
  and some 230 MB, because the products are in memory. So an import has at most 200,000 rows (`MaxImportRows`).
- **Going back after an import is by hand.** The copy is in `backups`, and putting it in its place loses what was done since then.

## Integrations

- **Never call the internet inside a transaction,** nor make a sale wait for it. It is saved
  first, and what is pending (a payment, an invoice) is tried again apart.
- **Tokens and keys are not settings.** The token of Mercado Pago and the private key of ARCA
  can move money and invoice for the shop. Keep them out of `pos.db`, the log and the
  frontend. `internal/secrets` encrypts them, with DPAPI on Windows. That does not stop a program that already runs as
  the same user.
- **Mercado Pago does not promise to show the transfers to an alias** in its search of payments. Other people saw it in
  real accounts, and it was never tried here with a real one. If it changes, the cashier checks them as before.
- **Two PCs can see the same transfer.** So with more than one, the cashier always says whose it is.
- **The API has no users or passwords.** That is safe because only the window reaches it. The other
  PCs do not use it: they have their own connection, where each one proves who it is.
- **The supermarkets do not promise their catalog.** It is public, but not offered as a
  service, so it can change or close any day. Nothing that is needed to sell may depend on it.

## What was measured

On December 25, 2026, with 20,000 products and 5,000 photos (160 MB), on Linux: a page of the
inventory took 10 ms, its 24 photos 2 ms, the slowest search 45 ms, and saving a product 4 ms
at most. Copying the file and turning it into events took 2 seconds, once. A copy for the folder of
the user took half a second, and saving a product meanwhile 24 ms at most. Speed is not a
problem for a shop of this size, so do not add caches or indexes without measuring first.
`products_by_date` was measured: without it, a page took 46 ms.

On December 26, with 200,000 sales (five years at 110 a day): saving one took 1 ms, and a day of the
history another. `sales_by_ticket` was measured: without it, saving one took 31 ms.
With 200,000 invoices, the list took 3 ms, and what the home screen asks 29 ms.

Copying 110,000 sales, 1,000 products and 300 photos (144 MB) to an empty PC took 37 seconds, with both
apps on the same machine. Saving a sale meanwhile took 2 ms, and 62 at most. `GET /api/network` took
1 ms, and up to 20 while copying.

Linking two PCs that had 20,000 products (5,500 of them in both) and 50,000 sales each: 34 seconds to
compare them, 13 to join them, and one minute more until both had everything. Each one could go on
selling meanwhile. The list of what was left to review, 500 products, took half a second.

Making the tables again from 220,000 events (200,000 sales, 200 MB) took 58 seconds. Meanwhile a sale took 2 ms,
and 41 at most. Repairing that same file, with 31 of its pages damaged, took 54, and nobody can use the app until
it ends. Checking that another PC shows the same took 0.2 seconds, with 20,000 products besides those sales.
