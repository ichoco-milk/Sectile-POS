// Package contract defines the JSON that the frontend and the backend exchange. It is
// the only source of those types: frontend/src/contract is generated from it.
// Run `wails3 task generate` after changing it.
package contract

// ErrorCode is what the frontend branches on, and translates for the user.
type ErrorCode string

const (
	ErrorCodeAddressInvalid      ErrorCode = "address_invalid"
	ErrorCodeAlreadySettled      ErrorCode = "already_settled"
	ErrorCodeBarcodeTaken        ErrorCode = "barcode_taken"
	ErrorCodeCodeExpired         ErrorCode = "code_expired"
	ErrorCodeCodeWrong           ErrorCode = "code_wrong"
	ErrorCodeCopyNewer           ErrorCode = "copy_newer"
	ErrorCodeCopyUnusable        ErrorCode = "copy_unusable"
	ErrorCodeDatabaseDamaged     ErrorCode = "database_damaged"
	ErrorCodeDatabaseUnavailable ErrorCode = "database_unavailable"
	ErrorCodeDeviceBusy          ErrorCode = "device_busy"
	ErrorCodeDeviceLocked        ErrorCode = "device_locked"
	ErrorCodeDeviceNotCopied     ErrorCode = "device_not_copied"
	ErrorCodeDeviceNotFound      ErrorCode = "device_not_found"
	ErrorCodeDeviceNotReady      ErrorCode = "device_not_ready"
	ErrorCodeDiskFull            ErrorCode = "disk_full"
	ErrorCodeFolderNotFound      ErrorCode = "folder_not_found"
	ErrorCodeFolderNotWritable   ErrorCode = "folder_not_writable"
	ErrorCodeInternal            ErrorCode = "internal"
	ErrorCodeInternetUnavailable ErrorCode = "internet_unavailable"
	ErrorCodeInvalidRequest      ErrorCode = "invalid_request"
	ErrorCodeLimitReached        ErrorCode = "limit_reached"
	ErrorCodeLogsUnavailable     ErrorCode = "logs_unavailable"
	ErrorCodeNameTaken           ErrorCode = "name_taken"
	ErrorCodeNotFound            ErrorCode = "not_found"
	ErrorCodeOtherNetwork        ErrorCode = "other_network"
	ErrorCodeSaleExists          ErrorCode = "sale_exists"
	ErrorCodeVariableCycle       ErrorCode = "variable_cycle"
	ErrorCodeVersionsDiffer      ErrorCode = "versions_differ"
)

// ErrorResponse is the body of every response that is not a success.
type ErrorResponse struct {
	Error ErrorBody `json:"error"`
}

type ErrorBody struct {
	Code ErrorCode `json:"code"`
	// Message is for developers. Never show it to the user.
	Message string `json:"message"`
}
