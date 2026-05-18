package yaml

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
)

type Node interface{}

type Map map[string]Node
type List []Node

type Parser struct {
	scanner *bufio.Scanner
	tokens  []token
	pos     int
}

type tokenType int

const (
	tokenKey tokenType = iota
	tokenValue
	tokenListEntry
	tokenDocStart
	tokenDocEnd
	tokenEOF
)

type token struct {
	typ     tokenType
	content string
	indent  int
	line    int
}

func Unmarshal(data []byte) (Node, error) {
	p := NewParser(strings.NewReader(string(data)))
	return p.Parse()
}

func UnmarshalMulti(data []byte) ([]Node, error) {
	var docs []Node
	content := string(data)
	parts := strings.Split(content, "\n---\n")
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.HasPrefix(part, "---") {
			part = strings.TrimPrefix(part, "---")
			part = strings.TrimSpace(part)
		}
		if strings.HasSuffix(part, "---") {
			part = strings.TrimSuffix(part, "---")
			part = strings.TrimSpace(part)
		}
		if part == "" {
			continue
		}
		node, err := Unmarshal([]byte(part))
		if err != nil {
			return nil, err
		}
		if node != nil {
			docs = append(docs, node)
		}
	}
	return docs, nil
}

func NewParser(r io.Reader) *Parser {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)
	return &Parser{scanner: scanner}
}

func (p *Parser) Parse() (Node, error) {
	if err := p.tokenize(); err != nil {
		return nil, err
	}
	if len(p.tokens) == 0 {
		return nil, nil
	}
	return p.parseNode(0)
}

func (p *Parser) tokenize() error {
	lineNum := 0
	var multiLineBuffer strings.Builder
	var multiLineIndent int
	var inMultiLine bool
	var multiLineType string

	for p.scanner.Scan() {
		lineNum++
		line := p.scanner.Text()

		if inMultiLine {
			currentIndent := countIndent(line)
			if currentIndent > multiLineIndent && strings.TrimSpace(line) != "" {
				content := line[multiLineIndent:]
				if multiLineType == "|" {
					multiLineBuffer.WriteString(content + "\n")
				} else {
					if multiLineBuffer.Len() > 0 {
						multiLineBuffer.WriteString(" ")
					}
					multiLineBuffer.WriteString(strings.TrimSpace(content))
				}
				continue
			} else {
				value := strings.TrimSpace(multiLineBuffer.String())
				p.tokens = append(p.tokens, token{typ: tokenValue, content: value, indent: multiLineIndent, line: lineNum})
				inMultiLine = false
				multiLineBuffer.Reset()
			}
		}

		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if trimmed == "---" {
			continue
		}
		if trimmed == "..." {
			p.tokens = append(p.tokens, token{typ: tokenDocEnd, line: lineNum})
			continue
		}

		indent := countIndent(line)
		content := line[indent:]

		if strings.HasPrefix(content, "- ") || content == "-" {
			if content == "-" {
				p.tokens = append(p.tokens, token{typ: tokenListEntry, content: "", indent: indent, line: lineNum})
			} else {
				entryContent := content[2:]
				if strings.Contains(entryContent, ": ") {
					p.tokens = append(p.tokens, token{typ: tokenListEntry, content: "", indent: indent, line: lineNum})
					kv := strings.SplitN(entryContent, ":", 2)
					key := strings.TrimSpace(kv[0])
					value := strings.TrimSpace(kv[1])
					p.tokens = append(p.tokens, token{typ: tokenKey, content: key, indent: indent + 2, line: lineNum})
					if value != "" {
						if strings.HasSuffix(value, "|") || strings.HasSuffix(value, ">") {
							inMultiLine = true
							multiLineIndent = indent + 4
							multiLineType = value[len(value)-1:]
						} else {
							p.tokens = append(p.tokens, token{typ: tokenValue, content: stripQuotes(value), indent: indent + 2, line: lineNum})
						}
					}
				} else {
					p.tokens = append(p.tokens, token{typ: tokenListEntry, content: stripQuotes(entryContent), indent: indent, line: lineNum})
				}
			}
		} else if strings.Contains(content, ":") {
			kv := strings.SplitN(content, ":", 2)
			key := strings.TrimSpace(kv[0])
			value := strings.TrimSpace(kv[1])
			p.tokens = append(p.tokens, token{typ: tokenKey, content: key, indent: indent, line: lineNum})
			if value != "" {
				if strings.HasSuffix(value, "|") || strings.HasSuffix(value, ">") {
					inMultiLine = true
					multiLineIndent = indent + 2
					multiLineType = value[len(value)-1:]
				} else {
					p.tokens = append(p.tokens, token{typ: tokenValue, content: stripQuotes(value), indent: indent + 2, line: lineNum})
				}
			}
		} else {
			p.tokens = append(p.tokens, token{typ: tokenValue, content: stripQuotes(content), indent: indent, line: lineNum})
		}
	}

	if inMultiLine {
		value := strings.TrimSpace(multiLineBuffer.String())
		p.tokens = append(p.tokens, token{typ: tokenValue, content: value, indent: multiLineIndent, line: lineNum})
	}

	p.tokens = append(p.tokens, token{typ: tokenEOF, line: lineNum})
	return p.scanner.Err()
}

