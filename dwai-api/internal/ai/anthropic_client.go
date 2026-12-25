package ai

import (
	"context"
	"io"
	"maps"
	"os"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

const AnthropicApiType = "anthropic"

type AnthropicClient struct {
	client anthropic.Client
}

func NewAnthropicClient() AnthropicClient {
	apiKey := os.Getenv("ANTHROPIC_API_KEY")

	return AnthropicClient{client: anthropic.NewClient(option.WithAPIKey(apiKey))}
}

func extractText(message *anthropic.Message) string {
	var sb strings.Builder
	for _, block := range message.Content {
		if textBlock, ok := block.AsAny().(anthropic.TextBlock); ok {
			sb.WriteString(textBlock.Text)
		}
	}
	return sb.String()
}

func (a AnthropicClient) Message(request MessageRequest) (string, error) {
	skills, err := loadSkillIds(AnthropicApiType)
	if err != nil {
		return "", err
	}

	skillParams := make([]anthropic.SkillParams, 0)

	for skill := range maps.Values(skills) {
		skillParams = append(skillParams, anthropic.SkillParams{
			SkillID: skill.SkillId,
			Type:    anthropic.SkillParamsTypeCustom,
			Version: anthropic.String("latest"),
		})
	}

	response, err := a.client.Messages.New(context.TODO(), anthropic.MessageNewParams{
		Container: anthropic.MessageCreateParamsContainerUnion{
			OfContainers: &anthropic.ContainerParams{
				Skills: skillParams,
			},
		},
		MaxTokens: 4096,
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.NewTextBlock(request.Message)),
		},
		Model: anthropic.ModelClaudeOpus5_5,
	})
	if err != nil {
		return "", err
	}

	return extractText(response), nil
}

func (a AnthropicClient) RegisterSkill(name string, role *Role, zipFile *os.File) error {
	skill, err := a.client.Skills.New(context.TODO(), anthropic.SkillNewParams{
		Files: []io.Reader{zipFile},
	})
	if err != nil {
		return err
	}

	return storeSkillId(AnthropicApiType, role, name, skill.ID)
}
