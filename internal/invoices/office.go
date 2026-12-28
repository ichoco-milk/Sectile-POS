package invoices

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"pos/internal/arca"
	"pos/internal/background"
	"pos/internal/database"
	"pos/internal/events"
	"pos/internal/sales"
	"pos/internal/store"
)

const (
	// interval is how often it looks for invoices that nobody told it about, such as after restoring a copy.
	interval = time.Minute
	// firstRetry is what it waits after a failure, and twice as much after each other one, up to lastRetry.
	firstRetry = time.Minute
	lastRetry  = 30 * time.Minute
	// saveTimeout is for what ARCA said, which has to be kept even if the app is being closed.
	saveTimeout = 10 * time.Second
	// maxLost is how many of the last vouchers it looks at to find one that this PC forgot.
	maxLost = 20
	// maxNumbers is how many numbers it tries for an invoice, in case that somebody else uses them at once.
	maxNumbers = 3
)

// Office sends to ARCA the invoices that were asked for in this PC, one at a time.
type Office struct {
	connection *database.Connection
	keyring    *Keyring
	newClient  func(isTest bool) *arca.Client
	logger     *slog.Logger
	wake       chan struct{}

	// loggingIn is for the ticket, which ARCA gives once.
	loggingIn sync.Mutex

	mu      sync.Mutex
	problem *Problem
}

// Problem is why the invoices are not sent.
type Problem struct {
	Reason arca.Reason
	// Code and Message are what ARCA said, if it did.
	Code    string
	Message string
}

// NewOffice returns one that does nothing until Start. arca.NewClient gives the client of each environment.
func NewOffice(connection *database.Connection, keyring *Keyring, newClient func(isTest bool) *arca.Client, logger *slog.Logger) *Office {
	return &Office{connection: connection, keyring: keyring, newClient: newClient, logger: logger, wake: make(chan struct{}, 1)}
}

// Keyring returns that of this PC.
func (o *Office) Keyring() *Keyring { return o.keyring }

// Start sends the invoices until the function that it returns is called.
func (o *Office) Start() (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		var failures int
		for {
			wait := interval
			err := background.Contain(o.logger, "send invoices", func() error { return o.sendAll(ctx) })
			if err != nil && ctx.Err() == nil {
				wait = min(firstRetry<<min(failures, 10), lastRetry)
				failures++
				o.logger.Warn("invoices not sent", "error", err, "retry_in", wait)
			} else {
				failures = 0
			}
			select {
			case <-ctx.Done():
				return
			case <-o.wake:
				failures = 0
			case <-time.After(wait):
			}
		}
	}()
	return func() {
		cancel()
		<-stopped
	}
}

// Wake makes it send what is pending now.
func (o *Office) Wake() {
	select {
	case o.wake <- struct{}{}:
	default: // It is already going to.
	}
}

// sendAll sends those that are pending. It returns why some were not.
func (o *Office) sendAll(ctx context.Context) error {
	var ids []string
	err := o.use(ctx, func(db *sql.DB) (err error) {
		ids, err = store.New(db).ListUnfinishedInvoices(ctx, o.connection.DeviceID())
		return err
	})
	if err != nil {
		return fmt.Errorf("list the pending invoices: %w", err)
	}
	var failures []error
	// If ARCA does not work for one, it will not for the rest of its environment.
	failed := map[bool]bool{}
	for _, id := range ids {
		var row store.Invoice
		var request requested
		err := o.use(ctx, func(db *sql.DB) (err error) {
			row, request, err = find(ctx, store.New(db), id)
			return err
		})
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			// It says nothing about ARCA, nor about the other invoices.
			failures = append(failures, fmt.Errorf("read invoice %s: %w", id, err))
			continue
		}
		if !failed[row.IsTest] {
			err = background.Contain(o.logger, "send an invoice", func() error { return o.send(ctx, row, request) })
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("invoice %s: %w", id, err))
			// Neither of these is about the others.
			failed[row.IsTest] = arca.ReasonOf(err) != arca.ReasonRefused && !errors.Is(err, background.ErrPanicked)
		}
	}
	o.setProblem(errors.Join(failures...))
	return errors.Join(failures...)
}

func (o *Office) setProblem(err error) {
	var problem *Problem
	if cause, ok := errors.AsType[*arca.Error](err); ok {
		problem = &Problem{cause.Reason, cause.Code, cause.Message}
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.problem = problem
}

// use runs something quick with the database.
func (o *Office) use(ctx context.Context, run func(db *sql.DB) error) error {
	var err error
	if failure := o.connection.Use(ctx, func(db *sql.DB) { err = run(db) }); failure != nil {
		return failure
	}
	return err
}

// save runs a transaction, even if the app is being closed.
func (o *Office) save(ctx context.Context, run func(ctx context.Context, queries *store.Queries) error) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), saveTimeout)
	defer cancel()
	return o.use(ctx, func(db *sql.DB) error {
		return events.InTransaction(ctx, db, func(queries *store.Queries) error { return run(ctx, queries) })
	})
}

