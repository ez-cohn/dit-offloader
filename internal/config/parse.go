package config

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

// The settings file has the same format as in the bash version of dit-offloader, so
// existing files keep working. The bash version ran the file as a script; this one only
// reads it. A line can be:
//
//	# a note                              (ignored, as are empty lines)
//	NAME=value   NAME="value"   NAME='value'
//	NAME=("a" "b" 'c' d)                  (a list; may continue over several lines)
//
// and may end with spaces and a # note. In double quotes, \" \\ \$ and \` stand for the
// character itself, and $NAME or ${NAME} is replaced with that environment variable (as
// bash would, e.g. "$HOME/Backups"). Single quotes keep everything as typed. Anything
// that would run a command in bash, such as $(...) or `...`, is refused.

// A ParseError says which line of the settings file is wrong and why.
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string { return fmt.Sprintf("line %d: %s", e.Line, e.Msg) }

// assignment is one NAME=value or NAME=(...) line, before it is checked against the
// known settings.
type assignment struct {
	line   int
	name   string
	values []string
	isList bool
}

var nameRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// parse splits settings-file text into assignments. env looks up environment variables
// for $NAME in double quotes.
func parse(text string, env func(string) string) ([]assignment, error) {
	var out []assignment
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		lineNo := i + 1
		line := strings.TrimSpace(lines[i])
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			return nil, &ParseError{lineNo, fmt.Sprintf("expected NAME=value, found %q", line)}
		}
		name := line[:eq]
		if !nameRE.MatchString(name) {
			return nil, &ParseError{lineNo, fmt.Sprintf("%q is not a setting name", name)}
		}
		rest := line[eq+1:]

		if strings.HasPrefix(rest, "(") {
			// A list. Gather lines until the closing parenthesis.
			body := rest[1:]
			for !listClosed(body) {
				i++
				if i >= len(lines) {
					return nil, &ParseError{lineNo, fmt.Sprintf("the list for %s has no closing )", name)}
				}
				body += "\n" + lines[i]
			}
			words, tail, err := words(body, env, true)
			if err != nil {
				return nil, &ParseError{lineNo, err.Error()}
			}
			if err := checkTail(tail); err != nil {
				return nil, &ParseError{lineNo, err.Error()}
			}
			out = append(out, assignment{lineNo, name, words, true})
			continue
		}

		ws, tail, err := words(rest, env, false)
		if err != nil {
			return nil, &ParseError{lineNo, err.Error()}
		}
		if err := checkTail(tail); err != nil {
			return nil, &ParseError{lineNo, err.Error()}
		}
		if len(ws) > 1 {
			return nil, &ParseError{lineNo, fmt.Sprintf("the value for %s has spaces; put it in quotes", name)}
		}
		value := ""
		if len(ws) == 1 {
			value = ws[0]
		}
		out = append(out, assignment{lineNo, name, []string{value}, false})
	}
	return out, nil
}

// listClosed reports whether a list body contains its closing parenthesis outside quotes.
func listClosed(s string) bool {
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == '\\' && quote == '"' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '\\':
			i++
		case c == '#' && (i == 0 || isSpace(s[i-1])):
			// a note: skip to the end of the line
			for i < len(s) && s[i] != '\n' {
				i++
			}
		case c == ')':
			return true
		}
	}
	return false
}

// words reads shell-style words from s. In a list (inList) it stops at the closing
// parenthesis; otherwise at the first space after a word. It returns the words and what
// is left after them.
func words(s string, env func(string) string, inList bool) ([]string, string, error) {
	var out []string
	i := 0
	for {
		// spaces (and, in a list, line breaks and notes) between words
		for i < len(s) {
			if isSpace(s[i]) || (inList && s[i] == '\n') {
				i++
				continue
			}
			if inList && s[i] == '#' {
				for i < len(s) && s[i] != '\n' {
					i++
				}
				continue
			}
			break
		}
		if i >= len(s) {
			if inList {
				return nil, "", fmt.Errorf("a list has no closing )")
			}
			return out, "", nil
		}
		if inList && s[i] == ')' {
			return out, s[i+1:], nil
		}
		if !inList && s[i] == '#' {
			return out, s[i:], nil
		}
		w, rest, err := word(s[i:], env, inList)
		if err != nil {
			return nil, "", err
		}
		out = append(out, w)
		s, i = rest, 0
	}
}

