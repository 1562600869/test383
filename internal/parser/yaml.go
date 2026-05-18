package parser

import (
	"fmt"
	"strconv"
	"strings"
)

type YAMLNode struct {
	Value    interface{}
	Children map[string]*YAMLNode
	List     []*YAMLNode
	IsMap    bool
	IsList   bool
}

func NewMapNode() *YAMLNode {
	return &YAMLNode{
		Children: make(map[string]*YAMLNode),
		IsMap:    true,
	}
}

func NewListNode() *YAMLNode {
	return &YAMLNode{
		List:   make([]*YAMLNode, 0),
		IsList: true,
	}
}

func NewScalarNode(value interface{}) *YAMLNode {
	return &YAMLNode{
		Value: value,
	}
}

func (n *YAMLNode) Get(key string) (*YAMLNode, bool) {
	if !n.IsMap {
		return nil, false
	}
	child, ok := n.Children[key]
	return child, ok
}

func (n *YAMLNode) GetString(key string) (string, bool) {
	child, ok := n.Get(key)
	if !ok {
		return "", false
	}
	if child.Value == nil {
		return "", false
	}
	str, ok := child.Value.(string)
	return str, ok
}

func (n *YAMLNode) GetInt(key string) (int, bool) {
	child, ok := n.Get(key)
	if !ok {
		return 0, false
	}
	switch v := child.Value.(type) {
	case int:
		return v, true
	case float64:
		return int(v), true
	case string:
		if i, err := strconv.Atoi(v); err == nil {
			return i, true
		}
	}
	return 0, false
}

func (n *YAMLNode) GetBool(key string) (bool, bool) {
	child, ok := n.Get(key)
	if !ok {
		return false, false
	}
	b, ok := child.Value.(bool)
	return b, ok
}

func (n *YAMLNode) GetList(key string) ([]*YAMLNode, bool) {
	child, ok := n.Get(key)
	if !ok || !child.IsList {
		return nil, false
	}
	return child.List, true
}

func ParseYAML(content string) ([]*YAMLNode, error) {
	documents := make([]*YAMLNode, 0)

	parts := splitDocuments(content)

	for _, part := range parts {
		lines := preprocessLines(part)
		if len(lines) == 0 {
			continue
		}

		node, err := parseLines(lines, 0, 0)
		if err != nil {
			return nil, err
		}
		if node != nil {
			documents = append(documents, node)
		}
	}

	return documents, nil
}

func splitDocuments(content string) []string {
	lines := strings.Split(content, "\n")
	docs := make([]string, 0)
	currentDoc := make([]string, 0)

	for _, line := range lines {
		if strings.TrimSpace(line) == "---" {
			if len(currentDoc) > 0 {
				docs = append(docs, strings.Join(currentDoc, "\n"))
				currentDoc = make([]string, 0)
			}
		} else {
			currentDoc = append(currentDoc, line)
		}
	}

	if len(currentDoc) > 0 {
		docs = append(docs, strings.Join(currentDoc, "\n"))
	}

	if len(docs) == 0 {
		docs = append(docs, content)
	}

	return docs
}

func preprocessLines(content string) []string {
	rawLines := strings.Split(content, "\n")
	processed := make([]string, 0)

	for _, line := range rawLines {
		if idx := strings.Index(line, "#"); idx != -1 {
			line = line[:idx]
		}

		line = strings.TrimRight(line, " \t")

		if strings.TrimSpace(line) == "" {
			continue
		}

		processed = append(processed, line)
	}

	return processed
}

type lineInfo struct {
	text      string
	indent    int
	isListItem bool
}

func parseLines(lines []string, startIdx, baseIndent int) (*YAMLNode, error) {
	if startIdx >= len(lines) {
		return nil, nil
	}

	firstLine := parseLineInfo(lines[startIdx])

	if firstLine.isListItem || (startIdx+1 < len(lines) && parseLineInfo(lines[startIdx+1]).isListItem) {
		return parseList(lines, startIdx, baseIndent)
	}

	return parseMap(lines, startIdx, baseIndent)
}

func parseLineInfo(line string) lineInfo {
	indent := 0
	for indent < len(line) && (line[indent] == ' ' || line[indent] == '\t') {
		indent++
	}

	text := strings.TrimLeft(line, " \t")
	isListItem := strings.HasPrefix(text, "- ") || text == "-"

	if isListItem && len(text) > 2 {
		text = text[2:]
	} else if isListItem {
		text = ""
	}

	return lineInfo{
		text:      text,
		indent:    indent,
		isListItem: isListItem,
	}
}

func parseMap(lines []string, startIdx, baseIndent int) (*YAMLNode, error) {
	node := NewMapNode()
	i := startIdx

	for i < len(lines) {
		info := parseLineInfo(lines[i])

		if info.indent < baseIndent {
			break
		}

		if info.indent > baseIndent {
			i++
			continue
		}

		if info.isListItem {
			break
		}

		key, value, hasInlineValue := splitKeyValue(info.text)

		if !hasInlineValue {
			valueNode, nextIdx, err := parseNestedValue(lines, i+1, info.indent+2)
			if err != nil {
				return nil, fmt.Errorf("解析键 '%s' 失败: %v", key, err)
			}
			if valueNode != nil {
				node.Children[key] = valueNode
			}
			i = nextIdx
		} else {
			node.Children[key] = parseScalar(value)
			i++
		}
	}

	return node, nil
}

