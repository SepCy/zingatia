package share

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/sepcy/zingatia/internal/clean"
)

type pattern struct {
	find    *regexp.Regexp
	replace func(groups []string) string
}

// The order counts: a token can hold the form of a phone number, and the password of a link ends at the form of an email.
var patterns = []pattern{
	{regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?(?:-----END [A-Z ]*PRIVATE KEY-----|$)`), label("[secret]")},
	{regexp.MustCompile(`(://[^\s/:@]*:)[^\s/@]+@`), func(g []string) string { return g[1] + "[secret]@" }},
	{regexp.MustCompile(`\b(?:glpat|gldt|glrt|glcbt|glptt|glft|glsoat|GOCSPX|fmu1|xapp|xox[a-z])-[\w.-]{6,}`), label("[secret]")},
	{regexp.MustCompile(`\b(?:gh[oprsu]_|github_pat_|npm_|hf_|[rs]k_live_|[rs]k_test_|whsec_|sntry[a-z]_)[\w.=/+-]{6,}`), label("[secret]")},
	{regexp.MustCompile(`\b(?:sk-[\w-]{16,}|AIza[\w-]{20,}|ya29\.[\w-]{10,}|(?:AKIA|ASIA)[0-9A-Z]{16})`), label("[secret]")},
	{regexp.MustCompile(`\beyJ[\w-]{8,}\.[\w-]{4,}(?:\.[\w-]*)?`), label("[secret]")},
	{regexp.MustCompile(`(?i)\b(bearer\s+)[\w.~+/=-]{16,}`), func(g []string) string { return g[1] + "[secret]" }},
	{regexp.MustCompile(`(?i)((?:password|passwd|passphrase|passwort|passcode|pwd|mot de passe|mdp|contraseña)["']?(?:\s*[:=]\s*|\s+is\s+|\s+est\s+)["']?)([^\s"',;&\[\]]+)`),
		func(g []string) string { return g[1] + "[secret]" }},
	{regexp.MustCompile(`(?i)((?:secret|token|signature|api[_-]?key|access[_-]?key|private[_-]?key|authorization)["']?\s*[:=]\s*["']?(?:basic\s+)?)([^\s"',;&\[\]]{4,})`), secretValue},
	{regexp.MustCompile(`[\p{L}\p{N}._%+'-]+@[\p{L}\p{N}-]+(?:\.[\p{L}\p{N}-]+)*\.\p{L}{2,}`), label("[email]")},
	{regexp.MustCompile(`\b[A-Z]{2}\d{2}(?: ?[A-Z0-9]{4}){3,7}(?: ?[A-Z0-9]{1,3})?\b`), label("[account]")},
	{regexp.MustCompile(`\b\d(?:[ -]?\d){12,18}\b`), card},
	{regexp.MustCompile(`(?:\+|\b00)[1-9][\d ().-]{6,17}\d`), phone},
	{regexp.MustCompile(`\b0\d(?:[ .-]\d{2,4}){3,4}\b`), label("[phone]")},
}

// Redact replaces secrets and contact details with a label. It finds known forms only: it cannot know that a
// sentence is confidential. A control character could hide a form, so Redact removes these characters first.
func Redact(s string) string {
	s = clean.Text(s)
	for _, p := range patterns {
		s = p.find.ReplaceAllStringFunc(s, func(match string) string {
			return p.replace(p.find.FindStringSubmatch(match))
		})
	}
	return s
}

func label(text string) func([]string) string {
	return func([]string) string { return text }
}

// "Unexpected token: foo" is an error message and not a secret, so a short value without a digit stays.
func secretValue(g []string) string {
	if len(g[2]) < 16 && !strings.ContainsFunc(g[2], unicode.IsDigit) {
		return g[0]
	}
	return g[1] + "[secret]"
}

// card uses the check digit of card numbers, so most other long numbers stay.
func card(g []string) string {
	sum := 0
	d := digits(g[0])
	for i := range len(d) {
		n := int(d[len(d)-1-i] - '0')
		if i%2 == 1 {
			if n *= 2; n > 9 {
				n -= 9
			}
		}
		sum += n
	}
	if sum%10 != 0 {
		return g[0]
	}
	return "[card]"
}

// "+1200 -4500" is the size of a change and not a phone number.
func phone(g []string) string {
	if strings.Contains(g[0], " -") || len(digits(g[0])) < 9 {
		return g[0]
	}
	return "[phone]"
}

func digits(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}
