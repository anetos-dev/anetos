// SPDX-License-Identifier: Apache-2.0

// Package sqlscan finds the tables a SQL statement, or a fragment of
// one, reads or writes (design D483): the table references of FROM,
// USING and UPDATE clauses (every item of their lists and joins,
// parenthesized ones included), and the tables named after JOIN, INTO,
// INSERT, REPLACE, TRUNCATE, COPY and the statement TABLE. The run-time
// refusal of raw SQL on org-owned tables (package orgs, through package
// db) and the anetos tool's security check use it.
//
// It reads SQL as the database does (its dialect), skipping string
// literals, comments and quoted identifiers' quotes as that database
// does; it doesn't parse the statement, so where it can't tell it errs
// toward naming a table: a column named after a keyword (EXTRACT(DAY
// FROM due)) is taken for one.
package sqlscan

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The dialects SQL is read as.
const (
	SQLite   = "sqlite"
	Postgres = "postgres"
	MySQL    = "mysql"
)

// token is a word (keyword or identifier, quoted or not), a string
// literal (its text, for SQL run from a string: PREPARE, DO) or a
// punctuation mark.
type token struct {
	text   string // an identifier's name without quotes, a string's content
	word   bool   // a word or a quoted identifier
	quoted bool
	str    bool // a string literal
}

// isPunct reports whether t is a punctuation mark.
func (t token) isPunct() bool { return !t.word && !t.str }

// is reports whether t is the unquoted keyword kw.
func (t token) is(kw string) bool { return t.word && !t.quoted && strings.EqualFold(t.text, kw) }

// Tables returns the tables sql names on any of the three databases
// (each reading's, merged), without a schema prefix, each once: for a
// check that doesn't know where the SQL runs. Unquoted names are lower
// case; quoted ones as written.
func Tables(sql string) []string {
	var out []string
	for _, d := range []string{SQLite, Postgres, MySQL} {
		for _, t := range TablesIn(d, sql) {
			if !contains(out, t) {
				out = append(out, t)
			}
		}
	}
	return out
}

// TablesIn returns the tables sql names, read as dialect reads it
// (SQLite, Postgres or MySQL; another is read as all three), in the
// order found, each once.
func TablesIn(dialect, sql string) []string {
	switch dialect {
	case SQLite, Postgres, MySQL:
	default:
		return Tables(sql)
	}
	return tablesIn(dialect, sql, 0)
}

// tablesIn reads sql at a depth of SQL run from strings (PREPARE, DO).
// MySQL is read in its default mode and with ANSI_QUOTES and
// NO_BACKSLASH_ESCAPES, which an app's connection may set: a table read
// either way counts.
func tablesIn(dialect, sql string, depth int) []string {
	s := scanner{dialect: dialect, depth: depth, toks: tokens(sql, dialect)}
	s.scan()
	if dialect == MySQL {
		ansi := scanner{dialect: dialect, depth: depth, toks: tokens(sql, mysqlANSI)}
		ansi.scan()
		for _, t := range ansi.out {
			if !contains(s.out, t) {
				s.out = append(s.out, t)
			}
		}
	}
	return s.out
}

// mysqlANSI is MySQL with ANSI_QUOTES and NO_BACKSLASH_ESCAPES.
const mysqlANSI = "mysql-ansi"

func contains(list []string, s string) bool { return slices.Contains(list, s) }

type scanner struct {
	dialect string
	depth   int
	toks    []token
	out     []string
}

// sub adds the tables of SQL in a string (PREPARE … FROM '…', DO $$…$$).
func (s *scanner) sub(sql string) {
	if s.depth >= 4 {
		return
	}
	for _, t := range tablesIn(s.dialect, sql, s.depth+1) {
		if !contains(s.out, t) {
			s.out = append(s.out, t)
		}
	}
}

// nextString returns the first string literal from j on, within n
// tokens, "" and false if none.
func (s *scanner) nextString(j, n int) (string, bool) {
	for k := j; k < len(s.toks) && k < j+n; k++ {
		if s.toks[k].str {
			return s.toks[k].text, true
		}
	}
	return "", false
}

