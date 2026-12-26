package invoices

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"pos/internal/arca"
	"pos/internal/events"
	"pos/internal/formula"
	"pos/internal/store"
)

const (
	// SettingsType is that of the events that change who invoices.
	SettingsType = "invoice_settings_changed"
	// settingsID is the same in every PC, because there is only one.
	settingsID = "invoice_settings"

	maxTextChars = 200
)

// IssuerCondition is what the shop is for the IVA. The events keep it, so its values never change.
type IssuerCondition string

const (
	// IssuerMonotributo makes invoices C, which do not tell the IVA.
	IssuerMonotributo IssuerCondition = "monotributo"
	// IssuerRegistered is a responsable inscripto, who makes invoices A and B.
	IssuerRegistered IssuerCondition = "registered"
)

// NoVAT is the IVA of what is exempt, and in an invoice C also of the rest.
const NoVAT = -1

// Settings are the same in every PC of the shop.
type Settings struct {
	Issuer
	// IdentifyFromCents is from which total on a final consumer has to say who they are.
	IdentifyFromCents int64
	// DefaultVAT is that of what was sold without one in its price, in basis points, or NoVAT.
	DefaultVAT int64
}

// Issuer is who invoices, as it goes in each invoice.
type Issuer struct {
	// Condition is empty until somebody says it.
	Condition IssuerCondition `json:"condition"`
	// CUIT has 11 digits.
	CUIT        string `json:"cuit"`
	Name        string `json:"name"`
	Address     string `json:"address"`
	GrossIncome string `json:"grossIncome"`
	// StartedOn is a date, as in "2026-12-25".
	StartedOn string `json:"startedOn"`
}

// settingsChange is the event of what the user did to the settings. What they did not touch is left out. Other PCs will
// read these events, and they are never written again: a field can be added, but not renamed nor given another meaning.
type settingsChange struct {
	ID      string          `json:"id"`
	Changes settingsChanges `json:"changes"`
}

type settingsChanges struct {
	Issuer            *events.Change[Issuer] `json:"issuer,omitempty"`
	IdentifyFromCents *events.Change[int64]  `json:"identifyFromCents,omitempty"`
	DefaultVAT        *events.Change[int64]  `json:"defaultVat,omitempty"`
}

func applySettings(ctx context.Context, queries *store.Queries, _ events.Event, _ settingsChange) error {
	fields, err := events.ReadFields(ctx, queries, settingsID)
	if err != nil {
		return err
	}
	var current settingsChanges
	if err := fields.Decode(&current); err != nil {
		return err
	}
	settings, err := readSettings(ctx, queries)
	if err != nil {
		return err
	}
	if current.Issuer != nil {
		settings.Issuer = current.Issuer.Value
	}
	if current.IdentifyFromCents != nil {
		settings.IdentifyFromCents = current.IdentifyFromCents.Value
	}
	if current.DefaultVAT != nil {
		settings.DefaultVAT = current.DefaultVAT.Value
	}
	err = queries.SaveInvoiceSettings(ctx, store.SaveInvoiceSettingsParams{
		Condition: string(settings.Condition), Cuit: settings.CUIT, Name: settings.Name, Address: settings.Address,
		GrossIncome: settings.GrossIncome, StartedOn: settings.StartedOn,
		IdentifyFromCents: settings.IdentifyFromCents, DefaultVat: settings.DefaultVAT,
	})
	if err != nil {
		return fmt.Errorf("save who invoices: %w", err)
	}
	return nil
}

// GetSettings returns those of the shop.
func GetSettings(ctx context.Context, db *sql.DB) (Settings, error) {
	return readSettings(ctx, store.New(db))
}