// word reads one shell word: a run of unquoted, 'single-quoted' and "double-quoted"
// parts with no space between them.
func word(s string, env func(string) string, inList bool) (string, string, error) {
	var b strings.Builder
	i := 0
	for i < len(s) {
		c := s[i]
		switch {
		case isSpace(c) || c == '\n' || (inList && c == ')'):
			return b.String(), s[i:], nil
		case c == '\'':
			end := strings.IndexByte(s[i+1:], '\'')
			if end < 0 {
				return "", "", fmt.Errorf("a ' quote is not closed")
			}
			b.WriteString(s[i+1 : i+1+end])
			i += end + 2
		case c == '"':
			j := i + 1
			closed := false
			for j < len(s) {
				d := s[j]
				if d == '"' {
					closed = true
					break
				}
				if d == '\\' && j+1 < len(s) && strings.IndexByte("\"\\$`", s[j+1]) >= 0 {
					b.WriteByte(s[j+1])
					j += 2
					continue
				}
				if d == '`' {
					return "", "", fmt.Errorf("`...` would run a command; the settings file does not run commands")
				}
				if d == '$' {
					v, n, err := variable(s[j:], env)
					if err != nil {
						return "", "", err
					}
					b.WriteString(v)
					j += n
					continue
				}
				b.WriteByte(d)
				j++
			}
			if !closed {
				return "", "", fmt.Errorf("a \" quote is not closed")
			}
			i = j + 1
		case c == '\\' && i+1 < len(s):
			b.WriteByte(s[i+1])
			i += 2
		case c == '`':
			return "", "", fmt.Errorf("`...` would run a command; the settings file does not run commands")
		case c == '$':
			v, n, err := variable(s[i:], env)
			if err != nil {
				return "", "", err
			}
			b.WriteString(v)
			i += n
		case c == '(' || c == ')' || c == ';' || c == '|' || c == '&' || c == '<' || c == '>':
			return "", "", fmt.Errorf("%q is not allowed outside quotes", string(c))
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String(), "", nil
}

var varRE = regexp.MustCompile(`^\$(?:\{([A-Za-z_][A-Za-z0-9_]*)\}|([A-Za-z_][A-Za-z0-9_]*))`)

// variable expands $NAME or ${NAME} at the start of s, returning the value and how many
// bytes it used.
func variable(s string, env func(string) string) (string, int, error) {
	if strings.HasPrefix(s, "$(") {
		return "", 0, fmt.Errorf("$(...) would run a command; the settings file does not run commands")
	}
	m := varRE.FindStringSubmatch(s)
	if m == nil {
		return "", 0, fmt.Errorf("a $ must be followed by a variable name, like $HOME; for a plain $ write \\$")
	}
	name := m[1] + m[2]
	return env(name), len(m[0]), nil
}

// checkTail allows only spaces and a note after a value.
func checkTail(t string) error {
	t = strings.TrimSpace(t)
	if t == "" || strings.HasPrefix(t, "#") {
		return nil
	}
	return fmt.Errorf("unexpected %q after the value", t)
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' }

// osEnv looks up environment variables for $NAME, with HOME falling back to the user's
// home folder (Windows has no HOME by default).
func osEnv(name string) string {
	if v, ok := os.LookupEnv(name); ok {
		return v
	}
	if name == "HOME" {
		if h, err := os.UserHomeDir(); err == nil {
			return h
		}
	}
	return ""
}