// xmlFuncs are Postgres functions reading a table or a query given as a
// string.
var xmlFuncs = map[string]bool{"table_to_xml": true, "table_to_xmlschema": true, "table_to_xml_and_xmlschema": true,
	"query_to_xml": true, "query_to_xmlschema": true, "query_to_xml_and_xmlschema": true, "cursor_to_xml": true,
	"dblink": true, "dblink_exec": true, "dblink_open": true, "dblink_send_query": true}

func (s *scanner) add(t token) {
	name := t.text
	if !t.quoted {
		name = strings.ToLower(name)
	}
	if name != "" && !contains(s.out, name) {
		s.out = append(s.out, name)
	}
}

func (s *scanner) word(i int) bool { return i < len(s.toks) && s.toks[i].word }

func (s *scanner) punct(i int, p string) bool {
	return i < len(s.toks) && s.toks[i].isPunct() && s.toks[i].text == p
}

// scan looks at every token: a keyword that starts a clause or names a
// table is followed. Subqueries are reached by the same loop.
func (s *scanner) scan() {
	for i, t := range s.toks {
		if !t.word || t.quoted {
			continue
		}
		switch strings.ToUpper(t.text) {
		case "FROM":
			s.clause(i+1, false)
		case "USING":
			// Also JOIN … USING (columns), read as table references: a
			// column named like an owned table is refused.
			s.clause(i+1, false)
		case "UPDATE":
			if i > 0 && (s.toks[i-1].is("KEY") || s.toks[i-1].is("DO") || s.toks[i-1].is("FOR")) {
				continue // ON DUPLICATE KEY UPDATE, DO UPDATE, FOR UPDATE
			}
			s.clause(s.skip(i+1, "LOW_PRIORITY", "IGNORE", "ONLY", "OR", "ROLLBACK", "ABORT", "REPLACE", "FAIL"), false)
		case "JOIN", "STRAIGHT_JOIN":
			s.name(s.skip(i+1, "LATERAL", "ONLY"), true)
		case "INTO":
			s.name(s.skip(i+1, "TABLE", "ONLY"), false)
		case "INSERT", "REPLACE":
			// MySQL's INTO is optional: INSERT t (…) VALUES …
			j := s.skip(i+1, "LOW_PRIORITY", "HIGH_PRIORITY", "DELAYED", "IGNORE", "OR", "REPLACE", "ROLLBACK", "ABORT", "FAIL")
			if !s.word(j) || s.toks[j].is("INTO") || s.toks[j].is("SELECT") || s.toks[j].is("VALUES") || s.toks[j].is("SET") {
				continue // INTO's own case, or a REPLACE(…) function
			}
			if s.punct(j+1, "(") || s.word(j+1) || s.punct(j+1, ".") {
				s.name(j, false)
			}
		case "TRUNCATE":
			s.clause(s.skip(i+1, "TABLE"), false) // TRUNCATE a, ONLY (b)
		case "COPY", "HANDLER":
			s.name(i+1, false)
		case "PREPARE", "DO", "EXECUTE":
			// SQL in a string: PREPARE s FROM '…', DO $$…$$, EXECUTE '…'.
			if sql, ok := s.nextString(i+1, 4); ok {
				s.sub(sql)
			}
		case "TABLE":
			// The statement TABLE t (SELECT * FROM t), not DDL's.
			if i > 0 {
				switch strings.ToUpper(s.toks[i-1].text) {
				case "CREATE", "ALTER", "DROP", "TRUNCATE", "TEMPORARY", "TEMP", "UNLOGGED", "GLOBAL", "LOCAL", "RENAME",
					"LOCK", "INTO", "IF", "EXISTS", "NOT", "ON", "ANALYZE", "OPTIMIZE", "CHECK", "REPAIR", "CHECKSUM", "FLUSH":
					continue
				}
			}
			if j := s.skip(i+1, "ONLY"); s.punct(j, "(") {
				s.clause(j+1, true)
			} else {
				s.name(j, false)
			}
		default:
			// table_to_xml('tasks', …), query_to_xml('SELECT …', …).
			if xmlFuncs[strings.ToLower(t.text)] && s.punct(i+1, "(") {
				for k := i + 2; k < s.close(i+1); k++ {
					if !s.toks[k].str {
						continue
					}
					if txt := strings.TrimSpace(s.toks[k].text); identLike(txt) {
						s.add(token{text: txt[strings.LastIndexByte(txt, '.')+1:], word: true})
					} else {
						s.sub(txt)
					}
				}
			}
		}
	}
}