func readSettings(ctx context.Context, queries *store.Queries) (Settings, error) {
	row, err := queries.GetInvoiceSettings(ctx)
	if err != nil {
		return Settings{}, fmt.Errorf("read who invoices: %w", err)
	}
	return Settings{
		Issuer: Issuer{
			Condition: IssuerCondition(row.Condition), CUIT: row.Cuit, Name: row.Name, Address: row.Address,
			GrossIncome: row.GrossIncome, StartedOn: row.StartedOn,
		},
		IdentifyFromCents: row.IdentifyFromCents,
		DefaultVAT:        row.DefaultVat,
	}, nil
}

// SaveSettings returns ErrInvalid if something is missing.
func SaveSettings(ctx context.Context, db *sql.DB, settings Settings) error {
	for _, text := range []*string{&settings.Name, &settings.Address, &settings.GrossIncome} {
		*text = strings.TrimSpace(*text)
	}
	if err := settings.check(); err != nil {
		return err
	}
	err := events.InTransaction(ctx, db, func(queries *store.Queries) error {
		current, err := readSettings(ctx, queries)
		if err != nil {
			return err
		}
		all, err := events.ReadVersions(ctx, queries, settingsID)
		if err != nil {
			return err
		}
		versions := all[settingsID]
		var changes settingsChanges
		if settings.Issuer != current.Issuer {
			changes.Issuer = events.NewChange(settings.Issuer, versions["issuer"])
		}
		if settings.IdentifyFromCents != current.IdentifyFromCents {
			changes.IdentifyFromCents = events.NewChange(settings.IdentifyFromCents, versions["identifyFromCents"])
		}
		if settings.DefaultVAT != current.DefaultVAT {
			changes.DefaultVAT = events.NewChange(settings.DefaultVAT, versions["defaultVat"])
		}
		if changes == (settingsChanges{}) {
			return nil
		}
		changed := settingsChange{ID: settingsID, Changes: changes}
		event, err := events.Record(ctx, queries, SettingsType, changed)
		if err != nil {
			return err
		}
		return applySettings(ctx, queries, event, changed)
	})
	if err != nil {
		return fmt.Errorf("save who invoices: %w", err)
	}
	return nil
}

func (s Settings) check() error {
	if s.Condition != IssuerMonotributo && s.Condition != IssuerRegistered {
		return fmt.Errorf("%w: unknown condition %q", ErrInvalid, s.Condition)
	}
	if !IsCUIT(s.CUIT) {
		return fmt.Errorf("%w: %q is not a CUIT", ErrInvalid, s.CUIT)
	}
	// ARCA wants all of them in the invoice.
	for name, text := range map[string]string{"name": s.Name, "address": s.Address, "number of ingresos brutos": s.GrossIncome} {
		if text == "" || utf8.RuneCountInString(text) > maxTextChars {
			return fmt.Errorf("%w: the %s must have 1 to %d characters", ErrInvalid, name, maxTextChars)
		}
	}
	if _, err := time.Parse(time.DateOnly, s.StartedOn); err != nil {
		return fmt.Errorf("%w: %q is not a date", ErrInvalid, s.StartedOn)
	}
	if s.IdentifyFromCents <= 0 || s.IdentifyFromCents > formula.MaxCents {
		return fmt.Errorf("%w: a consumer has to be identified from 1 to %d cents", ErrInvalid, formula.MaxCents)
	}
	if _, isKnown := arca.Rates[s.DefaultVAT]; !isKnown && s.DefaultVAT != NoVAT {
		return fmt.Errorf("%w: there is no IVA of %d basis points", ErrInvalid, s.DefaultVAT)
	}
	return nil
}

// IsCUIT tells whether a text is one, whose last digit comes from the others.
func IsCUIT(text string) bool {
	if len(text) != 11 {
		return false
	}
	sum := 0
	for i, weight := range [...]int{5, 4, 3, 2, 7, 6, 5, 4, 3, 2, 1} {
		digit := int(text[i] - '0')
		if text[i] < '0' || digit > 9 {
			return false
		}
		sum += digit * weight
	}
	return sum%11 == 0
}
