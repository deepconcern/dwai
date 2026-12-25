package mcp

import (
	"context"
	"errors"

	"github.com/deepconcern/dwai/dwai-api/internal/genqlient"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type GetCharacterSheetInput struct {
	CampaignID  string `json:"campaignId" jsonschema:"The ID of the campaign associated with the character"`
	CharacterID string `json:"characterId" jsonschema:"The id of the character to lookup the sheet from"`
}

type GetCharacterSheetOutput = genqlient.CharacterSummary

var ErrCharacterSheetNotFound = errors.New("character sheet not found")

func (t *tools) getCharacterSheet(ctx context.Context, req *mcpsdk.CallToolRequest, input GetCharacterSheetInput) (
	*mcpsdk.CallToolResult,
	*GetCharacterSheetOutput,
	error,
) {
	if req.Extra != nil {
		ctx = context.WithValue(ctx, genqlient.WorkerHeadersKey{}, req.Extra.Header)
	}

	result, err := genqlient.GetCharacterSheet(ctx, *t.graphqlClient, input.CharacterID)

	if err != nil {
		return nil, nil, err
	}

	if result.Characters.ById == nil {
		return nil, nil, ErrCharacterSheetNotFound
	}

	characterSummary := result.Characters.ById.CharacterSummary

	if characterSummary.Campaign == nil || characterSummary.Campaign.Id != input.CampaignID {
		return nil, nil, ErrCharacterSheetNotFound
	}

	return nil, &characterSummary, nil
}

func (t *tools) registerCharacterTools(server *mcpsdk.Server) error {
	return addTool(server, mcpsdk.Tool{
		Description: "Full sheet for the character’s owner or campaign GM. Unknown, inaccessible, and out-of-campaign sheets produce the same not found error.",
		Name:        "get_character_sheet",
	}, t.getCharacterSheet)
}
