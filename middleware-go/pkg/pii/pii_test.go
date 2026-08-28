package pii

import (
	"strings"
	"testing"
)

func TestScanner_ScanAndProcess(t *testing.T) {
	scanner := NewScanner()

	tests := []struct {
		name           string
		input          string
		action         ActionType
		expectPII      bool
		expectedType   EntityType
		mustContain    string
		mustNotContain string
	}{
		{
			name:           "Nigerian NIN detection (11 digits)",
			input:          "My Nigerian National Identity Number is 58493021948 for KYC verification.",
			action:         ActionRedact,
			expectPII:      true,
			expectedType:   EntityNIN,
			mustContain:    "[REDACTED_NIN]",
			mustNotContain: "58493021948",
		},
		{
			name:           "Nigerian NIN with hyphens",
			input:          "NIN: 584-9302-1948 registered with NIMC",
			action:         ActionRedact,
			expectPII:      true,
			expectedType:   EntityNIN,
			mustContain:    "[REDACTED_NIN]",
			mustNotContain: "584-9302-1948",
		},
		{
			name:           "Email detection and redaction",
			input:          "Contact John Doe at john.doe@example.com for secret info.",
			action:         ActionRedact,
			expectPII:      true,
			expectedType:   EntityEmail,
			mustNotContain: "john.doe@example.com",
		},
		{
			name:           "Credit Card Luhn Valid",
			input:          "Pay using 4532015112830366 before end of day",
			action:         ActionRedact,
			expectPII:      true,
			expectedType:   EntityCreditCard,
			mustContain:    "[REDACTED_CARD]",
			mustNotContain: "4532015112830366",
		},
		{
			name:           "API Key detection",
			input:          "Use secret token_dummy_sample_key_9876543210_abcdef to call upstream",
			action:         ActionRedact,
			expectPII:      true,
			expectedType:   EntityAPIKey,
			mustContain:    "[REDACTED_API_KEY]",
		},
		{
			name:           "Clean text without PII",
			input:          "Explain quantum computing in simple terms for beginners.",
			action:         ActionRedact,
			expectPII:      false,
			mustContain:    "Explain quantum computing",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := scanner.ScanAndProcess(tt.input, tt.action)
			if res.HasPII != tt.expectPII {
				t.Fatalf("Expected HasPII = %v, got %v", tt.expectPII, res.HasPII)
			}
			if tt.expectPII && len(res.Matches) > 0 {
				found := false
				for _, m := range res.Matches {
					if m.Type == tt.expectedType {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("Expected match type %v in %v", tt.expectedType, res.Matches)
				}
			}
			if tt.mustContain != "" && !strings.Contains(res.CleanedText, tt.mustContain) {
				t.Errorf("Expected cleaned text to contain %q, got %q", tt.mustContain, res.CleanedText)
			}
			if tt.mustNotContain != "" && strings.Contains(res.CleanedText, tt.mustNotContain) {
				t.Errorf("Expected cleaned text to NOT contain %q, got %q", tt.mustNotContain, res.CleanedText)
			}
		})
	}
}

func TestIsValidNIN(t *testing.T) {
	tests := []struct {
		nin   string
		valid bool
	}{
		{"58493021948", true},
		{"584-9302-1948", true},
		{"584 9302 1948", true},
		{"11111111111", false}, // All same digits
		{"00000000000", false}, // All zeroes
		{"12345678901", false}, // Sequential
		{"12345", false},       // Too short
		{"1234567890123", false}, // Too long
	}

	for _, tt := range tests {
		got := IsValidNIN(tt.nin)
		if got != tt.valid {
			t.Errorf("IsValidNIN(%q) = %v, expected %v", tt.nin, got, tt.valid)
		}
	}
}
