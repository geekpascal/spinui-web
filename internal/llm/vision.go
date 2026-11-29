package llm

import (
	"fmt"
	"strings"
)

// SupportsVision reports whether the configured provider/model accepts image_url content.
func SupportsVision(cfg Config) bool {
	provider := strings.ToLower(strings.TrimSpace(cfg.Provider))
	model := strings.ToLower(strings.TrimSpace(cfg.Model))

	if model != "" {
		if hasVisionModelHint(model) {
			return true
		}
		if hasNonVisionModelHint(model) && !strings.Contains(model, "gemini") {
			return false
		}
	}

	switch provider {
	case LocalProviderID:
		// The server reports vision for its models; hints cover the rest.
		if info, ok := localModelInfo(cfg.Model); ok && info.Vision {
			return true
		}
		return false
	case "suicode":
		// SuiCode routes vision tasks to a vision-capable sub-model.
		return true
	case "gemini", "openai", "anthropic":
		return true
	case "moonshot":
		// Kimi K3 has native vision. Older K2 IDs are text-first; allow
		// explicitly when the model name indicates K3 / vision.
		return isKimiK3(model) || strings.Contains(model, "vision") || strings.Contains(model, "vl")
	case "deepseek":
		return strings.Contains(model, "vl") || strings.Contains(model, "vision")
	default:
		return false
	}
}

// VisionUnsupportedMessage explains why image attachments cannot be used.
func VisionUnsupportedMessage(cfg Config) string {
	name := strings.TrimSpace(cfg.Provider)
	if name == "" {
		name = "This provider"
	}
	model := strings.TrimSpace(cfg.Model)
	if model != "" {
		name = fmt.Sprintf("%s (%s)", name, model)
	}
	return fmt.Sprintf(
		"%s does not support image attachments. Switch to Kimi K3.1, Gemini, OpenAI, Anthropic Claude or DeepSeek Flash in Settings, or remove the attached image(s).",
		name,
	)
}

func hasVisionModelHint(model string) bool {
	hints := []string{
		"gpt-4o",
		"gpt-4-turbo",
		"gpt-4-vision",
		"gpt-5",
		"gpt-6",
		"gemini",
		"claude-", // every current Claude model reads images
		"kimi-k3",
		"deepseek-flash",
		"deepseek-v4.1-flash",
		"vision",
		"llava",
		"bakllava",
		"pixtral",
		"qwen-vl",
		"qwen2-vl",
		"llama-3.2",
		"llama-4",
	}
	for _, hint := range hints {
		if strings.Contains(model, hint) {
			return true
		}
	}
	return false
}

func hasNonVisionModelHint(model string) bool {
	hints := []string{
		"deepseek-chat",
		"deepseek-reasoner",
		"deepseek-coder",
		"deepseek-v4-pro",
		"gpt-oss",
		"llama-3.3",
		"llama3.3",
		"qwen2.5-coder",
		"qwen2.5",
		"mistral",
		"mixtral",
		"codellama",
	}
	for _, hint := range hints {
		if strings.Contains(model, hint) {
			return true
		}
	}
	return false
}

// flattenVisionContent converts multimodal content parts into plain text for text-only models.
func flattenVisionContent(content any) any {
	parts, ok := content.([]ContentPart)
	if !ok {
		return content
	}

	var texts []string
	imageCount := 0
	for _, part := range parts {
		switch part.Type {
		case "text":
			if strings.TrimSpace(part.Text) != "" {
				texts = append(texts, part.Text)
			}
		case "image_url":
			imageCount++
		}
	}

	msg := strings.Join(texts, "\n")
	if imageCount > 0 {
		note := fmt.Sprintf(
			"[Note: %d image(s) were attached but cannot be analyzed by the current model. Use Kimi K3, Gemini, OpenAI, or Anthropic Claude for vision support.]",
			imageCount,
		)
		if msg != "" {
			msg += "\n\n" + note
		} else {
			msg = note
		}
	}
	return msg
}
