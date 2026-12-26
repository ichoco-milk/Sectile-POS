package api

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"

	"pos/internal/api/contract"
	"pos/internal/backup"
	"pos/internal/database"
)

const maxBackupBytes = 8 << 10

func handleGetBackup(logger *slog.Logger, keeper *backup.Keeper) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		status, err := keeper.Status(r.Context(), db)
		if err != nil {
			writeDatabaseUnavailable(w, logger, err)
			return
		}
		response := contract.BackupResponse{
			Folder:         status.Folder,
			LastAt:         status.LastAt,
			PendingChanges: status.PendingChanges,
			IsRunning:      status.IsRunning,
			IsSameDisk:     status.IsSameDisk,
			IsDamaged:      status.IsDamaged,
		}
		if status.Err != nil {
			response.Error = new(backupErrorCode(status.Err))
		}
		writeJSON(w, http.StatusOK, response)
	}
}

func handleSetBackupFolder(logger *slog.Logger, keeper *backup.Keeper) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var input contract.BackupInput
		if err := decodeJSON(w, r, maxBackupBytes, &input); err != nil {
			writeInvalidRequest(w, err)
			return
		}
		if err := keeper.SetFolder(r.Context(), input.Folder); err != nil {
			writeBackupError(w, logger, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleListCopies(logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		copies, err := backup.List(r.URL.Query().Get("folder"))
		if err != nil {
			writeBackupError(w, logger, err)
			return
		}
		response := contract.BackupCopiesResponse{Copies: make([]contract.BackupCopy, len(copies))}
		for i, copied := range copies {
			response.Copies[i] = contract.BackupCopy(copied)
		}
		writeJSON(w, http.StatusOK, response)
	}
}

func handleRestore(logger *slog.Logger, keeper *backup.Keeper) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var input contract.RestoreInput
		if err := decodeJSON(w, r, maxBackupBytes, &input); err != nil {
			writeInvalidRequest(w, err)
			return
		}
		missingPhotos, err := keeper.Restore(r.Context(), input.Folder, input.Name)
		if err != nil {
			writeBackupError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, contract.RestoreResponse{MissingPhotos: missingPhotos})
	}
}

func handleRepair(logger *slog.Logger, keeper *backup.Keeper) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		loss, err := keeper.Repair(r.Context())
		if err != nil {
			writeBackupError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, contract.RepairResponse{
			LostChanges: loss.Events, LostPhotos: loss.Images, IsOutOfNetwork: loss.Network, IsEmpty: loss.IsEmpty,
		})
	}
}

func writeBackupError(w http.ResponseWriter, logger *slog.Logger, err error) {
	code, status := backupErrorCode(err), http.StatusUnprocessableEntity
	if code == contract.ErrorCodeInternal {
		status = http.StatusInternalServerError
	}
	// The code does not say why, such as that a folder is full.
	logger.Warn("backup request failed", "request_id", requestID(w), "error", err)
	writeError(w, status, code, "The copies cannot be used.")
}

func backupErrorCode(err error) contract.ErrorCode {
	switch {
	case errors.Is(err, backup.ErrFolderNotFound):
		return contract.ErrorCodeFolderNotFound
	case errors.Is(err, backup.ErrFolderNotWritable):
		return contract.ErrorCodeFolderNotWritable
	case errors.Is(err, backup.ErrCopyNotFound):
		return contract.ErrorCodeNotFound
	case errors.Is(err, database.ErrUnusable):
		return contract.ErrorCodeCopyUnusable
	case errors.Is(err, database.ErrNewer):
		return contract.ErrorCodeCopyNewer
	case database.IsDamaged(err):
		return contract.ErrorCodeDatabaseDamaged
	case database.IsFull(err):
		return contract.ErrorCodeDiskFull
	default:
		return contract.ErrorCodeInternal
	}
}
