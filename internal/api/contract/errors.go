// Package contract defines the JSON that the frontend and the backend exchange. It is
// the only source of those types: frontend/src/contract is generated from it.
// Run `wails3 task generate` after changing it.
package contract

// ErrorCode is what the frontend branches on, and translates for the user.
type ErrorCode string

const (
	ErrorCodeAddressInvalid       ErrorCode = "address_invalid"
	ErrorCodeAlreadySettled       ErrorCode = "already_settled"
	ErrorCodeArcaCertificate      ErrorCode = "arca_certificate"
	ErrorCodeArcaClock            ErrorCode = "arca_clock"
	ErrorCodeArcaLoggedIn         ErrorCode = "arca_logged_in"
	ErrorCodeArcaNotLinked        ErrorCode = "arca_not_linked"
	ErrorCodeArcaOffline          ErrorCode = "arca_offline"
	ErrorCodeArcaRefused          ErrorCode = "arca_refused"
	ErrorCodeArcaUnavailable      ErrorCode = "arca_unavailable"
	ErrorCodeBarcodeTaken         ErrorCode = "barcode_taken"
	ErrorCodeCertificateInvalid   ErrorCode = "certificate_invalid"
	ErrorCodeCertificateOther     ErrorCode = "certificate_other"
	ErrorCodeCodeExpired          ErrorCode = "code_expired"
	ErrorCodeCodeIsHere           ErrorCode = "code_is_here"
	ErrorCodeCodeWrong            ErrorCode = "code_wrong"
	ErrorCodeCopyNewer            ErrorCode = "copy_newer"
	ErrorCodeCopyUnusable         ErrorCode = "copy_unusable"
	ErrorCodeCustomerUnidentified ErrorCode = "customer_unidentified"
	// ErrorCodeDatabaseBusy is for while a repair or a copy takes the place of the data.
	ErrorCodeDatabaseBusy    ErrorCode = "database_busy"
	ErrorCodeDatabaseDamaged ErrorCode = "database_damaged"
	// ErrorCodeDatabaseMissing is for when there was one, and its file is gone.
	ErrorCodeDatabaseMissing ErrorCode = "database_missing"
	// ErrorCodeDatabaseNewer is for when a newer version of the app made it.
	ErrorCodeDatabaseNewer       ErrorCode = "database_newer"
	ErrorCodeDatabaseUnavailable ErrorCode = "database_unavailable"
	ErrorCodeDeviceBlocked       ErrorCode = "device_blocked"
	ErrorCodeDeviceBusy          ErrorCode = "device_busy"
	ErrorCodeDeviceLocked        ErrorCode = "device_locked"
	ErrorCodeDeviceNotCopied     ErrorCode = "device_not_copied"
	ErrorCodeDeviceNotFound      ErrorCode = "device_not_found"
	ErrorCodeDeviceNotReady      ErrorCode = "device_not_ready"
	ErrorCodeDiskFull            ErrorCode = "disk_full"
	// ErrorCodeExcelGone is for an upload that is no longer there.
	ErrorCodeExcelGone    ErrorCode = "excel_gone"
	ErrorCodeExcelInvalid ErrorCode = "excel_invalid"
	ErrorCodeExcelOld     ErrorCode = "excel_old"
	// ErrorCodeExcelPartsDiffer is for files that do not have the same columns.
	ErrorCodeExcelPartsDiffer        ErrorCode = "excel_parts_differ"
	ErrorCodeExcelTooLarge           ErrorCode = "excel_too_large"
	ErrorCodeFolderNotFound          ErrorCode = "folder_not_found"
	ErrorCodeFolderNotWritable       ErrorCode = "folder_not_writable"
	ErrorCodeImportChanged           ErrorCode = "import_changed"
	ErrorCodeInternal                ErrorCode = "internal"
	ErrorCodeInternetUnavailable     ErrorCode = "internet_unavailable"
	ErrorCodeInvalidRequest          ErrorCode = "invalid_request"
	ErrorCodeInvoiceEmpty            ErrorCode = "invoice_empty"
	ErrorCodeInvoiceNotReady         ErrorCode = "invoice_not_ready"
	ErrorCodeInvoiceSent             ErrorCode = "invoice_sent"
	ErrorCodeLimitReached            ErrorCode = "limit_reached"
	ErrorCodeLogsUnavailable         ErrorCode = "logs_unavailable"
	ErrorCodeMercadoPagoUnavailable  ErrorCode = "mercadopago_unavailable"
	ErrorCodeMercadoPagoToken        ErrorCode = "mercadopago_token"
	ErrorCodeMercadoPagoOffline      ErrorCode = "mercadopago_offline"
	ErrorCodeMercadoPagoNotConnected ErrorCode = "mercadopago_not_connected"
	ErrorCodeNameTaken               ErrorCode = "name_taken"
	ErrorCodeNotFound                ErrorCode = "not_found"
	ErrorCodeOtherNetwork            ErrorCode = "other_network"
	ErrorCodePointTaken              ErrorCode = "point_taken"
	ErrorCodeSaleCancelled           ErrorCode = "sale_cancelled"
	ErrorCodeSaleExists              ErrorCode = "sale_exists"
	ErrorCodeTransferUsed            ErrorCode = "transfer_used"
	ErrorCodeUpdateFailed            ErrorCode = "update_failed"
	ErrorCodeUpdateRefused           ErrorCode = "update_refused"
	ErrorCodeVariableCycle           ErrorCode = "variable_cycle"
	ErrorCodeVATUnknown              ErrorCode = "vat_unknown"
	ErrorCodeVersionsDiffer          ErrorCode = "versions_differ"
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
