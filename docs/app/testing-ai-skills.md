# Testing DWAI skills with Ollama

This step checks two things. First, can a local model use the player skill to
answer the GM? Second, can the worker pick the right skills for a player or GM?
The first check works today. The second is the piece to build next.

## Try the player skill today

1. Make sure Ollama is running. If it isn't, run `ollama serve` in a separate
   terminal. Ollama serves its local API from the same installation.
2. If you haven't downloaded the model yet, run `ollama pull qwen3:14b`.
3. From the repo root, run `bash skill-test.sh`. The script uses the local
   Ollama API to send the same rope-bridge scene twice. It adds the player
   skill to the system message for the second run.
4. Read both answers. Does the Fighter attempt something concrete using the
   scene? Does the Cleric get to choose what they do? Does the GM get to call
   any move and decide what happens?

For a quick interactive try, run `ollama run qwen3:14b` and paste in the skill
and scene. Use the script when you want a repeatable comparison with the same
model settings.

## Build the worker's skill picker

1. Start with the role the API has already validated for the turn.
2. Load the Markdown files from `dwai-api/skills/shared` and the matching
   `player` or `gm` directory.
3. Test the result without running a model.

| Assigned role | Skills to load |
| --- | --- |
| Player | Recognize a move, Play a character at the table |
| GM | Recognize a move, Run the conversation |

When you wire up the worker's Ollama call, put the selected skill text in the
system message and send the scene as a separate user message. The script
already shows how to do that. Ollama needs no skill uploads or IDs. Claude
and OpenAI registration can come later.

See [spec #29](https://github.com/deepconcern/dwai/issues/29) for the milestone
acceptance criteria.
