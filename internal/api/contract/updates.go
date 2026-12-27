package contract

type UpdateResponse struct {
	// Update is null if there is none, or if it could not be checked.
	Update *Update `json:"update" tstype:"Update | null,required"`
}

// Update is a version of the app that is newer than the one that is running.
type Update struct {
	Version string `json:"version"`
	// PageURL is where its changes are.
	PageURL string `json:"pageUrl"`
	// CanInstall is false if the user has to download it from there, as with the portable version.
	CanInstall bool `json:"canInstall"`
}
