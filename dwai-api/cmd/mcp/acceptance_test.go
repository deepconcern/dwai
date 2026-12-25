//go:build integration

package main_test

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/99designs/gqlgen/client"
	server "github.com/deepconcern/dwai/dwai-api/internal"
	"github.com/deepconcern/dwai/dwai-api/internal/models"
	"github.com/deepconcern/dwai/dwai-api/internal/models/modelstest"
	"github.com/deepconcern/dwai/dwai-api/internal/testutil"
	"github.com/google/go-cmp/cmp"
	"github.com/google/jsonschema-go/jsonschema"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Start the deployed command once for all connector clients, with only service configuration.
func startMCP(t *testing.T, binary, graphqlURL string) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cmd := exec.CommandContext(ctx, binary)
	cmd.Dir = t.TempDir()
	cmd.Env = []string{"DWAI_MCP_ADDR=" + addr, "DWAI_GRAPHQL_URL=" + graphqlURL, "LOG_LEVEL=error"}
	cmd.Stdout = t.Output()
	cmd.Stderr = t.Output()
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	done := make(chan struct{})
	var exitErr error
	go func() {
		exitErr = cmd.Wait()
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})

	deadline := time.After(10 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return "http://" + addr + "/mcp"
		}
		select {
		case <-done:
			t.Fatalf("MCP exited before listening on %s: %v", addr, exitErr)
		case <-deadline:
			t.Fatalf("MCP did not listen on %s", addr)
		case <-time.After(25 * time.Millisecond):
		}
	}
}

type connectorHeaders http.Header

func (headers connectorHeaders) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	for key, values := range headers {
		for _, value := range values {
			r.Header.Add(key, value)
		}
	}
	return http.DefaultTransport.RoundTrip(r)
}

func connectMCP(t *testing.T, endpoint string, headers http.Header) (*mcpsdk.ClientSession, error) {
	t.Helper()
	host := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "dwai-acceptance", Version: "1"}, nil)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	transport := &mcpsdk.StreamableClientTransport{
		Endpoint:   endpoint,
		HTTPClient: &http.Client{Transport: connectorHeaders(headers)},
		MaxRetries: -1,
	}
	session, err := host.Connect(ctx, transport, nil)
	if err != nil {
		return nil, err
	}
	t.Cleanup(func() {
		if err := session.Close(); err != nil {
			t.Errorf("close MCP session: %v", err)
		}
	})
	return session, nil
}

// The client SDK reports non-successful HTTP responses using the HTTP status text.
func requireRequestDenied(t *testing.T, err error) {
	t.Helper()
	for _, status := range []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden} {
		if strings.Contains(err.Error(), http.StatusText(status)) {
			return
		}
	}
	t.Fatalf("expected request denial, got %v", err)
}

func callMCP(t *testing.T, s *mcpsdk.ClientSession, name string, args map[string]any) *mcpsdk.CallToolResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	r, err := s.CallTool(ctx, &mcpsdk.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: MCP request failed: %v", name, err)
	}
	return r
}

// payloadDiff compares decoded JSON and reports only the paths that differ.
func payloadDiff(want, got any) string {
	const limit = 24
	var output strings.Builder
	count := 0
	report := func(path, format string, args ...any) {
		count++
		if count <= limit {
			fmt.Fprintf(&output, "%s: %s\n", path, fmt.Sprintf(format, args...))
		}
	}

	var compare func(string, any, any)
	compare = func(path string, want, got any) {
		switch want := want.(type) {
		case map[string]any:
			if got, ok := got.(map[string]any); ok && (want == nil) == (got == nil) {
				for _, key := range slices.Sorted(maps.Keys(want)) {
					field, exists := got[key]
					if !exists {
						report(path+"."+key, "missing from MCP")
						continue
					}
					compare(path+"."+key, want[key], field)
				}
				for _, key := range slices.Sorted(maps.Keys(got)) {
					if _, exists := want[key]; !exists {
						report(path+"."+key, "extra in MCP")
					}
				}
				return
			}
		case []any:
			if got, ok := got.([]any); ok && (want == nil) == (got == nil) {
				if len(want) != len(got) {
					report(path, "array length differs (API %d, MCP %d)", len(want), len(got))
				}
				for i := range min(len(want), len(got)) {
					compare(fmt.Sprintf("%s[%d]", path, i), want[i], got[i])
				}
				return
			}
		}
		if !cmp.Equal(want, got) {
			report(path, "API %s, MCP %s", payloadValue(want), payloadValue(got))
		}
	}
	compare("$", want, got)
	if count > limit {
		fmt.Fprintf(&output, "... %d more differences\n", count-limit)
	}
	return output.String()
}

