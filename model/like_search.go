package model

import "strings"

// likeLiteralEscaper escapes the LIKE wildcards and the escape character itself,
// so a keyword matches as typed. Pair every pattern with likeEscape: "!" works on
// MySQL, PostgreSQL and SQLite alike, where a backslash would need extra quoting
// in MySQL string literals.
var likeLiteralEscaper = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

// likeEscape follows each "LIKE ?" whose pattern comes from likeContains or likePrefix.
const likeEscape = " ESCAPE '!'"

// likeContains is a LIKE pattern for values that contain keyword literally:
// a "_" or "%" in a search box is a character, not a wildcard.
func likeContains(keyword string) string {
	return "%" + likeLiteralEscaper.Replace(keyword) + "%"
}

// likePrefix is a LIKE pattern for values that start with keyword literally.
func likePrefix(keyword string) string {
	return likeLiteralEscaper.Replace(keyword) + "%"
}