// record keeps what happened with an invoice.
func (o *Office) record(ctx context.Context, eventType, id string, data any) error {
	return o.save(ctx, func(ctx context.Context, queries *store.Queries) error {
		return record(ctx, queries, eventType, id, data)
	})
}

// recordSent writes down the number of an invoice that is about to go to ARCA. It returns false if it no longer has to: while
// this PC was talking with ARCA, somebody may have discarded it or cancelled its sale. After this, it cannot be discarded.
func (o *Office) recordSent(ctx context.Context, row store.Invoice, request requested, attempt sent) (isWanted bool, err error) {
	err = o.save(ctx, func(ctx context.Context, queries *store.Queries) error {
		current, _, err := find(ctx, queries, row.ID)
		if err != nil || current.Status != string(StatusPending) {
			return err
		}
		// If there was another attempt, ARCA may have it, and discarding it would not tell.
		if current.Number == nil && !request.isCredit() {
			err := checkSale(ctx, queries, row.SaleID)
			if errors.Is(err, ErrSaleCancelled) {
				return record(ctx, queries, DiscardedType, row.ID, discarded{ID: row.ID})
			}
			if err != nil && !errors.Is(err, sales.ErrNotFound) {
				return err
			}
		}
		isWanted = true
		return record(ctx, queries, SentType, row.ID, attempt)
	})
	return isWanted, err
}

// send gets an invoice authorized, and never twice. Whether ARCA has it is only known when it answers, so before asking for
// the CAE this PC writes down the number that it uses. The next time, it first asks what ARCA has with that number.
func (o *Office) send(ctx context.Context, row store.Invoice, request requested) error {
	attempt := sent{ID: row.ID, Attempt: row.Attempt}
	if row.Number != nil && row.Day != nil {
		attempt.Number, attempt.Day = *row.Number, *row.Day
	}
	if attempt.Number == 0 && !request.isCredit() {
		wasCancelled := false
		err := o.use(ctx, func(db *sql.DB) error {
			err := checkSale(ctx, store.New(db), row.SaleID)
			if wasCancelled = errors.Is(err, ErrSaleCancelled); wasCancelled || errors.Is(err, sales.ErrNotFound) {
				return nil
			}
			return err
		})
		if err != nil {
			return err
		}
		if wasCancelled {
			return o.record(ctx, DiscardedType, row.ID, discarded{ID: row.ID})
		}
	}
	client := o.newClient(row.IsTest)
	access, err := o.logIn(ctx, client, row.IsTest, request.Issuer.CUIT)
	if err != nil {
		return err
	}
	err = o.sendWith(ctx, client, access, row, request, attempt)
	if arca.ReasonOf(err) == arca.ReasonTicket {
		// ARCA gives another one the next time.
		return errors.Join(err, o.keyring.setTicket(row.IsTest, arca.Ticket{}))
	}
	return err
}

func (r requested) isCredit() bool { return r.Credited != nil }

func (o *Office) sendWith(ctx context.Context, client *arca.Client, access arca.Access, row store.Invoice, request requested, attempt sent) error {
	if attempt.Number > 0 {
		found, err := client.Find(ctx, access, request.PointOfSale, request.Type, attempt.Number)
		switch {
		case err == nil && request.is(found):
			return o.recordAuthorized(ctx, row.ID, attempt.Number, found.Day, found.Authorization)
		case err != nil && !errors.Is(err, arca.ErrNotFound):
			return err
		case row.Status == string(StatusDiscarded):
			// Somebody in another PC did not want it, and ARCA does not have it.
			return o.record(ctx, RejectedType, row.ID, rejected{ID: row.ID, Attempt: attempt.Attempt, Notes: []note{}})
		case err == nil:
			attempt.Number = 0 // It is that of another one.
		}
	} else if found, number, err := o.findForgotten(ctx, client, access, row, request); err != nil || number > 0 {
		if err != nil {
			return err
		}
		return o.recordAuthorized(ctx, row.ID, number, found.Day, found.Authorization)
	}

	today := time.Now().In(arca.Zone).Format(time.DateOnly)
	for range maxNumbers {
		number := attempt.Number
		if number == 0 {
			last, err := client.LastNumber(ctx, access, request.PointOfSale, request.Type)
			if err != nil {
				return err
			}
			number = last + 1
		}
		// With the same number, ARCA cannot authorize it twice, even if what was sent before is still on its way.
		if number != attempt.Number || attempt.Day != today {
			attempt = sent{ID: row.ID, Attempt: attempt.Attempt + 1, Number: number, Day: today}
			if isWanted, err := o.recordSent(ctx, row, request, attempt); err != nil || !isWanted {
				return err
			}
		}
		authorization, err := client.Authorize(ctx, access, request.voucher(attempt))
		if err == nil {
			return o.recordAuthorized(ctx, row.ID, attempt.Number, attempt.Day, authorization)
		}
		rejection, isRejection := errors.AsType[*arca.Rejection](err)
		if !isRejection {
			return err
		}
		if rejection.IsNumberTaken() {
			found, err := client.Find(ctx, access, request.PointOfSale, request.Type, attempt.Number)
			if err == nil && request.is(found) {
				return o.recordAuthorized(ctx, row.ID, attempt.Number, found.Day, found.Authorization)
			}
			if err == nil {
				attempt.Number = 0
				continue
			}
			if !errors.Is(err, arca.ErrNotFound) {
				return err
			}
			last, err := client.LastNumber(ctx, access, request.PointOfSale, request.Type)
			if err != nil {
				return err
			}
			if last+1 != attempt.Number {
				attempt.Number = 0
				continue
			}
			// The number is right, so it is the date: that of this PC is before the last invoice.
		}
		o.logger.Warn("ARCA rejected an invoice", "invoice", row.ID, "error", err)
		return o.record(ctx, RejectedType, row.ID, rejected{ID: row.ID, Attempt: attempt.Attempt, Notes: newNotes(rejection.Notes)})
	}
	return &arca.Error{Reason: arca.ReasonUnavailable, Code: "number"}
}