func payloadValue(value any) string {
	switch value := value.(type) {
	case map[string]any:
		return fmt.Sprintf("object (%d fields, nil=%t)", len(value), value == nil)
	case []any:
		return fmt.Sprintf("array (%d items, nil=%t)", len(value), value == nil)
	case nil:
		return "null"
	default:
		if text, ok := value.(string); ok {
			runes := []rune(text)
			if len(runes) > 120 {
				return fmt.Sprintf("%q… (%d characters)", string(runes[:120]), len(runes))
			}
			return fmt.Sprintf("%q", text)
		}
		return fmt.Sprintf("%v (%T)", value, value)
	}
}

// Accept either MCP structured data or its JSON text equivalent.
func mcpValue(t *testing.T, r *mcpsdk.CallToolResult) any {
	t.Helper()
	if r.IsError {
		data, err := json.Marshal(r.Content)
		if err != nil {
			t.Fatalf("encode MCP error content: %v", err)
		}
		t.Fatalf("unexpected tool error: %s", data)
	}
	if r.StructuredContent != nil {
		return r.StructuredContent
	}
	if len(r.Content) == 1 {
		if block, ok := r.Content[0].(*mcpsdk.TextContent); ok {
			var value any
			if err := json.Unmarshal([]byte(block.Text), &value); err == nil {
				return value
			}
		}
	}
	t.Fatal("expected tool data as JSON")
	return nil
}

func mcpArray(t *testing.T, result *mcpsdk.CallToolResult, field string) []any {
	t.Helper()
	value := mcpValue(t, result)
	object, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("expected an object containing %q, got %T", field, value)
	}
	items, ok := object[field].([]any)
	if !ok || items == nil {
		t.Fatalf("expected a non-null array in %q, got %T", field, object[field])
	}
	return items
}

// Compare the public error payload, ignoring transport metadata. Both prose
// ("not found") and a machine-readable NOT_FOUND code identify the outcome.
func notFoundPayload(t *testing.T, r *mcpsdk.CallToolResult) string {
	t.Helper()
	data, err := json.Marshal([]any{r.Content, r.StructuredContent})
	if err != nil {
		t.Fatal(err)
	}
	normalized := strings.NewReplacer("_", " ", "-", " ").Replace(strings.ToLower(string(data)))
	if !r.IsError || !strings.Contains(normalized, "not found") {
		if !r.IsError {
			t.Fatalf("expected a tool-level not-found result, got success (%d content blocks, structured content %s)", len(r.Content), payloadValue(r.StructuredContent))
		}
		t.Fatalf("expected a tool-level not-found result, got %s", payloadValue(string(data)))
	}
	return string(data)
}

