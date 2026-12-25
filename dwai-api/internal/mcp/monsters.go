package mcp

import (
	"context"
	"errors"

	"github.com/deepconcern/dwai/dwai-api/internal/genqlient"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type GetMonsterInput struct {
	Key string `json:"key" jsonschema:"The key of the monster to lookup"`
}

type GetMonsterOutput = genqlient.MonsterSummary

func (t *tools) getMonster(ctx context.Context, req *mcpsdk.CallToolRequest, input GetMonsterInput) (
	*mcpsdk.CallToolResult,
	*GetMonsterOutput,
	error,
) {
	if req.Extra != nil {
		ctx = context.WithValue(ctx, genqlient.WorkerHeadersKey{}, req.Extra.Header)
	}

	result, error := genqlient.GetMonster(ctx, *t.graphqlClient, input.Key)

	if error != nil {
		return nil, nil, error
	}

	if result.Monsters.ByKey == nil {
		return nil, nil, errors.New("monster not found")
	}

	return nil, &result.Monsters.ByKey.MonsterSummary, nil
}

type SearchMonstersInput struct {
	Name string `json:"name" jsonschema:"The name of the monster to lookup"`
}

type SearchMonstersOutput struct {
	Monsters []*genqlient.MonsterSummary `json:"monsters"`
}

func (t *tools) searchMonsters(ctx context.Context, req *mcpsdk.CallToolRequest, input SearchMonstersInput) (
	*mcpsdk.CallToolResult,
	*SearchMonstersOutput,
	error,
) {
	if req.Extra != nil {
		ctx = context.WithValue(ctx, genqlient.WorkerHeadersKey{}, req.Extra.Header)
	}

	result, error := genqlient.SearchMonsters(ctx, *t.graphqlClient, input.Name)

	if error != nil {
		return nil, nil, error
	}

	monsters := make([]*genqlient.MonsterSummary, len(result.Monsters.ByName))

	for i, m := range result.Monsters.ByName {
		monsters[i] = &m.MonsterSummary
	}

	return nil, &SearchMonstersOutput{
		Monsters: monsters,
	}, nil

}

func (t *tools) registerMonsterTools(server *mcpsdk.Server) error {
	if err := addTool(server, mcpsdk.Tool{
		Description: "Looks up a compendium monster by its exact key.",
		Name:        "get_monster",
	}, t.getMonster); err != nil {
		return err
	}
	return addTool(server, mcpsdk.Tool{
		Description: "Searches compendium monster names by case-insensitive substring.",
		Name:        "search_monsters",
	}, t.searchMonsters)
}
