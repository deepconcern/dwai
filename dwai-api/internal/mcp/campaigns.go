package mcp

import (
	"context"
	"errors"

	"github.com/deepconcern/dwai/dwai-api/internal/genqlient"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type ListPartyInput struct {
	CampaignID string `json:"campaignId" jsonschema:"The id of the campaign to lookup party members from"`
}

type ListPartyOutput struct {
	Characters []genqlient.ListPartyCampaignsCampaignQueryByIdCampaignCharactersPartyMember `json:"characters"`
}

func (t *tools) listParty(ctx context.Context, req *mcpsdk.CallToolRequest, input ListPartyInput) (
	*mcpsdk.CallToolResult,
	*ListPartyOutput,
	error,
) {
	if req.Extra != nil {
		ctx = context.WithValue(ctx, genqlient.WorkerHeadersKey{}, req.Extra.Header)
	}

	result, error := genqlient.ListParty(ctx, *t.graphqlClient, input.CampaignID)
	if error != nil {
		return nil, nil, error
	}

	if result.Campaigns.ById == nil {
		return nil, nil, errors.New("campaign not found")
	}

	return nil, &ListPartyOutput{
		Characters: result.Campaigns.ById.Characters,
	}, nil
}

func (t *tools) registerCampaignTools(server *mcpsdk.Server) error {
	return addTool(server, mcpsdk.Tool{
		Description: "The campaign roster as party-member summaries, using the GraphQL party view.",
		Name:        "list_party",
	}, t.listParty)
}
