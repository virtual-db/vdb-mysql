// Package sqlq quotes names and strings for the product's own statements.
package sqlq

import (
	"strings"
)

// Ident quotes an identifier.
func Ident(s string) string { return "`" + strings.ReplaceAll(s, "`", "``") + "`" }

// Quote renders a string literal.
func Quote(s string) string { return quote([]byte(s)) }

// quote renders a string literal with every special character escaped.
func quote(b []byte) string {
	var sb strings.Builder
	sb.WriteByte('\'')
	for _, ch := range b {
		switch ch {
		case '\'':
			sb.WriteString("''")
		case '\\':
			sb.WriteString("\\\\")
		case 0:
			sb.WriteString("\\0")
		case '\n':
			sb.WriteString("\\n")
		case '\r':
			sb.WriteString("\\r")
		case 26:
			sb.WriteString("\\Z")
		default:
			sb.WriteByte(ch)
		}
	}
	sb.WriteByte('\'')
	return sb.String()
}
