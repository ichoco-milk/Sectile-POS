// Package api serves the backend over HTTP. Its handlers only decode the request, call
// the domain and encode the result. The JSON types are in the contract package.
package api

import (
	"log/slog"
	"net/http"

	"pos/internal/api/contract"
	"pos/internal/applog"
	"pos/internal/backup"
	"pos/internal/barcodes"
	"pos/internal/database"
	"pos/internal/excel"
	"pos/internal/invoices"
	"pos/internal/network"
	"pos/internal/payments"
	"pos/internal/products"
	"pos/internal/updates"
)

// Dependencies are what the routes need from the rest of the app.
type Dependencies struct {
	Logger *slog.Logger
	// FrontendLogger writes the errors that the frontend reports.
	FrontendLogger *slog.Logger
	Logs           *applog.Log
	Database       *database.Connection
	BarcodeFinder  *barcodes.Finder
	Backups        *backup.Keeper
	Excel          *excel.Folder
	Invoices       *invoices.Office
	Network        *network.Node
	Transfers      *payments.Transfers
	Updates        *updates.Updater
}

// NewHandler returns the handler for every /api/ route.
func NewHandler(deps Dependencies) http.Handler {
	mux := http.NewServeMux()
	handleDB := func(pattern string, handler databaseHandler) {
		mux.Handle(pattern, withDatabase(deps.Logger, deps.Database, handler))
	}
	handleDB("GET /api/health", handleHealth(deps.Logger))
	mux.Handle("POST /api/database/start-over", handleStartOver(deps.Logger, deps.Database))
	handleDB("GET /api/products", handleListProducts(deps.Logger, products.List))
	handleDB("GET /api/products/deleted", handleListProducts(deps.Logger, products.ListDeleted))
	handleDB("POST /api/products", handleCreateProduct(deps.Logger))
	handleDB("POST /api/products/examples", handleCreateExamples(deps.Logger))
	handleDB("DELETE /api/products/examples", handleDeleteExamples(deps.Logger))
	handleDB("GET /api/products/{id}", handleGetProduct(deps.Logger))
	handleDB("PUT /api/products/{id}", handleUpdateProduct(deps.Logger))
	handleDB("DELETE /api/products/{id}", handleDeleteProduct(deps.Logger))
	handleDB("POST /api/products/{id}/restore", handleRestoreProduct(deps.Logger))
	handleDB("POST /api/products/{id}/settle", handleSettleProduct(deps.Logger))
	handleDB("POST /api/products/{id}/join", handleJoinProducts(deps.Logger))
	handleDB("POST /api/products/{id}/distinct", handleDistinguishProducts(deps.Logger))
	handleDB("GET /api/products/{id}/separations", handleListSeparations(deps.Logger))
	handleDB("POST /api/products/{id}/separate", handleSeparateProduct(deps.Logger))
	handleDB("GET /api/pending-products", handleListPendingProducts(deps.Logger))
	handleDB("POST /api/pending-products/{id}", handleAddPendingProduct(deps.Logger))
	handleDB("DELETE /api/pending-products/{id}", handleDismissPendingProduct(deps.Logger))
	handleDB("GET /api/images/{hash}", handleGetImage(deps.Logger))
	handleDB("GET /api/barcodes/{barcode}/products", handleListBarcodeProducts(deps.Logger))
	mux.Handle("GET /api/barcodes/{barcode}/match", handleMatchBarcode(deps.Logger, deps.BarcodeFinder))
	mux.Handle("GET /api/barcodes/{barcode}/match/pending", handleListPendingSites(deps.BarcodeFinder))
	mux.Handle("GET /api/prices/{store}", handleListOffers(deps.Logger, deps.BarcodeFinder))
	// These ones may read or write everything that there is.
	handleExcel := func(pattern string, handler databaseHandler) {
		mux.Handle(pattern, withDatabaseForExcel(deps.Logger, deps.Database, handler))
	}
	handleExcel("GET /api/excel/products", handleExportProducts(deps.Logger, deps.Excel))
	handleExcel("POST /api/excel/products/preview", handlePreviewImport(deps.Logger, deps.Excel))
	handleExcel("POST /api/excel/products/import", handleImport(deps.Logger, deps.Database, deps.Excel))
	handleExcel("GET /api/excel/sales", handleExportSales(deps.Logger, deps.Excel))
	mux.Handle("POST /api/excel/uploads", handleUploadExcel(deps.Logger, deps.Excel))
	mux.Handle("DELETE /api/excel/uploads/{id}", handleDeleteUpload(deps.Excel))
	handleDB("GET /api/variables", handleListVariables(deps.Logger))
	handleDB("POST /api/variables", handleCreateVariable(deps.Logger))
	handleDB("PUT /api/variables/{id}", handleUpdateVariable(deps.Logger))
	handleDB("DELETE /api/variables/{id}", handleDeleteVariable(deps.Logger))
	handleDB("POST /api/variables/{id}/settle", handleSettleVariable(deps.Logger))
	handleDB("POST /api/variables/{id}/join", handleJoinVariables(deps.Logger))
	handleDB("GET /api/review", handleGetReview(deps.Logger))
	handleDB("GET /api/formulas/price", handleAnalyzePrice(deps.Logger))
	handleDB("GET /api/formulas/variable", handleAnalyzeVariable(deps.Logger))
	handleDB("GET /api/sales", handleListSales(deps.Logger, deps.Invoices))
	handleDB("GET /api/sales/{id}", handleGetSale(deps.Logger))
	handleDB("PUT /api/sales/{id}", handleSaveSale(deps.Logger))
	handleDB("POST /api/sales/{id}/cancel", handleCancelSale(deps.Logger))
	handleDB("GET /api/payments/settings", handleGetPaymentSettings(deps.Logger))
	handleDB("PUT /api/payments/settings", handleSavePaymentSettings(deps.Logger))
	handleDB("GET /api/receipts/settings", handleGetReceiptSettings(deps.Logger))
	handleDB("PUT /api/receipts/settings", handleSaveReceiptSettings(deps.Logger))
	mux.Handle("GET /api/payments/account", handleGetPaymentAccount(deps.Transfers))
	mux.Handle("DELETE /api/payments/account", handleDisconnectPayments(deps.Logger, deps.Transfers))
	// These ones wait for Mercado Pago.
	mux.Handle("PUT /api/payments/account", handleConnectPayments(deps.Logger, deps.Transfers))
	mux.Handle("GET /api/payments/transfers", handleListTransfers(deps.Logger, deps.Transfers))
	mux.Handle("GET /api/payments/transfers/search", handleFindTransfer(deps.Logger, deps.Transfers))
	handleDB("GET /api/sales/{id}/invoices", handleListSaleInvoices(deps.Logger, deps.Invoices))
	handleDB("POST /api/sales/{id}/invoices", handleRequestInvoice(deps.Logger, deps.Invoices))
	handleDB("GET /api/invoices", handleListInvoices(deps.Logger, deps.Invoices))
	handleDB("GET /api/invoices/overview", handleGetInvoiceOverview(deps.Logger, deps.Invoices))
	mux.Handle("POST /api/invoices/send", handleSendInvoices(deps.Invoices))
	handleDB("GET /api/invoices/settings", handleGetInvoiceSettings(deps.Logger))
	handleDB("PUT /api/invoices/settings", handleSaveInvoiceSettings(deps.Logger))
	mux.Handle("GET /api/invoices/access", handleGetInvoiceAccess(deps.Invoices))
	mux.Handle("PUT /api/invoices/access", handleChooseInvoiceEnvironment(deps.Logger, deps.Invoices))
	handleDB("POST /api/invoices/access/{environment}/request", handleRequestCertificate(deps.Logger, deps.Invoices))
	handleDB("PUT /api/invoices/access/{environment}/certificate", handleSaveCertificate(deps.Logger, deps.Invoices))
	handleDB("PUT /api/invoices/access/{environment}/point", handleSavePointOfSale(deps.Logger, deps.Invoices))
	// It waits for ARCA.
	mux.Handle("POST /api/invoices/access/{environment}/check", handleCheckInvoiceAccess(deps.Logger, deps.Invoices))
	handleDB("GET /api/invoices/{id}", handleGetInvoice(deps.Logger, deps.Invoices))
	handleDB("POST /api/invoices/{id}/credit", handleRequestCredit(deps.Logger, deps.Invoices))
	handleDB("POST /api/invoices/{id}/discard", handleDiscardInvoice(deps.Logger, deps.Invoices))
	handleDB("GET /api/backup", handleGetBackup(deps.Logger, deps.Backups))
	// The next ones may wait for a slow folder, and the last three have to work without a database.
	mux.Handle("PUT /api/backup", handleSetBackupFolder(deps.Logger, deps.Backups))
	mux.Handle("GET /api/backup/copies", handleListCopies(deps.Logger))
	mux.Handle("POST /api/backup/restore", handleRestore(deps.Logger, deps.Backups))
	mux.Handle("POST /api/backup/repair", handleRepair(deps.Logger, deps.Backups))
	handleDB("GET /api/network", handleGetNetwork(deps.Logger, deps.Network))
	mux.Handle("GET /api/network/nearby", handleListNearby(deps.Network))
	// These ones wait for another PC, and the one of the firewall for the user.
	mux.Handle("POST /api/network/nearby", handleFindDevice(deps.Logger, deps.Network))
	mux.Handle("POST /api/network/firewall", handleOpenFirewall(deps.Logger))
	mux.Handle("POST /api/network/pairing", handlePair(deps.Logger, deps.Network))
	mux.Handle("POST /api/network/pairing/code", handleEnterPairingCode(deps.Logger, deps.Network))
	mux.Handle("DELETE /api/network/pairing", handleCancelPairing(deps.Network))
	mux.Handle("GET /api/network/merge", handleGetMerge(deps.Logger, deps.Network))
	mux.Handle("POST /api/network/merge", handleMerge(deps.Logger, deps.Network))
	mux.Handle("PUT /api/network/merge/variables/{id}", withMerge(deps.Logger, deps.Network, handleUpdateVariable(deps.Logger)))
	mux.Handle("POST /api/network/merge/variables/{id}/settle", withMerge(deps.Logger, deps.Network, handleSettleVariable(deps.Logger)))
	mux.Handle("POST /api/network/merge/variables/{id}/join", withMerge(deps.Logger, deps.Network, handleJoinVariables(deps.Logger)))
	handleDB("PUT /api/network/devices/{id}", handleRenameDevice(deps.Logger))
	handleDB("DELETE /api/network/devices/{id}", handleRemoveDevice(deps.Logger, deps.Network))
	// These ones wait for GitHub, and the last one also for the user.
	mux.Handle("GET /api/update", handleGetUpdate(deps.Updates))
	mux.Handle("POST /api/update", handleInstallUpdate(deps.Logger, deps.Updates))
	mux.Handle("GET /api/logs", handleGetLogs(deps.Logger, deps.Logs))
	mux.Handle("POST /api/logs", handleReportErrors(deps.FrontendLogger))
	mux.Handle("DELETE /api/logs", handleClearLogs(deps.Logger, deps.Logs))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, contract.ErrorCodeNotFound, "The route does not exist.")
	})
	return observe(deps.Logger, mux)
}