func countIndent(line string) int {
	count := 0
	for _, r := range line {
		if r == ' ' {
			count++
		} else {
			break
		}
	}
	return count
}

func stripQuotes(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

func (p *Parser) parseNode(indent int) (Node, error) {
	if p.pos >= len(p.tokens) {
		return nil, nil
	}

	tok := p.tokens[p.pos]
	if tok.typ == tokenEOF || tok.typ == tokenDocEnd {
		return nil, nil
	}

	if tok.typ == tokenListEntry {
		return p.parseList(indent)
	}

	if tok.typ == tokenKey {
		return p.parseMap(indent)
	}

	if tok.typ == tokenValue {
		p.pos++
		return parseScalar(tok.content), nil
	}

	return nil, fmt.Errorf("unexpected token at line %d: %v", tok.line, tok)
}

func (p *Parser) parseMap(indent int) (Node, error) {
	m := make(Map)
	for p.pos < len(p.tokens) {
		tok := p.tokens[p.pos]
		if tok.typ == tokenEOF || tok.typ == tokenDocEnd {
			break
		}
		if tok.typ != tokenKey || tok.indent < indent {
			break
		}
		if tok.indent > indent {
			break
		}
		p.pos++
		key := tok.content
		var value Node
		if p.pos < len(p.tokens) {
			nextTok := p.tokens[p.pos]
			if nextTok.typ == tokenValue && nextTok.indent > tok.indent {
				p.pos++
				value = parseScalar(nextTok.content)
			} else if nextTok.typ == tokenKey && nextTok.indent > tok.indent {
				var err error
				value, err = p.parseMap(nextTok.indent)
				if err != nil {
					return nil, err
				}
			} else if nextTok.typ == tokenListEntry && nextTok.indent > tok.indent {
				var err error
				value, err = p.parseList(nextTok.indent)
				if err != nil {
					return nil, err
				}
			} else {
				value = nil
			}
		}
		m[key] = value
	}
	return m, nil
}

func (p *Parser) parseList(indent int) (Node, error) {
	var list List
	for p.pos < len(p.tokens) {
		tok := p.tokens[p.pos]
		if tok.typ == tokenEOF || tok.typ == tokenDocEnd {
			break
		}
		if tok.typ != tokenListEntry || tok.indent < indent {
			break
		}
		if tok.indent > indent {
			break
		}
		p.pos++
		if tok.content != "" {
			list = append(list, parseScalar(tok.content))
		} else {
			if p.pos < len(p.tokens) {
				nextTok := p.tokens[p.pos]
				if nextTok.typ == tokenKey && nextTok.indent > tok.indent {
					node, err := p.parseMap(nextTok.indent)
					if err != nil {
						return nil, err
					}
					list = append(list, node)
				} else if nextTok.typ == tokenListEntry && nextTok.indent > tok.indent {
					node, err := p.parseList(nextTok.indent)
					if err != nil {
						return nil, err
					}
					list = append(list, node)
				}
			}
		}
	}
	return list, nil
}

func parseScalar(s string) Node {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	if s == "true" || s == "false" {
		return s == "true"
	}
	if s == "null" || s == "~" {
		return nil
	}
	if i, err := strconv.Atoi(s); err == nil {
		return i
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		if strings.Contains(s, ".") || strings.Contains(s, "e") || strings.Contains(s, "E") {
			return f
		}
	}
	return s
}

func (m Map) GetString(key string) (string, bool) {
	v, ok := m[key]
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

func (m Map) GetInt(key string) (int, bool) {
	v, ok := m[key]
	if !ok {
		return 0, false
	}
	i, ok := v.(int)
	return i, ok
}

func (m Map) GetMap(key string) (Map, bool) {
	v, ok := m[key]
	if !ok {
		return nil, false
	}
	mv, ok := v.(Map)
	return mv, ok
}

func (m Map) GetList(key string) (List, bool) {
	v, ok := m[key]
	if !ok {
		return nil, false
	}
	lv, ok := v.(List)
	return lv, ok
}

func (m Map) GetBool(key string) (bool, bool) {
	v, ok := m[key]
	if !ok {
		return false, false
	}
	b, ok := v.(bool)
	return b, ok
}

func (m Map) Get(key string) (Node, bool) {
	v, ok := m[key]
	return v, ok
}

func Marshal(node Node) string {
	return marshal(node, 0)
}

func marshal(node Node, indent int) string {
	switch n := node.(type) {
	case Map:
		return marshalMap(n, indent)
	case List:
		return marshalList(n, indent)
	case string:
		if strings.Contains(n, "\n") {
			return " |\n" + indentString(n, indent+2)
		}
		if needsQuotes(n) {
			return fmt.Sprintf(" %q", n)
		}
		return " " + n
	case int:
		return fmt.Sprintf(" %d", n)
	case float64:
		return fmt.Sprintf(" %g", n)
	case bool:
		return fmt.Sprintf(" %t", n)
	case nil:
		return ""
	default:
		return fmt.Sprintf(" %v", n)
	}
}

func marshalMap(m Map, indent int) string {
	var sb strings.Builder
	if indent > 0 {
		sb.WriteString("\n")
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	for i, k := range keys {
		v := m[k]
		sb.WriteString(strings.Repeat(" ", indent))
		sb.WriteString(k)
		sb.WriteString(":")
		switch val := v.(type) {
		case Map:
			if len(val) == 0 {
				sb.WriteString(" {}\n")
			} else {
				sb.WriteString(marshalMap(val, indent+2))
			}
		case List:
			if len(val) == 0 {
				sb.WriteString(" []\n")
			} else {
				sb.WriteString(marshalList(val, indent+2))
			}
		default:
			sb.WriteString(marshal(v, indent+2))
			sb.WriteString("\n")
		}
		if i == len(keys)-1 && indent > 0 {
		}
	}
	return sb.String()
}

func marshalList(l List, indent int) string {
	var sb strings.Builder
	if indent > 0 {
		sb.WriteString("\n")
	}
	for _, item := range l {
		sb.WriteString(strings.Repeat(" ", indent))
		sb.WriteString("-")
		switch val := item.(type) {
		case Map:
			content := marshalMap(val, indent+2)
			if strings.HasPrefix(content, "\n") {
				content = content[1:]
			}
			sb.WriteString(" ")
			sb.WriteString(content)
		case List:
			content := marshalList(val, indent+2)
			if strings.HasPrefix(content, "\n") {
				content = content[1:]
			}
			sb.WriteString(" ")
			sb.WriteString(content)
		default:
			sb.WriteString(marshal(item, indent+2))
			sb.WriteString("\n")
		}
	}
	return sb.String()
}

func indentString(s string, indent int) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		if line != "" {
			lines[i] = strings.Repeat(" ", indent) + line
		}
	}
	return strings.Join(lines, "\n")
}

func needsQuotes(s string) bool {
	if s == "" {
		return true
	}
	if s == "true" || s == "false" || s == "null" || s == "~" {
		return true
	}
	if _, err := strconv.Atoi(s); err == nil {
		return true
	}
	if _, err := strconv.ParseFloat(s, 64); err == nil {
		return true
	}
	for _, r := range s {
		if unicode.IsSpace(r) || r == ':' || r == '#' || r == '{' || r == '}' || r == '[' || r == ']' || r == ',' || r == '&' || r == '*' || r == '!' || r == '|' || r == '>' || r == '\'' || r == '"' || r == '%' || r == '@' || r == '`' {
			return true
		}
	}
	return false
}
