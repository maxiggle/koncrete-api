package pii

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

type ActionType string

const (
	ActionRedact ActionType = "REDACT"
	ActionBlock  ActionType = "BLOCK"
	ActionAudit  ActionType = "AUDIT"
)

type EntityType string

const (
	EntityEmail       EntityType = "EMAIL"
	EntityCreditCard  EntityType = "CREDIT_CARD"
	EntityNIN         EntityType = "NIN" // Nigerian National Identification Number (11 digits)
	EntitySSN         EntityType = "SSN"
	EntityPhoneNumber EntityType = "PHONE_NUMBER"
	EntityAPIKey      EntityType = "API_KEY"
)

type DetectionMatch struct {
	Type        EntityType `json:"type"`
	Value       string     `json:"value"`
	MaskedValue string     `json:"masked_value"`
	StartIndex  int        `json:"start_index"`
	EndIndex    int        `json:"end_index"`
}

type ScanResult struct {
	HasPII      bool             `json:"has_pii"`
	Matches     []DetectionMatch `json:"matches"`
	CleanedText string           `json:"cleaned_text"`
}

type Scanner struct {
	emailRegex    *regexp.Regexp
	ninRegex      *regexp.Regexp
	ssnRegex      *regexp.Regexp
	phoneRegex    *regexp.Regexp
	cardRegex     *regexp.Regexp
	apiKeyRegexes []*regexp.Regexp
}