func (o *Office) recordAuthorized(ctx context.Context, id string, number int64, day string, authorization arca.Authorization) error {
	return o.record(ctx, AuthorizedType, id, authorized{
		ID: id, Number: number, Day: day, CAE: authorization.CAE, CAEDue: authorization.DueDay, Notes: newNotes(authorization.Notes),
	})
}

// is tells whether what ARCA has with a number that this PC sent is this one. Nobody else uses its point of sale. The date can
// be that of an older attempt.
func (r requested) is(found arca.Found) bool {
	return found.TotalCents == r.TotalCents && found.DocType == r.Receiver.DocType && found.DocNumber == r.Receiver.DocNumber
}

func (r requested) voucher(attempt sent) arca.Voucher {
	voucher := arca.Voucher{
		PointOfSale: r.PointOfSale, Type: r.Type, Number: attempt.Number, Day: attempt.Day,
		DocType: r.Receiver.DocType, DocNumber: r.Receiver.DocNumber, Condition: r.Receiver.Condition,
		TotalCents: r.TotalCents, NetCents: r.NetCents, ExemptCents: r.ExemptCents,
	}
	for _, vat := range r.VAT {
		voucher.VAT = append(voucher.VAT, arca.VAT(vat))
	}
	if invoice := r.Credited; invoice != nil {
		voucher.Credited = &arca.Credited{
			PointOfSale: invoice.PointOfSale, Type: invoice.Type, Number: invoice.Number, CUIT: r.Issuer.CUIT, Day: invoice.Day,
		}
	}
	return voucher
}

// findForgotten looks for an invoice that this PC sent, but does not know that it did because an old copy was restored
// since. Its number is one of the last ones, and is of no other invoice. It returns 0 if there is none.
func (o *Office) findForgotten(ctx context.Context, client *arca.Client, access arca.Access, row store.Invoice, request requested) (arca.Found, int64, error) {
	isOld := false
	err := o.use(ctx, func(db *sql.DB) error {
		run, err := store.New(db).GetCurrentRun(ctx)
		isOld = run.ID != row.RunID
		return err
	})
	if err != nil || !isOld {
		return arca.Found{}, 0, err
	}
	last, err := client.LastNumber(ctx, access, request.PointOfSale, request.Type)
	if err != nil {
		return arca.Found{}, 0, err
	}
	requestedOn := time.UnixMilli(row.RequestedAt).In(arca.Zone).Format(time.DateOnly)
	for number := last; number > max(0, last-maxLost); number-- {
		isKnown := false
		err := o.use(ctx, func(db *sql.DB) (err error) {
			isKnown, err = store.New(db).IsInvoiceNumberKnown(ctx, store.IsInvoiceNumberKnownParams{
				PointOfSale: request.PointOfSale, Type: int64(request.Type), Number: number, IsTest: row.IsTest,
			})
			return err
		})
		if err != nil {
			return arca.Found{}, 0, err
		}
		if isKnown {
			continue
		}
		found, err := client.Find(ctx, access, request.PointOfSale, request.Type, number)
		if errors.Is(err, arca.ErrNotFound) {
			continue
		}
		if err != nil {
			return arca.Found{}, 0, err
		}
		if found.Day < requestedOn {
			break
		}
		if request.is(found) {
			return found, number, nil
		}
	}
	return arca.Found{}, 0, nil
}

