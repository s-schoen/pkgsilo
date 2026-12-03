// Package rules holds the validation rules for free text, such as names, beyond what validation.Required and
// validation.RuneLength check, for the field rules of the services. It depends on no transport, so that the
// services, the HTTP API and the MCP tools can all use it.
package rules

import (
	"strings"
	"unicode"

	validation "github.com/go-ozzo/ozzo-validation/v4"
)

// Like the length rules, they accept the empty string, which validation.Required rejects.
var (
	// NotBlank rejects text of only whitespace, which looks blank to clients.
	NotBlank = validation.NewStringRuleWithError(
		func(s string) bool { return strings.TrimSpace(s) != "" },
		validation.NewError("validation_not_blank", "cannot be blank"),
	)
	// NoControlCharacters rejects text that contains control characters, such as line breaks or
	// NUL, which PostgreSQL can't store in text.
	NoControlCharacters = validation.NewStringRuleWithError(
		func(s string) bool { return !strings.ContainsFunc(s, unicode.IsControl) },
		validation.NewError("validation_no_control_characters", "must not contain control characters"),
	)
	// NoControlCharactersExceptWhitespace rejects text that contains control characters other than the tab
	// and the line breaks '\n' and '\r', for text that may span lines, such as a description. Like
	// NoControlCharacters, it rejects NUL.
	NoControlCharactersExceptWhitespace = validation.NewStringRuleWithError(
		func(s string) bool { return !strings.ContainsFunc(s, isControlExceptWhitespace) },
		validation.NewError(
			"validation_no_control_characters_except_whitespace",
			"must not contain control characters other than tabs and line breaks",
		),
	)
)

// isControlExceptWhitespace reports whether r is a control character other than '\t', '\n' and '\r'.
func isControlExceptWhitespace(r rune) bool {
	return unicode.IsControl(r) && r != '\t' && r != '\n' && r != '\r'
}
