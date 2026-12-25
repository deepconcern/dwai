package mcp

import (
	"net/http"
	"os"

	"github.com/Khan/genqlient/graphql"
	"github.com/deepconcern/dwai/dwai-api/internal/genqlient"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type tools struct {
	graphqlClient *graphql.Client
}

func NewServer() (*mcpsdk.Server, error) {
	endpoint := os.Getenv("DWAI_GRAPHQL_URL")
	if endpoint == "" {
		endpoint = "http://localhost:5000/graphql"
	}

	graphqlClient := graphql.NewClient(endpoint, &http.Client{Transport: &genqlient.AuthTransport{}})

	t := &tools{&graphqlClient}

	server := mcpsdk.NewServer(&mcpsdk.Implementation{
		Description: "DWAI API MCP Server",
		Name:        "dwai",
	}, nil)

	if err := t.registerCampaignTools(server); err != nil {
		return nil, err
	}
	if err := t.registerCharacterTools(server); err != nil {
		return nil, err
	}
	if err := t.registerMonsterTools(server); err != nil {
		return nil, err
	}

	return server, nil
}