func parseList(lines []string, startIdx, baseIndent int) (*YAMLNode, error) {
	node := NewListNode()
	i := startIdx

	for i < len(lines) {
		info := parseLineInfo(lines[i])

		if info.indent < baseIndent {
			break
		}

		if info.indent > baseIndent {
			i++
			continue
		}

		if !info.isListItem {
			break
		}

		if info.text == "" {
			valueNode, nextIdx, err := parseNestedValue(lines, i+1, info.indent+2)
			if err != nil {
				return nil, fmt.Errorf("解析列表项失败: %v", err)
			}
			if valueNode != nil {
				node.List = append(node.List, valueNode)
			}
			i = nextIdx
		} else {
			key, value, hasInlineValue := splitKeyValue(info.text)
			if !hasInlineValue && key != "" {
				itemNode := NewMapNode()
				valueNode, nextIdx, err := parseNestedValue(lines, i+1, info.indent+2)
				if err != nil {
					return nil, fmt.Errorf("解析列表项键 '%s' 失败: %v", key, err)
				}
				if valueNode != nil {
					itemNode.Children[key] = valueNode
				}
				node.List = append(node.List, itemNode)
				i = nextIdx
			} else if hasInlineValue {
				itemNode := NewMapNode()
				itemNode.Children[key] = parseScalar(value)
				node.List = append(node.List, itemNode)
				i++
			} else {
				node.List = append(node.List, parseScalar(info.text))
				i++
			}
		}
	}

	return node, nil
}

func parseNestedValue(lines []string, startIdx, expectedIndent int) (*YAMLNode, int, error) {
	if startIdx >= len(lines) {
		return nil, startIdx, nil
	}

	info := parseLineInfo(lines[startIdx])

	if info.indent < expectedIndent {
		return nil, startIdx, nil
	}

	if info.isListItem {
		listNode, err := parseList(lines, startIdx, info.indent)
		if err != nil {
			return nil, startIdx, err
		}
		nextIdx := findNextIndex(lines, startIdx, info.indent)
		return listNode, nextIdx, nil
	}

	mapNode, err := parseMap(lines, startIdx, info.indent)
	if err != nil {
		return nil, startIdx, err
	}
	nextIdx := findNextIndex(lines, startIdx, info.indent)
	return mapNode, nextIdx, nil
}

func findNextIndex(lines []string, startIdx, baseIndent int) int {
	i := startIdx
	for i < len(lines) {
		info := parseLineInfo(lines[i])
		if info.indent < baseIndent {
			break
		}
		i++
	}
	return i
}

func splitKeyValue(text string) (string, string, bool) {
	idx := strings.Index(text, ":")
	if idx == -1 {
		return text, "", false
	}

	key := strings.TrimSpace(text[:idx])
	value := strings.TrimSpace(text[idx+1:])

	if value == "" {
		return key, "", false
	}

	return key, value, true
}

func parseScalar(value string) *YAMLNode {
	value = strings.TrimSpace(value)

	if len(value) >= 2 {
		if (strings.HasPrefix(value, "\"") && strings.HasSuffix(value, "\"")) ||
			(strings.HasPrefix(value, "'") && strings.HasSuffix(value, "'")) {
			return NewScalarNode(value[1 : len(value)-1])
		}
	}

	if value == "true" || value == "True" || value == "TRUE" {
		return NewScalarNode(true)
	}
	if value == "false" || value == "False" || value == "FALSE" {
		return NewScalarNode(false)
	}

	if value == "null" || value == "Null" || value == "NULL" || value == "~" || value == "" {
		return NewScalarNode(nil)
	}

	if i, err := strconv.Atoi(value); err == nil {
		return NewScalarNode(i)
	}

	if f, err := strconv.ParseFloat(value, 64); err == nil {
		if strings.Contains(value, ".") || strings.Contains(value, "e") || strings.Contains(value, "E") {
			return NewScalarNode(f)
		}
	}

	return NewScalarNode(value)
}

func (n *YAMLNode) String() string {
	return n.stringIndent(0)
}

func (n *YAMLNode) stringIndent(indent int) string {
	prefix := strings.Repeat("  ", indent)
	var sb strings.Builder

	if n.IsMap {
		sb.WriteString("{\n")
		for k, v := range n.Children {
			sb.WriteString(prefix)
			sb.WriteString("  ")
			sb.WriteString(k)
			sb.WriteString(": ")
			sb.WriteString(v.stringIndent(indent + 1))
			sb.WriteString("\n")
		}
		sb.WriteString(prefix)
		sb.WriteString("}")
	} else if n.IsList {
		sb.WriteString("[\n")
		for _, v := range n.List {
			sb.WriteString(prefix)
			sb.WriteString("  - ")
			sb.WriteString(v.stringIndent(indent + 1))
			sb.WriteString("\n")
		}
		sb.WriteString(prefix)
		sb.WriteString("]")
	} else {
		if n.Value == nil {
			sb.WriteString("null")
		} else {
			sb.WriteString(fmt.Sprintf("%v", n.Value))
		}
	}

	return sb.String()
}
