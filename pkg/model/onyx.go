package model

// OnyxStatus is the state of the Onyx install CMM manages, which converts Rock Band packages.
type OnyxStatus struct {
	// Version is the release CMM pins.
	Version string `json:"version"`
	// Path is the executable in use, or "" when there's none.
	Path string `json:"path"`
	// Error says why the last install or update failed. With a Path, an older copy is still in use.
	Error      string `json:"error"`
	Installing bool   `json:"installing"`
}