// logIn uses the ticket that there is while it lasts.
func (o *Office) logIn(ctx context.Context, client *arca.Client, isTest bool, cuit string) (arca.Access, error) {
	o.loggingIn.Lock()
	defer o.loggingIn.Unlock()
	key := o.keyring.get(isTest)
	if key.Ticket.IsValid(time.Now()) {
		return arca.Access{Ticket: key.Ticket, CUIT: cuit}, nil
	}
	credentials, err := key.credentials()
	if err != nil {
		return arca.Access{}, err
	}
	ticket, err := client.Login(ctx, credentials)
	if err != nil {
		return arca.Access{}, err
	}
	if err := o.keyring.setTicket(isTest, ticket); err != nil {
		// It works until the app is closed.
		o.logger.Error("the ticket of ARCA was not kept", "error", err)
	}
	return arca.Access{Ticket: ticket, CUIT: cuit}, nil
}

// SetPointOfSale returns ErrPointTaken if another PC invoiced with it.
func (o *Office) SetPointOfSale(ctx context.Context, db *sql.DB, isTest bool, pointOfSale int64) error {
	const maxPointOfSale = 99_998
	if pointOfSale < 1 || pointOfSale > maxPointOfSale {
		return fmt.Errorf("%w: a point of sale is from 1 to %d, got %d", ErrInvalid, maxPointOfSale, pointOfSale)
	}
	isTaken, err := store.New(db).IsPointOfSaleTaken(ctx, store.IsPointOfSaleTakenParams{
		PointOfSale: pointOfSale, IsTest: isTest, DeviceID: o.connection.DeviceID(),
	})
	if err != nil {
		return fmt.Errorf("find who uses point of sale %d: %w", pointOfSale, err)
	}
	if isTaken {
		return fmt.Errorf("point of sale %d: %w", pointOfSale, ErrPointTaken)
	}
	return o.keyring.setPointOfSale(isTest, pointOfSale)
}

// Check tries the connection with ARCA as if it were to invoice. It returns the points of sale that there are, which can be
// none in the environment for tests.
func (o *Office) Check(ctx context.Context, isTest bool) ([]int64, error) {
	var settings Settings
	err := o.use(ctx, func(db *sql.DB) (err error) {
		settings, err = GetSettings(ctx, db)
		return err
	})
	if err != nil {
		return nil, err
	}
	client := o.newClient(isTest)
	if err := client.CheckStatus(ctx); err != nil {
		return nil, err
	}
	access, err := o.logIn(ctx, client, isTest, settings.CUIT)
	if err != nil {
		return nil, err
	}
	points, err := client.PointsOfSale(ctx, access)
	if arca.ReasonOf(err) == arca.ReasonTicket {
		return nil, errors.Join(err, o.keyring.setTicket(isTest, arca.Ticket{}))
	}
	if err == nil {
		o.Wake()
	}
	return points, err
}

// Overview is how the invoices are, in the environment of this PC.
type Overview struct {
	// IsReady tells whether this PC can invoice.
	IsReady bool
	IsTest  bool
	// PendingCount is also of the other PCs. PendingSince is the oldest one, or zero.
	PendingCount int64
	PendingSince time.Time
	// ToCheckCount is how many need somebody.
	ToCheckCount int64
	// CertificateEndsAt is zero if there is none.
	CertificateEndsAt time.Time
	// Problem is why those of this PC were not sent, or nil.
	Problem *Problem
}

// GetOverview returns how the invoices are.
func (o *Office) GetOverview(ctx context.Context, db *sql.DB) (Overview, error) {
	overview := Overview{IsTest: o.keyring.IsTest()}
	state := o.keyring.State(overview.IsTest)
	overview.CertificateEndsAt = state.CertificateEndsAt
	err := events.InSnapshot(ctx, db, func(queries *store.Queries) error {
		settings, err := readSettings(ctx, queries)
		if err != nil {
			return err
		}
		overview.IsReady = isReady(settings, state)
		pending, err := queries.GetPendingInvoices(ctx, overview.IsTest)
		if err != nil {
			return err
		}
		if overview.PendingCount = pending.Total; pending.Total > 0 {
			overview.PendingSince = time.UnixMilli(pending.Oldest)
		}
		toCheck, err := queries.ListInvoicesToCheck(ctx, store.ListInvoicesToCheckParams{IsTest: overview.IsTest, Count: maxToCheck})
		overview.ToCheckCount = int64(len(toCheck))
		return err
	})
	if err != nil {
		return Overview{}, fmt.Errorf("read how the invoices are: %w", err)
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if overview.PendingCount > 0 {
		overview.Problem = o.problem
	}
	return overview, nil
}
