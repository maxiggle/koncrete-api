package tokenizer

import (
	"encoding/json"
	"strings"
	"sync"
	"unicode"

	"github.com/pkoukk/tiktoken-go"
)

type Tokenizer struct {
	mu           sync.RWMutex
	bpeEncoders  map[string]*tiktoken.Tiktoken
}

var defaultTokenizer *Tokenizer
var once sync.Once

// GetDefaultTokenizer returns a singleton Tokenizer instance.
func GetDefaultTokenizer() *Tokenizer {
	once.Do(func() {
		defaultTokenizer = NewTokenizer()
	})
	return defaultTokenizer
}

// NewTokenizer initializes the tokenizer instance.
func NewTokenizer() *Tokenizer {
	return &Tokenizer{
		bpeEncoders: make(map[string]*tiktoken.Tiktoken),
	}
}

// ChatMessage represents a single message in an OpenAI/OpenRouter chat completion request.
type ChatMessage struct {
	Role    string      `json:"role"`
	Content interface{} `json:"content"` // can be string or array of parts
	Name    string      `json:"name,omitempty"`
}

// CompletionRequest represents an incoming completion or chat completion payload.
type CompletionRequest struct {
	Model       string        `json:"model"`
	Messages    []ChatMessage `json:"messages,omitempty"`
	Prompt      interface{}   `json:"prompt,omitempty"` // string or []string
	MaxTokens   int           `json:"max_tokens,omitempty"`
	Temperature *float64      `json:"temperature,omitempty"`
	Stream      bool          `json:"stream,omitempty"`
}

// EstimatePromptTokens calculates or approximates the number of prompt tokens for a given request.
func (t *Tokenizer) EstimatePromptTokens(req *CompletionRequest) int {
	if req == nil {
		return 0
	}

	modelEncoding := getEncodingForModel(req.Model)
	t.mu.RLock()
	enc, ok := t.bpeEncoders[modelEncoding]
	t.mu.RUnlock()

	if !ok {
		var err error
		enc, err = tiktoken.GetEncoding(modelEncoding)
		if err == nil && enc != nil {
			t.mu.Lock()
			t.bpeEncoders[modelEncoding] = enc
			t.mu.Unlock()
		}
	}

	if len(req.Messages) > 0 {
		tokens := 3
		for _, msg := range req.Messages {
			tokens += 3
			contentStr := extractContentString(msg.Content)
			if enc != nil {
				tokens += len(enc.Encode(contentStr, nil, nil))
				tokens += len(enc.Encode(msg.Role, nil, nil))
				if msg.Name != "" {
					tokens += len(enc.Encode(msg.Name, nil, nil)) + 1
				}
			} else {
				tokens += heuristicTokenCount(contentStr) + heuristicTokenCount(msg.Role)
			}
		}
		return tokens
	}

	if req.Prompt != nil {
		promptStr := extractPromptString(req.Prompt)
		if enc != nil {
			return len(enc.Encode(promptStr, nil, nil))
		}
		return heuristicTokenCount(promptStr)
	}

	return 0
}

func getEncodingForModel(model string) string {
	modelLower := strings.ToLower(model)
	if strings.Contains(modelLower, "gpt-4o") || strings.Contains(modelLower, "o1") || strings.Contains(modelLower, "o3") {
		return "o200k_base"
	}
	// Default BPE encoding for GPT-4, GPT-3.5, Mistral, LLaMA approximation
	return "cl100k_base"
}

func extractContentString(content interface{}) string {
	if content == nil {
		return ""
	}
	switch v := content.(type) {
	case string:
		return v
	case []interface{}:
		var sb strings.Builder
		for _, item := range v {
			if m, ok := item.(map[string]interface{}); ok {
				if text, ok := m["text"].(string); ok {
					sb.WriteString(text)
					sb.WriteString(" ")
				}
			}
		}
		return sb.String()
	default:
		b, _ := json.Marshal(content)
		return string(b)
	}
}

func extractPromptString(prompt interface{}) string {
	switch v := prompt.(type) {
	case string:
		return v
	case []interface{}:
		var sb strings.Builder
		for _, item := range v {
			if str, ok := item.(string); ok {
				sb.WriteString(str)
				sb.WriteString(" ")
			}
		}
		return sb.String()
	default:
		b, _ := json.Marshal(prompt)
		return string(b)
	}
}

// heuristicTokenCount estimates token count (~1 token per 4 characters / 0.75 words)
func heuristicTokenCount(text string) int {
	if len(text) == 0 {
		return 0
	}
	words := 0
	inWord := false
	for _, r := range text {
		if unicode.IsSpace(r) {
			inWord = false
		} else if !inWord {
			inWord = true
			words++
		}
	}
	byChar := (len(text) + 3) / 4
	byWord := int(float64(words) * 1.33)
	if byChar > byWord {
		return byChar
	}
	return byWord
}
