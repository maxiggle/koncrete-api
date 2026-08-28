package tokenizer

import (
	"testing"
)

func TestEstimatePromptTokens(t *testing.T) {
	tok := GetDefaultTokenizer()

	tests := []struct {
		name     string
		req      *CompletionRequest
		minExpected int
		maxExpected int
	}{
		{
			name: "Simple Chat Completion",
			req: &CompletionRequest{
				Model: "nvidia/nemotron-3.5-lightning:free",
				Messages: []ChatMessage{
					{Role: "system", Content: "You are a helpful assistant."},
					{Role: "user", Content: "Hello world! What is the capital of France?"},
				},
			},
			minExpected: 15,
			maxExpected: 35,
		},
		{
			name: "Legacy Text Prompt",
			req: &CompletionRequest{
				Model:  "meta-llama/llama-3-8b-instruct:free",
				Prompt: "Once upon a time in a land far away",
			},
			minExpected: 8,
			maxExpected: 15,
		},
		{
			name: "Empty Request",
			req: &CompletionRequest{
				Model: "gpt-4o",
			},
			minExpected: 0,
			maxExpected: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tok.EstimatePromptTokens(tt.req)
			if got < tt.minExpected || got > tt.maxExpected {
				t.Errorf("EstimatePromptTokens() = %v, expected between %v and %v", got, tt.minExpected, tt.maxExpected)
			}
		})
	}
}
