package contract

import "time"

// BackupResponse is how safe the data is.
type BackupResponse struct {
	// Folder is where the copies go. It is empty until the user chooses one.
	Folder string `json:"folder"`
	// LastAt is when the last copy was made. It is null if there is none in that folder.
	LastAt *time.Time `json:"lastAt" tstype:"string | null,required"`
	// PendingChanges is how many changes are only in this PC.
	PendingChanges int64 `json:"pendingChanges"`
	// IsRunning tells whether a copy is being made.
	IsRunning bool `json:"isRunning"`
	// Error is why the last try failed. It is null if it did not.
	Error *ErrorCode `json:"error" tstype:"ErrorCode | null,required"`
	// IsSameDisk tells whether the folder is in the disk of the data, and would break with it.
	IsSameDisk bool `json:"isSameDisk"`
	// IsDamaged tells whether some of the data of this PC cannot be read, as far as it is known.
	IsDamaged bool `json:"isDamaged"`
}

type BackupInput struct {
	Folder string `json:"folder"`
}

type BackupCopiesResponse struct {
	// Copies are ordered from newest to oldest. Some may be of other PCs.
	Copies []BackupCopy `json:"copies"`
}

type BackupCopy struct {
	// Name is that of its file.
	Name string `json:"name"`
	// PC is the name of the one that made it.
	PC     string    `json:"pc"`
	MadeAt time.Time `json:"madeAt"`
	Bytes  int64     `json:"bytes"`
}

// RepairResponse is what could not be recovered of a damaged database.
type RepairResponse struct {
	// LostChanges is how many changes are lost, unless another PC of the network has them.
	LostChanges int `json:"lostChanges"`
	// LostPhotos is how many products are left without theirs, unless another PC has them.
	LostPhotos int `json:"lostPhotos"`
	// IsOutOfNetwork tells that this PC was in a network, and that it has to be linked to it again.
	IsOutOfNetwork bool `json:"isOutOfNetwork"`
	// IsEmpty tells that nothing at all could be recovered.
	IsEmpty bool `json:"isEmpty"`
}

type RestoreResponse struct {
	// MissingPhotos is how many products are left without theirs, because they are not beside the copy.
	MissingPhotos int `json:"missingPhotos"`
}

type RestoreInput struct {
	Folder string `json:"folder"`
	// Name is that of the copy.
	Name string `json:"name"`
}