func TestMCPReadOnlyTools(t *testing.T) {
	env, err := testutil.NewEnv(t.Context())
	if err != nil {
		t.Fatalf("start integration test environment: %v", err)
	}
	t.Cleanup(func() {
		if err := env.Close(); err != nil {
			t.Errorf("stop integration test environment: %v", err)
		}
	})
	workerKey := rand.Text()
	digest := sha256.Sum256([]byte(workerKey))
	pool := env.NewDB(t)
	h := server.New(pool, env.GameData, server.Options{WorkerApiKeyHash: hex.EncodeToString(digest[:])})
	api := httptest.NewServer(h)
	t.Cleanup(api.Close)
	gm := testutil.NewBrowser(h)
	gm.Register(t, "gm@example.com")
	player := testutil.NewBrowser(h)
	player.Register(t, "player@example.com")

	binary := filepath.Join(t.TempDir(), "mcp")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", binary, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build cmd/mcp: %v\n%s", err, output)
	}
	endpoint := startMCP(t, binary, api.URL+"/graphql")
	campaign := createCampaign(t, gm.Client, "Bridge")
	fighter, ok := (*env.GameData.CharacterClassMap)["fighter"]
	if !ok {
		t.Fatal("no fighter class in the game data")
	}
	anaID := createPartyMember(t, player.Client, &fighter, "Ana", campaign.InviteCode)
	otherPlayer := testutil.NewBrowser(h)
	otherPlayer.Register(t, "bo@example.com")
	boID := createPartyMember(t, otherPlayer.Client, &fighter, "Bo", campaign.InviteCode)

	assignment := func(seat, characterID string) string {
		t.Helper()
		fields := map[string]string{"campaignId": campaign.ID, "seat": seat}
		if characterID != "" {
			fields["characterId"] = characterID
		}
		data, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	// Mark only the GM and Ana as AI-controlled. Bo remains a human seat.
	if _, err := pool.Exec(t.Context(), "UPDATE campaigns SET gm_is_ai_controlled = true WHERE id = $1", campaign.ID); err != nil {
		t.Fatalf("provision AI GM seat: %v", err)
	}
	if _, err := pool.Exec(t.Context(), "UPDATE characters SET owner_id = NULL WHERE id = $1", anaID); err != nil {
		t.Fatalf("provision AI player seat: %v", err)
	}
	playerAssignment := assignment("player", anaID)
	gmAssignment := assignment("gm", "")
	workerAPI := func(assignmentJSON string) *client.Client {
		return client.New(h,
			client.Path("/graphql"),
			client.AddHeader("Authorization", "Bearer "+workerKey),
			client.AddHeader("X-DWAI-Worker-Assignment", assignmentJSON),
		)
	}
	playerAPI, gmAPI := workerAPI(playerAssignment), workerAPI(gmAssignment)
	t.Run("assigned worker cannot adjust XP", func(t *testing.T) {
		var result any
		err := playerAPI.Post(`mutation ($id: ID!) {
			characters { adjustXp(id: $id, delta: 1) { id } }
		}`, &result, client.Var("id", anaID))
		if err == nil || !strings.Contains(err.Error(), "UNAUTHENTICATED") {
			t.Fatalf("expected a human-only authorization error, got %v", err)
		}
	})
	headersFor := func(key, assignment string) http.Header {
		headers := make(http.Header)
		if key != "" {
			headers.Set("Authorization", "Bearer "+key)
		}
		if assignment != "" {
			headers.Set("X-DWAI-Worker-Assignment", assignment)
		}
		return headers
	}
	cookieOnly := headersFor("", playerAssignment)
	cookieOnly.Set("Cookie", player.SessionCookie().String())
	for _, denied := range []struct {
		name    string
		headers http.Header
	}{
		{"human session alone cannot read through MCP", cookieOnly},
		{"invalid pool key cannot read through MCP", headersFor(rand.Text(), playerAssignment)},
		{"pool key without assignment cannot read through MCP", headersFor(workerKey, "")},
		{"worker cannot assume a human player seat", headersFor(workerKey, assignment("player", boID))},
	} {
		t.Run(denied.name, func(t *testing.T) {
			session, err := connectMCP(t, endpoint, denied.headers)
			if err != nil {
				requireRequestDenied(t, err)
				return
			}
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			result, err := session.CallTool(ctx, &mcpsdk.CallToolParams{Name: "get_monster", Arguments: map[string]any{"key": "goblin"}})
			if err != nil {
				requireRequestDenied(t, err)
				return
			}
			if !result.IsError {
				t.Fatal("unauthorized MCP call returned compendium data")
			}
		})
	}
	asGM, err := connectMCP(t, endpoint, headersFor(workerKey, gmAssignment))
	if err != nil {
		t.Fatalf("connect MCP for assigned GM: %v", err)
	}
	asPlayer, err := connectMCP(t, endpoint, headersFor(workerKey, playerAssignment))
	if err != nil {
		t.Fatalf("connect MCP for assigned player: %v", err)
	}

	t.Run("host discovers the tools and their inputs", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		listed := map[string]*mcpsdk.Tool{}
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
		for _, name := range []string{"get_monster", "search_monsters", "list_party"} {
			tool := listed[name]
			if tool == nil {
				continue
			}
			data, err := json.Marshal(tool.OutputSchema)
			if err != nil {
				t.Fatal(err)
			}
			var schema jsonschema.Schema
			if err := json.Unmarshal(data, &schema); err != nil {
				t.Fatal(err)
			}
			if name != "get_monster" {
				field := "monsters"
				if name == "list_party" {
					field = "characters"
				}
				list := schema.Properties[field]
				if schema.Type != "object" || !slices.Contains(schema.Required, field) ||
					list == nil || list.Type != "array" || list.Items == nil || list.Items.Type != "object" {
					t.Errorf("%s should require %q as a non-null array of non-null objects, got %s", name, field, data)
					continue
				}
				schema = *list.Items
			}
			if name == "list_party" {
				looks := schema.Properties["looks"]
				if looks == nil || looks.Type != "array" || looks.Items == nil || looks.Items.Type != "object" {
					t.Errorf("list_party should advertise a non-null looks array with non-null items, got %s", data)
				}
				continue
			}
			attack := schema.Properties["attack"]
			if attack == nil || attack.Type != "" || len(attack.Types) != 0 || len(attack.AnyOf) != 2 ||
				attack.AnyOf[0].Type != "null" || attack.AnyOf[1].Type != "object" ||
				attack.AnyOf[1].Properties["tags"] == nil || attack.AnyOf[1].Properties["tags"].Type != "array" {
				t.Errorf("%s should advertise a nullable attack object with array tags, got %s", name, data)
			}
		}
		if tool := listed["get_character_sheet"]; tool != nil {
			data, err := json.Marshal(tool.OutputSchema)
			if err != nil {
				t.Fatal(err)
			}
			var schema jsonschema.Schema
			if err := json.Unmarshal(data, &schema); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"advancedMoves", "availableAdvancedMoves", "classMoves"} {
				field := schema.Properties[name]
				if field == nil || field.Type != "array" || field.Items == nil {
					t.Errorf("get_character_sheet.%s should advertise an array with an item schema, got %+v", name, field)
				}
			}
		}
	})

	t.Run("exact key returns the full compendium stat block", func(t *testing.T) {
		var want struct {
			Monsters struct{ ByKey map[string]any }
		}
		if err := playerAPI.Post(`{ monsters { byKey(key: "goblin") { ...MonsterFields } } }`+monsterFields, &want); err != nil {
			t.Fatal(err)
		}
		if want.Monsters.ByKey["name"] != "Goblin" {
			t.Fatal("expected a Goblin in the compendium")
		}
		got := mcpValue(t, callMCP(t, asPlayer, "get_monster", map[string]any{"key": "goblin"}))
		if diff := payloadDiff(want.Monsters.ByKey, got); diff != "" {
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
		if err := playerAPI.Post(`{ monsters { compendium { id name } } }`, &catalog); err != nil {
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
		got := mcpArray(t, callMCP(t, asPlayer, "search_monsters", map[string]any{"name": "rAgO"}), "monsters")
		if len(got) != len(want) {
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
		if diff := payloadDiff(map[string]any{"monsters": []any{}}, got); diff != "" {
			t.Error(diff)
		}
	})

	t.Run("party roster exposes the party view", func(t *testing.T) {
		var want struct {
			Campaigns struct{ ByID struct{ Characters []any } }
		}
		if err := playerAPI.Post(`query($id: ID!) { campaigns { byId(id: $id) { characters {
			id name alignmentType bondCount characterClass { name } hitPoints looks { id value }
			maxHitPoints owner { __typename ... on User { displayName } } raceMove { name }
		} } } }`, &want, client.Var("id", campaign.ID)); err != nil {
			t.Fatalf("%v\n%s", err, debug.Stack())
		}
		if len(want.Campaigns.ByID.Characters) != 2 {
			t.Fatalf("expected both seeded party members, got %v", want.Campaigns.ByID.Characters)
		}
		variants := map[string]string{}
		for _, member := range want.Campaigns.ByID.Characters {
			row, _ := member.(map[string]any)
			id, _ := row["id"].(string)
			owner, _ := row["owner"].(map[string]any)
			variants[id], _ = owner["__typename"].(string)
		}
		if variants[boID] != "User" {
			t.Fatalf("expected human ownership for Bo, got %v", variants[boID])
		}
		if variants[anaID] != "" { // Empty means no user (i.e. AI)
			t.Fatalf("expected AI ownership for Ana, got %v", variants[anaID])
		}
		got := mcpArray(t, callMCP(t, asPlayer, "list_party", map[string]any{"campaignId": campaign.ID}), "characters")
		indexRoster := func(source string, members []any) ([]string, map[string]map[string]any) {
			t.Helper()
			ids := make([]string, 0, len(members))
			byID := make(map[string]map[string]any, len(members))
			for i, member := range members {
				row, _ := member.(map[string]any)
				id, _ := row["id"].(string)
				if id == "" {
					t.Fatalf("%s party member at index %d has no character ID", source, i)
				}
				if _, exists := byID[id]; exists {
					t.Fatalf("%s party roster has duplicate character ID %q", source, id)
				}
				ids = append(ids, id)
				byID[id] = row
			}
			return ids, byID
		}
		wantIDs, wantByID := indexRoster("API", want.Campaigns.ByID.Characters)
		gotIDs, gotByID := indexRoster("MCP", got)
		if diff := cmp.Diff(wantIDs, gotIDs); diff != "" {
			t.Errorf("party roster IDs in order (-API +MCP):\n%s", diff)
		}
		for _, id := range wantIDs {
			if member, exists := gotByID[id]; exists {
				if diff := payloadDiff(wantByID[id], member); diff != "" {
					t.Errorf("party member %q (%s) (-API +MCP):\n%s", wantByID[id]["name"], id, diff)
				}
			}
		}
	})
	for _, actor := range []struct {
		name    string
		session *mcpsdk.ClientSession
		api     *client.Client
	}{{"assigned player", asPlayer, playerAPI}, {"assigned GM", asGM, gmAPI}} {
		t.Run(actor.name+" reads the character sheet", func(t *testing.T) {
			var want struct{ Characters struct{ ByID map[string]any } }
			if err := actor.api.Post(mcpSheetQuery, &want, client.Var("id", anaID)); err != nil {
				t.Fatal(err)
			}
			if want.Characters.ByID["id"] != anaID || want.Characters.ByID["viewerIsOwner"] != (actor.session == asPlayer) {
				t.Fatalf("unexpected sheet id or ownership for %s", actor.name)
			}
			got := mcpValue(t, callMCP(t, actor.session, "get_character_sheet", map[string]any{"campaignId": campaign.ID, "characterId": anaID}))
			if diff := payloadDiff(want.Characters.ByID, got); diff != "" {
				t.Errorf("sheet (-API +MCP):\n%s", diff)
			}
		})
	}
	t.Run("assigned GM reads another party member's sheet", func(t *testing.T) {
		var want struct{ Characters struct{ ByID map[string]any } }
		if err := gmAPI.Post(mcpSheetQuery, &want, client.Var("id", boID)); err != nil {
			t.Fatal(err)
		}
		if want.Characters.ByID["id"] != boID {
			t.Fatal("assigned GM could not read Bo's sheet")
		}
		got := mcpValue(t, callMCP(t, asGM, "get_character_sheet", map[string]any{"campaignId": campaign.ID, "characterId": boID}))
		if diff := payloadDiff(want.Characters.ByID, got); diff != "" {
			t.Errorf("sheet (-API +MCP):\n%s", diff)
		}
	})
	t.Run("invisible and out-of-campaign sheets look like unknown sheets", func(t *testing.T) {
		second := createCampaign(t, gm.Client, "Harbor")
		read := func(s *mcpsdk.ClientSession, campaignID, characterID string) string {
			return notFoundPayload(t, callMCP(t, s, "get_character_sheet", map[string]any{"campaignId": campaignID, "characterId": characterID}))
		}
		unknown := read(asPlayer, campaign.ID, "00000000-0000-4000-8000-000000000001")
		if got := read(asPlayer, campaign.ID, boID); got != unknown {
			t.Errorf("another player's sheet: got %q, want %q", got, unknown)
		}
		if got := read(asGM, second.ID, anaID); got != unknown {
			t.Errorf("GM supplied a different campaign they run: got %q, want %q", got, unknown)
		}
	})
}

type campaignFixture struct {
	ID         string
	InviteCode string
}

func createCampaign(t *testing.T, c *client.Client, name string) campaignFixture {
	t.Helper()
	var resp struct {
		Campaigns struct{ Create campaignFixture }
	}
	if err := c.Post(`mutation ($input: CampaignInput!) {
		campaigns { create(input: $input) { id inviteCode } }
	}`, &resp, client.Var("input", map[string]any{"name": name})); err != nil {
		t.Fatalf("create campaign %q: %v", name, err)
	}
	return resp.Campaigns.Create
}

func createPartyMember(t *testing.T, c *client.Client, class *models.CharacterClassModel, name, inviteCode string) string {
	t.Helper()
	input := modelstest.ValidCreateCharacterInput(class)
	input.Name = name
	var resp struct {
		Characters struct{ Create struct{ ID string } }
	}
	if err := c.Post(`mutation ($input: CreateCharacterInput!) {
		characters { create(input: $input) { id } }
	}`, &resp, client.Var("input", input)); err != nil {
		t.Fatalf("create character %q: %v", name, err)
	}
	id := resp.Characters.Create.ID
	if err := c.Post(`mutation ($code: String!, $characterId: ID!) {
		campaigns { join(code: $code, characterId: $characterId) { id } }
	}`, &struct {
		Campaigns struct{ Join struct{ ID string } }
	}{}, client.Var("code", inviteCode), client.Var("characterId", id)); err != nil {
		t.Fatalf("join campaign with character %q: %v", name, err)
	}
	return id
}

const monsterFields = `
fragment MonsterFields on Monster {
	id name source sourceKey setting { key name }
	hp armor attack { name damage piercing ignoresArmor tags }
	tags instinct description moves specialQualities
}`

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
