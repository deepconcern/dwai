// Package workerauth defines the authentication contract between
// DWAI workers and the API.
package workerauth

const AssignmentHeader = "X-DWAI-Worker-Assignment"

// WorkerAssignmentInput identifies the campaign seat requested by a worker.
// The API validates the assignment before granting access.
type WorkerAssignmentInput struct {
	CampaignID  string `json:"campaignId"`
	CharacterID string `json:"characterId,omitempty"`
	Seat        string `json:"seat"`
}