// identLike reports whether a string is a table's name (schema.table).
func identLike(txt string) bool {
	if txt == "" {
		return false
	}
	for i := 0; i < len(txt); i++ {
		c := txt[i]
		if !isWordByte(c) && c != '.' && c != '"' && c < 0x80 {
			return false
		}
	}
	return true
}

// skip returns the index after the words in kws starting at j.
func (s *scanner) skip(j int, kws ...string) int {
	for j < len(s.toks) && slices.ContainsFunc(kws, s.toks[j].is) {
		j++
	}
	return j
}

// name reads a table's name at j (schema.table: its last part) and adds
// it; a keyword, a parenthesis, or with calls a function's name
// (followed by "(") isn't one: after INTO, "(" starts the columns. It returns the index after the name.
func (s *scanner) name(j int, calls bool) int {
	if !s.word(j) || !s.toks[j].quoted && reserved(s.toks[j].text) {
		return j
	}
	t := s.toks[j]
	j++
	for s.punct(j, ".") && s.word(j+1) {
		t = s.toks[j+1]
		j += 2
	}
	if calls && s.punct(j, "(") {
		return j // a function: json_each(…), generate_series(…)
	}
	s.add(t)
	return j
}

// clause reads the table references of a FROM, USING or UPDATE clause
// starting at j, to its end at the same depth (a keyword ending it, or a
// closing parenthesis), or with paren the references inside one: an item
// at the start, after each comma and after each join. A parenthesis
// holding a subquery is left to the main loop; one holding table
// references is read as a clause of its own.
func (s *scanner) clause(j int, paren bool) int {
	item := true
	for j < len(s.toks) {
		t := s.toks[j]
		switch {
		case t.isPunct() && t.text == "(":
			if item && !s.subquery(j+1) {
				j = s.clause(j+1, true)
				item = false
				continue
			}
			j = s.close(j)
			item = false
			continue
		case t.isPunct() && t.text == ")":
			if paren {
				return j + 1
			}
			return j
		case t.isPunct() && t.text == ",":
			item = true
		case t.isPunct() && t.text == ";":
			return j
		case t.word && !t.quoted && ends(t.text) && (!t.is("FOR") || s.lockClause(j+1)):
			if !paren {
				return j
			}
		case t.word && !t.quoted && joins(t.text) && (j == 0 || !s.toks[j-1].is("FOR")): // not USE INDEX FOR JOIN
			item = true
			j = s.skip(j+1, "LATERAL", "ONLY")
			continue
		case item && t.word:
			if !t.quoted && reserved(t.text) {
				break
			}
			j = s.name(j, true)
			if s.punct(j, "(") {
				j = s.close(j) // a function's arguments
			}
			item = false
			continue
		}
		j++
	}
	return j
}

// lockClause reports whether FOR at j-1 starts a locking clause (FOR
// UPDATE, SHARE, NO KEY UPDATE, KEY SHARE), not an index hint's FOR JOIN
// or FOR SYSTEM_TIME.
func (s *scanner) lockClause(j int) bool {
	return j < len(s.toks) && (s.toks[j].is("UPDATE") || s.toks[j].is("SHARE") || s.toks[j].is("NO") || s.toks[j].is("KEY"))
}

// subquery reports whether the parenthesis before j holds a query.
func (s *scanner) subquery(j int) bool {
	for s.punct(j, "(") {
		j++
	}
	if !s.word(j) || s.toks[j].quoted {
		return false
	}
	switch strings.ToUpper(s.toks[j].text) {
	case "SELECT", "WITH", "VALUES", "TABLE":
		return true
	}
	return false
}

