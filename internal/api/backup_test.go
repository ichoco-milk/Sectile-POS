package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"pos/internal/api/contract"
	"pos/internal/backup"
	"pos/internal/database"
)

// newBackupHandler returns the API over a new data folder, and makes the copies that are pending.
func newBackupHandler(t *testing.T, dir string) (handler http.Handler, makeCopies func()) {
	t.Helper()
	connection := database.NewConnection(filepath.Join(dir, "pos.db"), "pc")
	t.Cleanup(func() { connection.Close() })
	keeper := backup.NewKeeper(connection, dir, discardLogger)
	handler = NewHandler(Dependencies{Logger: discardLogger, Database: connection, Backups: keeper})
	return handler, func() { keeper.Start()() }
}

func toJSON(t *testing.T, value any) string {
	t.Helper()
	body, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func getBody[T any](t *testing.T, handler http.Handler, path string) T {
	t.Helper()
	response := send(handler, http.MethodGet, path, "")
	if response.Code != http.StatusOK {
		t.Fatalf("%s: status = %d: %s", path, response.Code, response.Body)
	}
	var body T
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func listedNames(t *testing.T, handler http.Handler) []string {
	t.Helper()
	var names []string
	for _, product := range getBody[contract.ProductsResponse](t, handler, "/api/products").Products {
		names = append(names, product.Name)
	}
	return names
}

func listCopies(t *testing.T, handler http.Handler, folder string) []contract.BackupCopy {
	t.Helper()
	return getBody[contract.BackupCopiesResponse](t, handler, "/api/backup/copies?folder="+url.QueryEscape(folder)).Copies
}

func TestBackupIsRestoredInAPCWithADamagedDatabase(t *testing.T) {
	folder := t.TempDir()
	handler, makeCopies := newBackupHandler(t, t.TempDir())
	createProduct(t, handler, `{"name":"Lápiz","price":{"formula":"1000"}}`)

	before := getBody[contract.BackupResponse](t, handler, "/api/backup")
	if before.Folder != "" || before.LastAt != nil || before.PendingChanges == 0 || before.Error != nil {
		t.Errorf("before: %+v", before)
	}
	response := send(handler, http.MethodPut, "/api/backup", toJSON(t, contract.BackupInput{Folder: folder}))
	if response.Code != http.StatusNoContent {
		t.Fatalf("choose the folder: status = %d: %s", response.Code, response.Body)
	}
	if got := getBody[contract.BackupResponse](t, handler, "/api/backup"); !got.IsRunning {
		t.Errorf("right after choosing the folder: %+v", got)
	}
	makeCopies()
	after := getBody[contract.BackupResponse](t, handler, "/api/backup")
	if after.Folder != folder || after.LastAt == nil || after.PendingChanges != 0 || after.IsRunning || after.Error != nil {
		t.Errorf("after: %+v", after)
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pos.db"), []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	other, _ := newBackupHandler(t, dir)
	copies := listCopies(t, other, folder)
	// The name of a file has only the seconds.
	if len(copies) != 1 || copies[0].Bytes == 0 || copies[0].PC == "" || copies[0].MadeAt.Unix() != after.LastAt.Unix() {
		t.Fatalf("copies = %+v", copies)
	}
	body := toJSON(t, contract.RestoreInput{Folder: folder, Name: copies[0].Name})
	if response := send(other, http.MethodPost, "/api/backup/restore", body); response.Code != http.StatusNoContent {
		t.Fatalf("restore: status = %d: %s", response.Code, response.Body)
	}
	if got := listedNames(t, other); !slices.Equal(got, []string{"Lápiz"}) {
		t.Errorf("products = %q", got)
	}
}

func TestADamagedDatabaseIsRepaired(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pos.db")
	connection := database.NewConnection(path, "pc")
	handler := NewHandler(Dependencies{Logger: discardLogger, Database: connection, Backups: backup.NewKeeper(connection, dir, discardLogger)})
	createProduct(t, handler, `{"name":"Lápiz","price":{"formula":"1000"}}`)
	if got := getBody[contract.BackupResponse](t, handler, "/api/backup"); got.IsDamaged {
		t.Error("it is damaged before anything happened")
	}
	if err := connection.Close(); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Without the first page, SQLite finds nothing.
	clear(content[:4096])
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}

	handler, _ = newBackupHandler(t, dir)
	for _, path := range []string{"/api/health", "/api/products", "/api/backup"} {
		response := send(handler, http.MethodGet, path, "")
		if response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), `"code":"database_damaged"`) {
			t.Errorf("%s: got %d %s", path, response.Code, response.Body)
		}
	}
	checkResponse(t, send(handler, http.MethodPost, "/api/backup/repair", ""), http.StatusOK, `{"lostChanges":0,"lostPhotos":0,"isOutOfNetwork":false,"isEmpty":false}`)
	if got := listedNames(t, handler); !slices.Equal(got, []string{"Lápiz"}) {
		t.Errorf("products = %q", got)
	}
}

func TestBackupErrors(t *testing.T) {
	handler, makeCopies := newBackupHandler(t, t.TempDir())
	createProduct(t, handler, `{"name":"Lápiz","price":{"formula":"1000"}}`)
	folder := t.TempDir()
	const damaged = "pos-CAJA2-2026-03-01-090000.db"
	if err := os.WriteFile(filepath.Join(folder, damaged), []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(folder, "missing")

	tests := []struct{ name, method, path, body, wantCode string }{
		{"a folder that is not there", http.MethodPut, "/api/backup",
			toJSON(t, contract.BackupInput{Folder: missing}), "folder_not_found"},
		{"no folder", http.MethodPut, "/api/backup", `{}`, "folder_not_found"},
		{"not JSON", http.MethodPut, "/api/backup", `folder`, "invalid_request"},
		{"the copies of a folder that is not there", http.MethodGet,
			"/api/backup/copies?folder=" + url.QueryEscape(missing), "", "folder_not_found"},
		{"the copies of no folder", http.MethodGet, "/api/backup/copies", "", "folder_not_found"},
		{"a damaged copy", http.MethodPost, "/api/backup/restore",
			toJSON(t, contract.RestoreInput{Folder: folder, Name: damaged}), "copy_unusable"},
		{"a copy that is not there", http.MethodPost, "/api/backup/restore",
			toJSON(t, contract.RestoreInput{Folder: folder, Name: "pos-CAJA2-2026-03-02-090000.db"}), "not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := send(handler, tt.method, tt.path, tt.body)
			if response.Code < 400 || !strings.Contains(response.Body.String(), `"code":"`+tt.wantCode+`"`) {
				t.Errorf("got %d %s, want %s", response.Code, response.Body, tt.wantCode)
			}
		})
	}
	if got := listedNames(t, handler); !slices.Equal(got, []string{"Lápiz"}) {
		t.Errorf("products = %q", got)
	}

	// The last try failed, which the user has to know although nothing was asked.
	drive := filepath.Join(t.TempDir(), "drive")
	if err := os.Mkdir(drive, 0o700); err != nil {
		t.Fatal(err)
	}
	send(handler, http.MethodPut, "/api/backup", toJSON(t, contract.BackupInput{Folder: drive}))
	if err := os.Remove(drive); err != nil {
		t.Fatal(err)
	}
	makeCopies()
	got := getBody[contract.BackupResponse](t, handler, "/api/backup")
	if got.Error == nil || *got.Error != contract.ErrorCodeFolderNotFound || got.IsRunning {
		t.Errorf("without the drive: %+v", got)
	}
}
