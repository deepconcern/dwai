package mcp

import (
	"net/http"
	"os"

	"github.com/Khan/genqlient/graphql"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type authTransport struct {
	Base http.RoundTripper
}

type workerHeadersKey struct{}

func (t *authTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	reqCopy := req.Clone(req.Context())

	if headers, ok := req.Context().Value(workerHeadersKey{}).(http.Header); ok {
		for _, name := range []string{"Authorization", "X-DWAI-Worker-Assignment"} {
			for _, value := range headers.Values(name) {
				reqCopy.Header.Add(name, value)
			}
		}
	}

	base := t.Base
	if base == nil {
		base = http.DefaultTransport
	}

	return base.RoundTrip(reqCopy)
}

type tools struct {
	graphqlClient *graphql.Client
}

func NewServer() (*mcpsdk.Server, error) {
	endpoint := os.Getenv("DWAI_GRAPHQL_URL")
	if endpoint == "" {
		endpoint = "http://localhost:5000/graphql"
	}

	graphqlClient := graphql.NewClient(endpoint, &http.Client{Transport: &authTransport{}})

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
