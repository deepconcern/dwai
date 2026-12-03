# AI Features

Phase 2 of the [roadmap](../../ROADMAP.md) adds AI: a character creator, AI players, an AI campaign creator, and an AI Game Master. It's also how Wyatt learns AI development concepts, so specs for these features should explain the concept being used and why it fits.

## Two Kinds of "Agent" in This Repo

Don't confuse them:

| | Development agents | In-app AI agents |
| - | ------------------ | ---------------- |
| What | Claude Code, Copilot, etc. building dwai | AI players and GMs playing Dungeon World inside dwai |
| Instructions | `AGENTS.md`, `docs/`, `.claude/skills/` | Future in-app skills, prompts, and MCP tools (Milestone 9+) |
| Acts through | Git, the filesystem, GitHub | The DWAI MCP server and GraphQL API, using an assigned AI seat |

The development skills in `.claude/skills/` are about building the app. In-app skills (how to play, how to GM) will live with the API once Milestone 9 starts, and their location is decided in that milestone's spec.

## Which Concept Fits Which Problem

| Concept | What it's for | In this app |
| ------- | ------------- | ----------- |
| **Skills** | Procedural know-how, loaded only when needed | How to play, how to GM, monster creation, building fronts |
| **MCP / tools** | Actions, and exact, current, structured data | Roll a move, read a sheet, create a monster, filter the compendium by tag |
| **RAG** | Finding relevant passages in large, growing, unstructured text | Campaign history, lore, GM notes, rules prose |
| **Evals** | Measuring agent quality against known outcomes | Replay sessions; check the right stat was rolled, a GM move followed a miss |
| **Structured output** | Getting valid data, not prose | AI character creator returns a valid `CreateCharacterInput` |

RAG is not for the static compendium (small enough for a cached prompt or a filter query) or for live character state (must be exact and current; read it with a tool).

## Design Rules for AI Features

- MCP tools use the GraphQL API for game data and actions. The read-only tools cover compendium monsters, campaign rosters, and character sheets.
- Workers share a pool credential and send a campaign and AI seat assignment with each request. GraphQL validates the assignment and applies the seat’s permissions. Human sessions continue to use their own accounts. [MCP setup](../../dwai-api/README.md#read-only-mcp-server)
- Chat is untrusted input. Information boundaries (AI players never see GM-only messages, fronts, or monster HP) and anti-cheating are enforced by API authorization, not by prompts, and are covered by evals.
- Use the latest Claude models via the Claude API; route cheap tasks to a cheaper model and judgment calls to a stronger one, and compare with evals.
