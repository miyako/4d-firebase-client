package main

import "regexp"

var redactionPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?-----END [A-Z ]*PRIVATE KEY-----`),
	regexp.MustCompile(`eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]*`),
	regexp.MustCompile(`(?i)([?&](?:auth|access_token)=)[^&\s"']+`),
	regexp.MustCompile(`(?i)(Authorization:\s*Bearer\s+)\S+`),
	regexp.MustCompile(`"(private_key|access_token|id_token|refresh_token|passwordHash|salt)"\s*:\s*"[^"]*"`),
	regexp.MustCompile(`(?i)(https?://)[^/@\s]+@`),
}

func redact(value string) string {
	result := value
	for _, pattern := range redactionPatterns {
		result = pattern.ReplaceAllStringFunc(result, func(match string) string {
			switch pattern {
			case redactionPatterns[0]:
				return "[redacted]"
			case redactionPatterns[1]:
				return "[redacted]"
			case redactionPatterns[2]:
				loc := pattern.FindStringSubmatchIndex(match)
				if loc != nil {
					return match[:loc[3]-loc[0]] + "[redacted]"
				}
				return "[redacted]"
			case redactionPatterns[3]:
				loc := pattern.FindStringSubmatchIndex(match)
				if loc != nil {
					return match[:loc[3]-loc[0]] + "[redacted]"
				}
				return "[redacted]"
			case redactionPatterns[4]:
				loc := pattern.FindStringSubmatchIndex(match)
				if loc != nil {
					return match[:loc[3]-loc[0]] + `:"[redacted]"` + match[loc[1]-loc[0]:]
				}
				return "[redacted]"
			default:
				loc := pattern.FindStringSubmatchIndex(match)
				if loc != nil {
					return match[:loc[3]-loc[0]] + "[redacted]@"
				}
				return "[redacted]"
			}
		})
	}
	return result
}
