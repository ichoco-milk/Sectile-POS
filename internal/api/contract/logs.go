package contract

import "time"

// LogSource is the side of the app that wrote an entry.
type LogSource string

const (
	LogSourceBackend  LogSource = "backend"
	LogSourceFrontend LogSource = "frontend"
)

type LogsResponse struct {
	// Entries are ordered from newest to oldest.
	Entries []LogEntry `json:"entries"`
	// Limit is the most entries a response can hold: older ones are left out.
	Limit int `json:"limit"`
}

type LogEntry struct {
	// Time is null for a line that could not be parsed.
	Time    *time.Time     `json:"time" tstype:"string | null,required"`
	Level   string         `json:"level"`
	Source  LogSource      `json:"source"`
	Message string         `json:"message"`
	Details map[string]any `json:"details" tstype:"{ [key: string]: unknown } | null"`
}

// Limits of an ErrorReport. Larger ones are rejected.
const MaxReportEntries = 20
const MaxReportMessageChars = 1000
const MaxReportDetailsChars = 4000

// ErrorReport carries errors that happened in the frontend, for the log.
type ErrorReport struct {
	Entries []ReportedError `json:"entries"`
}

type ReportedError struct {
	OccurredAt time.Time `json:"occurredAt"`
	Message    string    `json:"message"`
	Details    string    `json:"details"`
}
