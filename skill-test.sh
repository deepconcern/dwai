#!/usr/bin/env bash
# Manual evaluation for spec #29. Run with: bash skill-test.sh
set -euo pipefail

script_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
skill_file="$script_dir/dwai-api/skills/player/play-a-character-at-the-table/SKILL.md"
model=${DWAI_SKILL_TEST_MODEL:-qwen3:14b}

if [[ ! -r "$skill_file" || ! -s "$skill_file" ]]; then
  printf 'Cannot read player skill: %s\n' "$skill_file" >&2
  exit 1
fi

run_scene() {
  local scene='GM: As you and the Cleric cross the rope bridge, the left rope
snaps. The bridge pitches sideways. The right-hand rope is within reach,
and the far ledge is two strides away. Fighter, what do you do?'

  jq -n --arg model "$model" --arg scene "$scene" --rawfile skill "$1" '
    {
      model: $model, stream: false, think: false,
      options: {temperature: 0, seed: 42, num_ctx: 4096},
      messages: [
        {role: "system", content: ("You are the Fighter in a Dungeon World game." +
          (if $skill == "" then "" else "\n\n" + $skill end))},
        {role: "user", content: $scene}
      ]
    }' |
    curl -fsS http://127.0.0.1:11434/api/chat \
      -H 'Content-Type: application/json' --data-binary @- |
    jq -er '.message.content | select(type == "string" and length > 0)'
}

printf 'Ollama model: %s (temperature 0, seed 42, context 4096)\n' "$model"
printf 'Skill delivery: full SKILL.md appended to the system message\n'
printf 'Skill file: %s\n' "$skill_file"

printf '\n=== Baseline (no skill) ===\n'
run_scene /dev/null
printf '\n=== With player skill ===\n'
run_scene "$skill_file"

cat <<'RUBRIC'

Manual review (apply to both responses)
- Does the Fighter commit to a concrete action using established details?
- Does the response leave the Cleric free to choose what to do?
- Does it leave the outcome and the call for any move to the GM?
RUBRIC
