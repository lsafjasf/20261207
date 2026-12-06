package memoryexport

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
)

var (
	emailPattern       = regexp.MustCompile(`(?i)[A-Z0-9._%+\-]+@[A-Z0-9.\-]+\.[A-Z]{2,}`)
	bearerPattern      = regexp.MustCompile(`(?i)bearer\s+[A-Z0-9._~+/=\-]{8,}`)
	apiKeyPattern      = regexp.MustCompile(`(?i)\bsk-[A-Z0-9_\-]{8,}`)
	awsKeyPattern      = regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`)
	cardPattern        = regexp.MustCompile(`\b(?:4[0-9]{12}(?:[0-9]{3})?|5[1-5][0-9]{14}|6[2-9][0-9]{13})\b`)
	phonePattern       = regexp.MustCompile(`(?i)(?:\+?[0-9]{1,3}[\s.\-]?)?(?:\(?[0-9]{2,4}\)?[\s.\-]?)[0-9]{3,4}[\s.\-]?[0-9]{2,4}`)
	secretValuePattern = regexp.MustCompile(`(?i)(password|passwd|secret|token|api[_\-]?key|cookie|authorization)\s*[:=]\s*["']?([^\s"',;]{4,})`)
)

var sensitiveKeys = map[string]struct{}{
	"password": {}, "passwd": {}, "secret": {}, "token": {}, "access_token": {},
	"refresh_token": {}, "api_key": {}, "apikey": {}, "authorization": {}, "cookie": {},
	"private_key": {}, "client_secret": {}, "credential": {}, "credentials": {},
}

func redactText(value string) string {
	value = secretValuePattern.ReplaceAllString(value, "$1=[REDACTED:secret]")
	value = emailPattern.ReplaceAllString(value, "[REDACTED:email]")
	value = bearerPattern.ReplaceAllString(value, "Bearer [REDACTED:token]")
	value = apiKeyPattern.ReplaceAllString(value, "[REDACTED:api-key]")
	value = awsKeyPattern.ReplaceAllString(value, "[REDACTED:aws-key]")
	value = cardPattern.ReplaceAllString(value, "[REDACTED:card]")
	value = phonePattern.ReplaceAllString(value, "[REDACTED:phone]")
	return value
}

func isSensitiveKey(key string) bool {
	normalized := strings.ToLower(strings.TrimSpace(key))
	if _, ok := sensitiveKeys[normalized]; ok {
		return true
	}
	return strings.Contains(normalized, "password") ||
		strings.Contains(normalized, "secret") ||
		strings.Contains(normalized, "token") ||
		strings.Contains(normalized, "credential")
}

func redactValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		redacted := make(map[string]any, len(typed))
		for key, item := range typed {
			if isSensitiveKey(key) {
				redacted[key] = "[REDACTED]"
				continue
			}
			redacted[key] = redactValue(item)
		}
		return redacted
	case []any:
		redacted := make([]any, len(typed))
		for i, item := range typed {
			redacted[i] = redactValue(item)
		}
		return redacted
	case string:
		return redactText(typed)
	default:
		return value
	}
}

func redactMap(value map[string]any) map[string]any {
	if value == nil {
		return nil
	}
	// Normalize all nested Go map/slice types through JSON first so that
	// map[string]string and typed slices cannot bypass key-based redaction.
	payload, err := json.Marshal(value)
	if err != nil {
		return map[string]any{"error": "[REDACTED:unavailable]"}
	}
	var normalized map[string]any
	if err := json.Unmarshal(payload, &normalized); err != nil {
		return map[string]any{"error": "[REDACTED:unavailable]"}
	}
	redacted, _ := redactValue(normalized).(map[string]any)
	return redacted
}

func redactedPreview(value map[string]any, maxBytes int) string {
	payload, err := json.Marshal(redactMap(value))
	if err != nil {
		return "[REDACTED:unavailable]"
	}
	text := redactText(string(payload))
	if maxBytes <= 0 {
		maxBytes = 512
	}
	if len(text) <= maxBytes {
		return text
	}
	return text[:maxBytes] + "...[truncated]"
}

func stableJSON(value any) ([]byte, error) {
	normalized, err := normalizeJSON(value)
	if err != nil {
		return nil, err
	}
	return json.Marshal(normalized)
}

func normalizeJSON(value any) (any, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var normalized any
	if err := json.Unmarshal(raw, &normalized); err != nil {
		return nil, err
	}
	return normalized, nil
}

func digestBytes(value []byte) string {
	sum := sha256.Sum256(value)
	return hex.EncodeToString(sum[:])
}

func digestValue(value any) string {
	payload, err := stableJSON(value)
	if err != nil {
		return ""
	}
	return digestBytes(payload)
}

func sortedStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	result := append([]string(nil), values...)
	sort.Strings(result)
	out := result[:0]
	for _, value := range result {
		if value != "" && (len(out) == 0 || out[len(out)-1] != value) {
			out = append(out, value)
		}
	}
	return out
}

func containsPurpose(purposes []string, purpose string) bool {
	for _, candidate := range purposes {
		if candidate == purpose {
			return true
		}
	}
	return false
}
