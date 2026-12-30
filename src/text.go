package src

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	telegramTextLimit    = 4096
	telegramCaptionLimit = 1024
	truncationMark       = "..."
)

var textTokenPattern = regexp.MustCompile(`(?s)</?[a-zA-Z][^<>]*>|&(?:#\d+|#x[0-9a-fA-F]+|[a-zA-Z]+);|.`)

type textToken struct {
	raw  string
	size int
}

func (t textToken) isTag() bool {
	return t.size == 0
}

func (t textToken) isSpace() bool {
	return t.raw == " " || t.raw == "\n"
}

func textTokens(text string) []textToken {
	parts := textTokenPattern.FindAllString(text, -1)
	tokens := make([]textToken, len(parts))
	for i, raw := range parts {
		size := 1
		if len(raw) > 1 && raw[0] == '<' {
			size = 0
		} else if r, _ := utf8.DecodeRuneInString(raw); r > 0xFFFF {
			size = 2
		}
		tokens[i] = textToken{raw: raw, size: size}
	}
	return tokens
}

func textLimit(isCaption bool) int {
	if isCaption {
		return telegramCaptionLimit
	}
	return telegramTextLimit
}

func visibleLength(tokens []textToken) int {
	length := 0
	for _, token := range tokens {
		length += token.size
	}
	return length
}

func updateOpenTags(open []string, tag string) []string {
	if !strings.HasPrefix(tag, "</") {
		return append(open[:len(open):len(open)], tag)
	}
	if len(open) > 0 {
		return open[:len(open)-1]
	}
	return open
}

func closingTags(open []string) string {
	var result strings.Builder
	for i := len(open) - 1; i >= 0; i-- {
		name := strings.Fields(strings.Trim(open[i], "<>"))[0]
		result.WriteString("</" + name + ">")
	}
	return result.String()
}

func fittingTokens(tokens []textToken, limit int) int {
	length := 0
	for i, token := range tokens {
		if length+token.size > limit {
			return i
		}
		length += token.size
	}
	return len(tokens)
}

func breakPosition(tokens []textToken, end, limit int) int {
	for _, separator := range []string{"\n", " "} {
		length := visibleLength(tokens[:end])
		for i := end; i > 0 && length > limit/2; i-- {
			if i < len(tokens) && tokens[i].raw == separator {
				return i
			}
			length -= tokens[i-1].size
		}
	}
	return end
}

func splitText(text string, firstLimit, nextLimit int) []string {
	tokens := textTokens(text)
	limit := firstLimit
	var chunks, open []string

	for len(tokens) > 0 {
		end := fittingTokens(tokens, limit)
		if end < len(tokens) {
			end = breakPosition(tokens, end, limit)
		}

		var chunk strings.Builder
		chunk.WriteString(strings.Join(open, ""))
		blank := true
		for _, token := range tokens[:end] {
			chunk.WriteString(token.raw)
			if token.isTag() {
				open = updateOpenTags(open, token.raw)
			} else if !token.isSpace() {
				blank = false
			}
		}
		chunk.WriteString(closingTags(open))

		tokens = tokens[end:]
		for len(tokens) > 0 && tokens[0].isSpace() {
			tokens = tokens[1:]
		}
		if !blank {
			chunks = append(chunks, chunk.String())
			limit = nextLimit
		}
	}
	if len(chunks) == 0 {
		return []string{text}
	}
	return chunks
}

func TruncateMessage(text string, isCaption bool) (string, bool) {
	tokens := textTokens(text)
	limit := textLimit(isCaption)
	if visibleLength(tokens) <= limit {
		return text, false
	}

	var result strings.Builder
	var open []string
	for _, token := range tokens[:fittingTokens(tokens, limit-len(truncationMark))] {
		result.WriteString(token.raw)
		if token.isTag() {
			open = updateOpenTags(open, token.raw)
		}
	}
	return result.String() + closingTags(open) + truncationMark, true
}