// close returns the index after the parenthesis matching the one at j.
func (s *scanner) close(j int) int {
	depth := 0
	for ; j < len(s.toks); j++ {
		if !s.toks[j].isPunct() {
			continue
		}
		switch s.toks[j].text {
		case "(":
			depth++
		case ")":
			depth--
			if depth == 0 {
				return j + 1
			}
		}
	}
	return j
}

// ends reports whether a word ends a FROM, USING or UPDATE clause.
func ends(w string) bool {
	switch strings.ToUpper(w) {
	case "WHERE", "GROUP", "ORDER", "HAVING", "LIMIT", "OFFSET", "UNION", "INTERSECT", "EXCEPT", "SET", "RETURNING",
		"WINDOW", "FOR", "LOCK", "FETCH", "INTO", "VALUES", "SELECT", "QUALIFY", "PROCEDURE":
		return true
	}
	return false
}

// joins reports whether a word joins a table in a FROM clause.
func joins(w string) bool {
	switch strings.ToUpper(w) {
	case "JOIN", "STRAIGHT_JOIN":
		return true
	}
	return false
}

// reserved reports whether an unquoted word can't be a table's name
// where one is expected.
func reserved(w string) bool {
	switch strings.ToUpper(w) {
	case "SELECT", "WHERE", "GROUP", "ORDER", "HAVING", "LIMIT", "OFFSET", "UNION", "INTERSECT", "EXCEPT", "ON", "SET",
		"RETURNING", "WINDOW", "JOIN", "INNER", "LEFT", "RIGHT", "FULL", "OUTER", "CROSS", "NATURAL", "VALUES", "DEFAULT",
		"FOR", "LOCK", "WITH", "AS", "USING", "AND", "OR", "NOT", "NULL", "EXISTS", "CASE", "WHEN", "THEN", "ELSE", "END",
		"FETCH", "STRAIGHT_JOIN", "PARTITION", "TABLESAMPLE", "IN", "IS", "LIKE", "BETWEEN", "OVER", "INTO", "FROM",
		"USE", "FORCE", "IGNORE", "INDEX", "KEY", "INDEXED", "BY", "LATERAL", "ONLY":
		return true
	}
	return false
}

