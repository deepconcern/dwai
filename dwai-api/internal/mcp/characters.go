package mcp

import (
	"context"
	"errors"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type GetCharacterSheetInput struct {
	CampaignID  string `json:"campaignId" jsonschema:"The ID of the campaign associated with the character"`
	CharacterID string `json:"characterId" jsonschema:"The id of the character to lookup the sheet from"`
}

type GetCharacterSheetOutput = CharacterSummary

func (t *tools) getCharacterSheet(ctx context.Context, req *mcpsdk.CallToolRequest, input GetCharacterSheetInput) (
	*mcpsdk.CallToolResult,
	*GetCharacterSheetOutput,
	error,
) {
	if req.Extra != nil {
		ctx = context.WithValue(ctx, workerHeadersKey{}, req.Extra.Header)
	}

	result, error := GetCharacterSheet(ctx, *t.graphqlClient, input.CharacterID)

	if error != nil {
		return nil, nil, error
	}

	if result.Characters.ById == nil {
		return nil, nil, errors.New("character sheet not found")
	}

	return nil, &result.Characters.ById.CharacterSummary, nil
}

func (t *tools) registerCharacterTools(server *mcpsdk.Server) error {
	return addTool(server, mcpsdk.Tool{
		Description: "Full sheet for the character’s owner or campaign GM. Unknown, inaccessible, and out-of-campaign sheets produce the same not found error.",
		Name:        "get_character_sheet",
	}, t.getCharacterSheet)
}
