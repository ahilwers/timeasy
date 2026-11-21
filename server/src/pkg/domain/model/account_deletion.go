package model

// AccountDeletionSummary describes how much data would be removed with an
// account. It is shown to the user before the deletion is confirmed.
type AccountDeletionSummary struct {
	Projects    int `json:"projects"`
	TimeEntries int `json:"timeEntries"`
	Teams       int `json:"teams"`
}