// tokens splits sql into words, strings and punctuation as dialect
// reads it, dropping numbers, comments and placeholders.
func tokens(sql, dialect string) []token {
	var out []token
	ansi := dialect == mysqlANSI
	mysql, pg, sqlite := dialect == MySQL || ansi, dialect == Postgres, dialect == SQLite
	for i := 0; i < len(sql); {
		c := sql[i]
		switch {
		case c == '-' && i+1 < len(sql) && sql[i+1] == '-' && (!mysql || i+2 >= len(sql) || sql[i+2] <= ' '):
			// MySQL: a comment only with a space or control character after.
			for i < len(sql) && sql[i] != '\n' {
				i++
			}
		case mysql && c == '#':
			for i < len(sql) && sql[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < len(sql) && sql[i+1] == '*':
			if mysql && i+2 < len(sql) && (sql[i+2] == '!' || sql[i+2] == 'M' && i+3 < len(sql) && sql[i+3] == '!') {
				// MySQL runs what /*! … */ holds (after an optional version).
				j := i + 3
				if sql[i+2] == 'M' {
					j++
				}
				for j < len(sql) && sql[j] >= '0' && sql[j] <= '9' {
					j++
				}
				end := strings.Index(sql[j:], "*/")
				inner := sql[j:]
				if end >= 0 {
					inner = sql[j : j+end]
				}
				out = append(out, tokens(inner, dialect)...)
				if end < 0 {
					return out
				}
				i = j + end + 2
				continue
			}
			i = commentEnd(sql, i, pg) // Postgres's comments nest
		case c == '\'':
			// Backslashes escape in MySQL's strings (but with
			// NO_BACKSLASH_ESCAPES), and in Postgres's E'…'.
			back := mysql && !ansi || pg && i > 0 && (sql[i-1] == 'E' || sql[i-1] == 'e') && (i < 2 || !isWordByte(sql[i-2]))
			end := skipQuoted(sql, i, '\'', back)
			out = append(out, token{text: unquote(sql[i:end], '\'', back), str: true})
			i = end
		case mysql && !ansi && c == '"':
			end := skipQuoted(sql, i, '"', true) // a string in MySQL
			out = append(out, token{text: unquote(sql[i:end], '"', true), str: true})
			i = end
		case pg && c == '$' && dollarTag(sql, i) != "":
			tag := dollarTag(sql, i)
			end := strings.Index(sql[i+len(tag):], tag)
			if end < 0 {
				return out
			}
			out = append(out, token{text: sql[i+len(tag) : i+len(tag)+end], str: true})
			i += len(tag) + end + len(tag)
		case c == '"' || c == '`':
			end := skipQuoted(sql, i, c, false)
			name := sql[i+1 : max(i+1, end-1)]
			name = strings.ReplaceAll(name, string([]byte{c, c}), string(c))
			if pg && c == '"' && len(out) >= 2 && out[len(out)-1].text == "&" && out[len(out)-2].is("U") && i > 0 && sql[i-1] == '&' {
				// U&"t\0061sks": a name written with Unicode escapes.
				out = out[:len(out)-2]
				esc, rest := byte('\\'), sql[end:]
				if m := uescape(rest); m != 0 {
					esc = m
				}
				name = unicodeEscapes(name, esc)
			}
			out = append(out, token{text: name, word: true, quoted: true})
			i = end
		case sqlite && c == '[':
			end := strings.IndexByte(sql[i:], ']')
			if end < 0 {
				return out
			}
			out = append(out, token{text: sql[i+1 : i+end], word: true, quoted: true})
			i += end + 1
		case isWordStart(sql, i):
			j := i
			for j < len(sql) {
				r, n := utf8.DecodeRuneInString(sql[j:])
				if r != '_' && r != '$' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
					break
				}
				j += n
			}
			out = append(out, token{text: sql[i:j], word: true})
			i = j
		case c >= '0' && c <= '9':
			j := i
			for j < len(sql) && (sql[j] == '.' || sql[j] == '$' || isWordByte(sql[j])) {
				j++
			}
			if mysql && digitName(sql[i:j]) {
				out = append(out, token{text: sql[i:j], word: true}) // MySQL's 2fa_codes
			}
			i = j
		case c == '?' || c == '@':
			i++
			for i < len(sql) && isWordByte(sql[i]) {
				i++
			}
		case c == ':':
			// :name (a placeholder) or ::type (a cast, whose type is read
			// as a word).
			if i+1 < len(sql) && sql[i+1] == ':' {
				i += 2
				continue
			}
			i++
			for i < len(sql) && isWordByte(sql[i]) {
				i++
			}
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v':
			i++
		default:
			out = append(out, token{text: string(c)})
			i++
		}
	}
	return out
}

// commentEnd returns the index after the /* … */ comment at sql[i],
// counting nested ones when nested (Postgres).
func commentEnd(sql string, i int, nested bool) int {
	depth := 0
	for j := i; j+1 < len(sql); j++ {
		switch {
		case sql[j] == '/' && sql[j+1] == '*':
			if depth == 0 || nested {
				depth++
			}
			j++
		case sql[j] == '*' && sql[j+1] == '/':
			depth--
			j++
			if depth == 0 {
				return j + 1
			}
		}
	}
	return len(sql)
}

// unquote returns a quoted string's content.
func unquote(q string, quote byte, backslash bool) string {
	if len(q) < 2 {
		return ""
	}
	body := q[1 : len(q)-1]
	if q[len(q)-1] != quote {
		body = q[1:]
	}
	body = strings.ReplaceAll(body, string([]byte{quote, quote}), string(quote))
	if backslash && strings.Contains(body, "\\") {
		var b strings.Builder
		for i := 0; i < len(body); i++ {
			if body[i] == '\\' && i+1 < len(body) {
				i++
			}
			b.WriteByte(body[i])
		}
		body = b.String()
	}
	return body
}

