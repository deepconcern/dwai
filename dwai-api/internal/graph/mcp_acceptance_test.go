//go:build integration

package graph_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/99designs/gqlgen/client"
	"github.com/deepconcern/dwai/dwai-api/internal/testutil"
	"github.com/google/go-cmp/cmp"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The MCP host supplies configuration and credentials outside the tool arguments.
func connectMCP(t *testing.T, binary, endpoint string, actor *testutil.Browser) *mcp.ClientSession {
	t.Helper()
	cmd := exec.Command(binary)
	cookie := actor.SessionCookie()
	if cookie == nil {
		t.Fatal("registered user has no DWAI session")
	}
	cmd.Dir = t.TempDir()
	cmd.Env = []string{"DWAI_GRAPHQL_URL=" + endpoint, "DWAI_SESSION_COOKIE=" + cookie.String()}
	host := mcp.NewClient(&mcp.Implementation{Name: "dwai-acceptance", Version: "1"}, nil)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	session, err := host.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatalf("connect to cmd/mcp: %v", err)
	}
	t.Cleanup(func() {
		if err := session.Close(); err != nil {
			t.Errorf("close MCP session: %v", err)
		}
	})
	return session
}

func callMCP(t *testing.T, s *mcp.ClientSession, name string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	r, err := s.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: MCP request failed: %v", name, err)
	}
	return r
}

// Accept either MCP structured data or its JSON text equivalent.
func mcpValue(t *testing.T, r *mcp.CallToolResult) any {
	t.Helper()
	if r.IsError {
		t.Fatalf("unexpected tool error: %v", r.Content)
	}
	if r.StructuredContent != nil {
		return r.StructuredContent
	}
	if len(r.Content) == 1 {
		if block, ok := r.Content[0].(*mcp.TextContent); ok {
			var value any
			if err := json.Unmarshal([]byte(block.Text), &value); err == nil {
				return value
			}
		}
	}
	t.Fatal("expected tool data as JSON")
	return nil
}

// Compare the public error payload, ignoring transport metadata. Both prose
// ("not found") and a machine-readable NOT_FOUND code identify the outcome.
func notFoundPayload(t *testing.T, r *mcp.CallToolResult) string {
	t.Helper()
	data, err := json.Marshal([]any{r.Content, r.StructuredContent})
	if err != nil {
		t.Fatal(err)
	}
	normalized := strings.NewReplacer("_", " ", "-", " ").Replace(strings.ToLower(string(data)))
	if !r.IsError || !strings.Contains(normalized, "not found") {
		t.Fatalf("expected a tool-level not-found result, got %s", data)
	}
	return string(data)
}

