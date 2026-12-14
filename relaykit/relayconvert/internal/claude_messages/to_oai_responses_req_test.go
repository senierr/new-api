package claudemessages

import (
	"context"
	"testing"

	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/relayconvert/convmeta"
	kitutil "github.com/QuantumNous/new-api/relaykit/relayconvert/kitutil"
	"github.com/QuantumNous/new-api/relaykit/relayconvert/reasoning"
	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClaudeMessagesRequestToOpenAIResponsesMapsVideoAndRejectsUnsupportedBlocks(t *testing.T) {
	t.Run("video becomes input_video", func(t *testing.T) {
		got, err := ClaudeMessagesRequestToOpenAIResponses(context.Background(), dto.ClaudeRequest{
			Model:     "claude-test",
			MaxTokens: lo.ToPtr(uint(64)),
			Messages: []dto.ClaudeMessage{{
				Role: "user",
				Content: []dto.ClaudeMediaMessage{{
					Type:   "video",
					Source: &dto.ClaudeMessageSource{Type: "url", Url: "https://example.com/clip.mp4"},
				}},
			}},
		}, &convmeta.Values{})
		require.NoError(t, err)

		var input []map[string]any
		require.NoError(t, kitutil.Unmarshal(got.Input, &input))
		require.Len(t, input, 1)
		content, ok := input[0]["content"].([]any)
		require.True(t, ok)
		require.Len(t, content, 1)
		part, ok := content[0].(map[string]any)
		require.True(t, ok)
		assert.Equal(t, "input_video", part["type"])
		videoURL, ok := part["video_url"].(map[string]any)
		require.True(t, ok)
		assert.Equal(t, "https://example.com/clip.mp4", videoURL["url"])
	})

	t.Run("input_audio is a client error", func(t *testing.T) {
		_, err := ClaudeMessagesRequestToOpenAIResponses(context.Background(), dto.ClaudeRequest{
			Model:     "claude-test",
			MaxTokens: lo.ToPtr(uint(64)),
			Messages: []dto.ClaudeMessage{{
				Role: "user",
				Content: []dto.ClaudeMediaMessage{{
					Type: "input_audio",
				}},
			}},
		}, &convmeta.Values{})
		require.Error(t, err)
		require.True(t, reasoning.IsClientError(err))
		assert.Contains(t, err.Error(), `unsupported Claude content block type "input_audio"`)
	})

	t.Run("invalid tools is a client error", func(t *testing.T) {
		_, err := ClaudeMessagesRequestToOpenAIResponses(context.Background(), dto.ClaudeRequest{
			Model:     "claude-test",
			MaxTokens: lo.ToPtr(uint(64)),
			Tools:     map[string]any{"not": "an array"},
			Messages:  []dto.ClaudeMessage{{Role: "user", Content: "hi"}},
		}, &convmeta.Values{})
		require.Error(t, err)
		require.True(t, reasoning.IsClientError(err))
		assert.Contains(t, err.Error(), "invalid Claude tools")
	})
}