// uescape returns the escape character a UESCAPE 'c' after a U&"…"
// name sets, 0 if none.
func uescape(rest string) byte {
	rest = strings.TrimLeft(rest, " \t\r\n")
	if len(rest) < 10 || !strings.EqualFold(rest[:7], "UESCAPE") {
		return 0
	}
	rest = strings.TrimLeft(rest[7:], " \t\r\n")
	if len(rest) >= 3 && rest[0] == '\'' && rest[2] == '\'' {
		return rest[1]
	}
	return 0
}

// unicodeEscapes decodes a U&"…" name's \XXXX and \+XXXXXX escapes.
func unicodeEscapes(name string, esc byte) string {
	var b strings.Builder
	for i := 0; i < len(name); i++ {
		if name[i] != esc || i+1 >= len(name) {
			b.WriteByte(name[i])
			continue
		}
		if name[i+1] == esc {
			b.WriteByte(esc)
			i++
			continue
		}
		n, at := 4, i+1
		if name[i+1] == '+' {
			n, at = 6, i+2
		}
		if at+n > len(name) {
			b.WriteByte(name[i])
			continue
		}
		var r rune
		ok := true
		for _, h := range name[at : at+n] {
			switch {
			case h >= '0' && h <= '9':
				r = r*16 + h - '0'
			case h >= 'a' && h <= 'f':
				r = r*16 + h - 'a' + 10
			case h >= 'A' && h <= 'F':
				r = r*16 + h - 'A' + 10
			default:
				ok = false
			}
		}
		if !ok {
			b.WriteByte(name[i])
			continue
		}
		b.WriteRune(r)
		i = at + n - 1
	}
	return b.String()
}

// digitName reports whether a word starting with a digit is a name to
// MySQL (2fa_codes), not a number (12, 1.5e3, 0x1F, 0b101).
func digitName(w string) bool {
	if len(w) > 1 && w[0] == '0' && (w[1] == 'x' || w[1] == 'X' || w[1] == 'b' || w[1] == 'B') {
		return false
	}
	letters := false
	for i := 0; i < len(w); i++ {
		c := w[i]
		switch {
		case c == '.':
			return false
		case c >= '0' && c <= '9':
		case (c == 'e' || c == 'E') && i > 0 && i+1 < len(w) && w[i+1] >= '0' && w[i+1] <= '9' && !letters:
			// an exponent, if only digits follow
			rest := w[i+1:]
			if strings.Trim(rest, "0123456789") == "" {
				return false
			}
			letters = true
		default:
			letters = true
		}
	}
	return letters
}

func isWordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// isWordStart reports whether a word (an identifier or keyword) starts
// at sql[i].
func isWordStart(sql string, i int) bool {
	r, _ := utf8.DecodeRuneInString(sql[i:])
	return r == '_' || unicode.IsLetter(r)
}

// skipQuoted returns the index after the quoted text starting at
// sql[i], whose quote is doubled inside it (and, with backslash, may be
// escaped with a backslash).
func skipQuoted(sql string, i int, q byte, backslash bool) int {
	for j := i + 1; j < len(sql); j++ {
		switch sql[j] {
		case '\\':
			if backslash {
				j++
			}
		case q:
			if j+1 < len(sql) && sql[j+1] == q {
				j++
				continue
			}
			return j + 1
		}
	}
	return len(sql)
}

// dollarTag returns Postgres's dollar quote starting at sql[i] ($$ or
// $tag$), "" if none.
func dollarTag(sql string, i int) string {
	if i > 0 && (isWordByte(sql[i-1]) || sql[i-1] == '$') {
		return "" // part of a name (a$b), not a quote
	}
	for j := i + 1; j < len(sql); j++ {
		c := sql[j]
		switch {
		case c == '$':
			return sql[i : j+1]
		case c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80 || j > i+1 && c >= '0' && c <= '9':
		default:
			return ""
		}
	}
	return ""
}
