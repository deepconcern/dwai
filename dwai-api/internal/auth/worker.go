package auth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"

	"github.com/deepconcern/dwai/dwai-api/internal/db"
	"github.com/jackc/pgx/v5/pgtype"
)

// WorkerAssignment is the campaign seat validated for this request.
type WorkerAssignment struct {
	CampaignID  pgtype.UUID
	CharacterID pgtype.UUID
	IsGM        bool
}

func (s *Sessions) validWorkerKey(key string) bool {
	want, err := hex.DecodeString(s.WorkerAPIKeyHash)
	if key == "" || err != nil || len(want) != sha256.Size {
		return false
	}
	got := sha256.Sum256([]byte(key))
	return subtle.ConstantTimeCompare(got[:], want) == 1
}

func (s *Sessions) loadWorkerAssignment(ctx context.Context, header string) (*WorkerAssignment, error) {
	var input struct {
		CampaignID  string `json:"campaignId"`
		CharacterID string `json:"characterId"`
		Seat        string `json:"seat"`
	}
	var assignment WorkerAssignment
	if err := json.Unmarshal([]byte(header), &input); err != nil ||
		assignment.CampaignID.Scan(input.CampaignID) != nil || !assignment.CampaignID.Valid {
		return nil, nil
	}

	queries := db.New(s.Pool)
	switch input.Seat {
	case "gm":
		if input.CharacterID != "" {
			return nil, nil
		}
		rows, err := queries.LoadCampaigns(ctx, []pgtype.UUID{assignment.CampaignID})
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 || !rows[0].GmIsAiControlled {
			return nil, nil
		}
		assignment.IsGM = true
	case "player":
		if assignment.CharacterID.Scan(input.CharacterID) != nil || !assignment.CharacterID.Valid {
			return nil, nil
		}
		rows, err := queries.LoadCharacters(ctx, []pgtype.UUID{assignment.CharacterID})
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 || rows[0].CampaignID != assignment.CampaignID || rows[0].OwnerID.Valid {
			return nil, nil
		}
	default:
		return nil, nil
	}
	return &assignment, nil
}