func TestMCPReadOnlyTools(t *testing.T) {
	h, _ := env.NewServer(t)
	api := httptest.NewServer(h)
	t.Cleanup(api.Close)
	gm := testutil.NewBrowser(h)
	gm.Register(t, "gm@example.com")
	player := testutil.NewBrowser(h)
	player.Register(t, "player@example.com")

	binary := filepath.Join(t.TempDir(), "mcp")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", binary, "../../cmd/mcp")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build cmd/mcp: %v\n%s", err, output)
	}
	endpoint := api.URL + "/graphql"
	asGM := connectMCP(t, binary, endpoint, gm)
	asPlayer := connectMCP(t, binary, endpoint, player)

	t.Run("host discovers the tools and their inputs", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		listed := map[string]*mcp.Tool{}
		for tool, err := range asPlayer.Tools(ctx, nil) {
			if err != nil {
				t.Fatal(err)
			}
			listed[tool.Name] = tool
		}
		for name, args := range map[string][]string{
			"get_monster": {"key"}, "search_monsters": {"name"},
			"list_party": {"campaignId"}, "get_character_sheet": {"campaignId", "characterId"},
		} {
			tool := listed[name]
			if tool == nil {
				t.Errorf("missing tool %q", name)
				continue
			}
			schema, ok := tool.InputSchema.(map[string]any)
			properties, _ := schema["properties"].(map[string]any)
			for _, arg := range args {
				if !ok || properties[arg] == nil {
					t.Errorf("%s does not advertise input %s", name, arg)
				}
			}
		}
	})

	t.Run("exact key returns the full compendium stat block", func(t *testing.T) {
		var want struct {
			Monsters struct{ ByKey map[string]any }
		}
		if err := player.Client.Post(`{ monsters { byKey(key: "goblin") { ...MonsterFields } } }`+monsterFields, &want); err != nil {
			t.Fatal(err)
		}
		if want.Monsters.ByKey["name"] != "Goblin" {
			t.Fatal("expected a Goblin in the compendium")
		}
		got := mcpValue(t, callMCP(t, asPlayer, "get_monster", map[string]any{"key": "goblin"}))
		if diff := cmp.Diff(any(want.Monsters.ByKey), got); diff != "" {
			t.Errorf("stat block (-API +MCP):\n%s", diff)
		}
	})
	t.Run("unknown key returns not found", func(t *testing.T) {
		notFoundPayload(t, callMCP(t, asPlayer, "get_monster", map[string]any{"key": "no-such-monster"}))
	})

	t.Run("name search returns all case-insensitive matches", func(t *testing.T) {
		var catalog struct {
			Monsters struct{ Compendium []struct{ ID, Name string } }
		}
		if err := player.Client.Post(`{ monsters { compendium { id name } } }`, &catalog); err != nil {
			t.Fatal(err)
		}
		want := map[string]string{}
		for _, entry := range catalog.Monsters.Compendium {
			if strings.Contains(strings.ToLower(entry.Name), "rago") {
				want[entry.ID] = entry.Name
			}
		}
		if len(want) < 2 {
			t.Fatal("test needs multiple dragon entries")
		}
		got, ok := mcpValue(t, callMCP(t, asPlayer, "search_monsters", map[string]any{"name": "rAgO"})).([]any)
		if !ok || len(got) != len(want) {
			t.Fatalf("want %d matches, got %v", len(want), got)
		}
		names := map[string]string{}
		for _, entry := range got {
			obj, _ := entry.(map[string]any)
			id, _ := obj["id"].(string)
			names[id], _ = obj["name"].(string)
		}
		if diff := cmp.Diff(want, names); diff != "" {
			t.Error(diff)
		}
	})
	t.Run("no name matches returns an empty array", func(t *testing.T) {
		got := mcpValue(t, callMCP(t, asPlayer, "search_monsters", map[string]any{"name": "no such compendium monster"}))
		if diff := cmp.Diff(any([]any{}), got); diff != "" {
			t.Error(diff)
		}
	})

	campaign := createCampaign(t, gm.Client, "Bridge", "")
	ana := createNamedFighter(t, player.Client, "Ana")
	join(t, player.Client, *campaign.InviteCode, ana.ID)
	otherPlayer := registered(t, h, "bo@example.com")
	bo := createNamedFighter(t, otherPlayer, "Bo")
	join(t, otherPlayer, *campaign.InviteCode, bo.ID)

	t.Run("party roster exposes the party view", func(t *testing.T) {
		var want struct {
			Campaigns struct{ ByID struct{ Characters []any } }
		}
		if err := player.Client.Post(`query($id: ID!) { campaigns { byId(id: $id) { characters {
			id name alignmentType bondCount characterClass { name } hitPoints looks { id value }
			maxHitPoints owner { displayName } raceMove { name }
		} } } }`, &want, client.Var("id", campaign.ID)); err != nil {
			t.Fatal(err)
		}
		got := mcpValue(t, callMCP(t, asPlayer, "list_party", map[string]any{"campaignId": campaign.ID}))
		if diff := cmp.Diff(any(want.Campaigns.ByID.Characters), got); diff != "" {
			t.Errorf("party summaries (-API +MCP):\n%s", diff)
		}
	})
	for _, actor := range []struct {
		name    string
		session *mcp.ClientSession
		api     *client.Client
	}{{"owner", asPlayer, player.Client}, {"GM", asGM, gm.Client}} {
		t.Run(actor.name+" reads the character sheet", func(t *testing.T) {
			var want struct{ Characters struct{ ByID map[string]any } }
			if err := actor.api.Post(mcpSheetQuery, &want, client.Var("id", ana.ID)); err != nil {
				t.Fatal(err)
			}
			got := mcpValue(t, callMCP(t, actor.session, "get_character_sheet", map[string]any{"campaignId": campaign.ID, "characterId": ana.ID}))
			if diff := cmp.Diff(any(want.Characters.ByID), got); diff != "" {
				t.Errorf("sheet (-API +MCP):\n%s", diff)
			}
		})
	}
	t.Run("invisible and out-of-campaign sheets look like unknown sheets", func(t *testing.T) {
		second := createCampaign(t, gm.Client, "Harbor", "")
		read := func(s *mcp.ClientSession, campaignID, characterID string) string {
			return notFoundPayload(t, callMCP(t, s, "get_character_sheet", map[string]any{"campaignId": campaignID, "characterId": characterID}))
		}
		unknown := read(asPlayer, campaign.ID, "00000000-0000-4000-8000-000000000001")
		if got := read(asPlayer, campaign.ID, bo.ID); got != unknown {
			t.Errorf("another player's sheet: got %q, want %q", got, unknown)
		}
		if got := read(asGM, second.ID, ana.ID); got != unknown {
			t.Errorf("GM supplied a different campaign they run: got %q, want %q", got, unknown)
		}
	})
}

// Snapshot of the field selection used by the character sheet, including its nested fragments.
const mcpSheetQuery = `query ($id: ID!) { characters { byId(id: $id) { ...CharacterFragment } } }
fragment CharacterFragment on Character {
	abilities { ability modifier score }
	advancedMoves { ...MoveFragment }
	alignmentDescription alignmentType armor
	availableAdvancedMoves { ...MoveFragment }
	bonuses { amount id kind label }
	bonds { id target { id name } text }
	campaign { characters { id name } id isGm name }
	canLevelUp
	characterClass { bonds damageDie hpBase key name }
	classMoves { ...MoveFragment }
	debilities
	equipment { count description id isWorn key label tags { key name quantity } type }
	gold hitPoints id expectedSpellbookSize isDying level load
	looks { id lookType { key name } value }
	maxHitPoints maxLoad maxPreparedSpellLevels name
	pendingSession { id learned { checked } looted { checked } number overcame { checked } }
	preparedSpellLevels
	preparedSpells { isForgotten spell { ...SpellFragment } }
	raceMove { ...MoveFragment }
	spellbook { ...SpellFragment }
	viewerIsOwner xp xpToLevel
}
fragment MoveFragment on Move {
	creationOptions { choices { isPicked key label } label pick }
	description key name on10 on7to9 onMiss options replacesKey requiresKey roll trigger type
}
fragment SpellFragment on Spell { description key level name options tags }
`