func NewScanner() *Scanner {
	return &Scanner{
		emailRegex: regexp.MustCompile(`(?i)[a-z0-9._%+\-]+@[a-z0-9.\-]+\.[a-z]{2,}`),
		// Matches 11-digit NIN patterns with optional hyphen/space separators (e.g. 12345678901, 123-4567-8901, 1234 5678 901)
		ninRegex:   regexp.MustCompile(`\b\d{11}\b|\b\d{4}[- ]\d{3}[- ]\d{4}\b|\b\d{3}[- ]\d{4}[- ]\d{4}\b`),
		ssnRegex:   regexp.MustCompile(`\b\d{3}[- ]?\d{2}[- ]?\d{4}\b`),
		phoneRegex: regexp.MustCompile(`(?:\+?(\d{1,3}))?[-. (]*(\d{3})[-. )]*(\d{3})[-. ]*(\d{4})(?: *x(\d+))?`),
		cardRegex:  regexp.MustCompile(`\b(?:\d[ -]*?){13,19}\b`),
		apiKeyRegexes: []*regexp.Regexp{
			regexp.MustCompile(`(?i)(?:sk|pk|api[_-]?key|secret|token)[\w-]{20,}`),
			regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\b`), // JWT
			regexp.MustCompile(`\b(?:AKIA|ABIA|ACCA|ASIA)[0-9A-Z]{16}\b`),                          // AWS Key
		},
	}
}

// ScanAndProcess inspects the input text, finds PII occurrences, and applies the requested action.
func (s *Scanner) ScanAndProcess(input string, action ActionType) ScanResult {
	var matches []DetectionMatch

	for _, loc := range s.emailRegex.FindAllStringIndex(input, -1) {
		val := input[loc[0]:loc[1]]
		matches = append(matches, DetectionMatch{
			Type:        EntityEmail,
			Value:       val,
			MaskedValue: maskEmail(val),
			StartIndex:  loc[0],
			EndIndex:    loc[1],
		})
	}

	for _, loc := range s.ninRegex.FindAllStringIndex(input, -1) {
		val := input[loc[0]:loc[1]]
		digits := extractDigits(val)
		if IsValidNIN(digits) {
			matches = append(matches, DetectionMatch{
				Type:        EntityNIN,
				Value:       val,
				MaskedValue: "[REDACTED_NIN]",
				StartIndex:  loc[0],
				EndIndex:    loc[1],
			})
		}
	}

	for _, loc := range s.ssnRegex.FindAllStringIndex(input, -1) {
		val := input[loc[0]:loc[1]]
		digits := extractDigits(val)
		if len(digits) == 9 && !isTrivialSequence(digits) && !overlapsWithMatches(loc[0], loc[1], matches) {
			matches = append(matches, DetectionMatch{
				Type:        EntitySSN,
				Value:       val,
				MaskedValue: "[REDACTED_SSN]",
				StartIndex:  loc[0],
				EndIndex:    loc[1],
			})
		}
	}

	for _, loc := range s.cardRegex.FindAllStringIndex(input, -1) {
		val := input[loc[0]:loc[1]]
		digits := extractDigits(val)
		if len(digits) >= 13 && len(digits) <= 19 && isValidLuhn(digits) {
			matches = append(matches, DetectionMatch{
				Type:        EntityCreditCard,
				Value:       val,
				MaskedValue: "[REDACTED_CARD]",
				StartIndex:  loc[0],
				EndIndex:    loc[1],
			})
		}
	}

	for _, re := range s.apiKeyRegexes {
		for _, loc := range re.FindAllStringIndex(input, -1) {
			val := input[loc[0]:loc[1]]
			matches = append(matches, DetectionMatch{
				Type:        EntityAPIKey,
				Value:       val,
				MaskedValue: "[REDACTED_API_KEY]",
				StartIndex:  loc[0],
				EndIndex:    loc[1],
			})
		}
	}

	for _, loc := range s.phoneRegex.FindAllStringIndex(input, -1) {
		val := input[loc[0]:loc[1]]
		digits := extractDigits(val)
		if len(digits) >= 10 && len(digits) <= 13 && !overlapsWithMatches(loc[0], loc[1], matches) {
			matches = append(matches, DetectionMatch{
				Type:        EntityPhoneNumber,
				Value:       val,
				MaskedValue: "[REDACTED_PHONE]",
				StartIndex:  loc[0],
				EndIndex:    loc[1],
			})
		}
	}

	hasPII := len(matches) > 0
	cleanedText := input

	if hasPII && action == ActionRedact {
		cleanedText = s.applyRedactions(input, matches)
	}

	return ScanResult{
		HasPII:      hasPII,
		Matches:     matches,
		CleanedText: cleanedText,
	}
}

// IsValidNIN validates whether an 11-digit string matches the criteria for a Nigerian National Identification Number.
func IsValidNIN(nin string) bool {
	digits := extractDigits(nin)
	if len(digits) != 11 {
		return false
	}

	// Reject repetitive trivial sequences (e.g. 00000000000, 11111111111, 99999999999)
	allSame := true
	for i := 1; i < len(digits); i++ {
		if digits[i] != digits[0] {
			allSame = false
			break
		}
	}
	if allSame {
		return false
	}

	// Reject sequential runs
	if digits == "12345678901" || digits == "01234567890" || digits == "09876543210" {
		return false
	}

	return true
}

func (s *Scanner) applyRedactions(input string, matches []DetectionMatch) string {
	result := input
	// Replace in order from longest match or specific placeholder
	for _, m := range matches {
		if strings.Contains(result, m.Value) {
			result = strings.ReplaceAll(result, m.Value, m.MaskedValue)
		}
	}
	return result
}

func maskEmail(email string) string {
	parts := strings.Split(email, "@")
	if len(parts) != 2 {
		return "[REDACTED_EMAIL]"
	}
	name := parts[0]
	if len(name) <= 2 {
		return "*@" + parts[1]
	}
	return string(name[0]) + strings.Repeat("*", len(name)-2) + string(name[len(name)-1]) + "@" + parts[1]
}

func extractDigits(s string) string {
	var sb strings.Builder
	for _, r := range s {
		if unicode.IsDigit(r) {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

func isTrivialSequence(digits string) bool {
	return digits == "000000000" || digits == "123456789" || digits == "111111111"
}

func isValidLuhn(number string) bool {
	var sum int
	alternate := false
	for i := len(number) - 1; i >= 0; i-- {
		n, err := strconv.Atoi(string(number[i]))
		if err != nil {
			return false
		}
		if alternate {
			n *= 2
			if n > 9 {
				n = (n % 10) + 1
			}
		}
		sum += n
		alternate = !alternate
	}
	return sum%10 == 0
}

func overlapsWithMatches(start, end int, matches []DetectionMatch) bool {
	for _, m := range matches {
		if (start >= m.StartIndex && start < m.EndIndex) || (end > m.StartIndex && end <= m.EndIndex) {
			return true
		}
	}
	return false
}
