package task

import (
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	commentsHeading   = "## Comments"
	commentTimeLayout = "2006-01-02 15:04"
	commentDateLayout = "2006-01-02"
	commentIndent     = "  "
	maxFenceIndent    = 3
)

//nolint:gochecknoglobals // compiled regexes
var (
	commentsHeadingRe = regexp.MustCompile(`(?i)^##[ \t]+comments[ \t]*#*\s*$`)
	sectionEndRe      = regexp.MustCompile(`^#{1,2}(\s|$)`)
	commentItemRe     = regexp.MustCompile(`^[-*+](?:[ \t]+|$)`)
	commentMetaRe     = regexp.MustCompile(`^\[([^\[\]]+)\](?:[ \t]+|$|\n)`)
	fenceRe           = regexp.MustCompile("^( *)(`{3,}|~{3,})(.*)$")
	// blockStartRe matches text that only renders as intended at the start of
	// a line, so it cannot share one with the comment's date and author.
	blockStartRe = regexp.MustCompile("^(?:[-*+][ \t]|[0-9]+[.)][ \t]|#{1,6}[ \t]|```|~~~|>|\\|)")
)

// Comment is one entry of the comments section in a task body.
type Comment struct {
	Author string // without the leading @; empty when not recorded
	Date   string // as written, with or without a time; empty when not recorded
	Text   string // markdown, without the list indentation
	// Loose marks section content that is not a list item, such as a paragraph
	// added by hand. It is kept so that nothing in the file goes unseen.
	Loose bool
}

// SplitComments separates the comments section from the rest of a task body.
// A body without the section is returned unchanged.
func SplitComments(body string) (string, []Comment) {
	lines := strings.Split(body, "\n")
	start, end := commentsSection(lines)
	if start < 0 {
		return body, nil
	}
	rest := strings.TrimRight(strings.Join(lines[:start], "\n"), "\n")
	if after := strings.Trim(strings.Join(lines[end:], "\n"), "\n"); after != "" {
		if rest != "" {
			rest += "\n\n"
		}
		rest += after
	}
	return rest, parseComments(lines[start+1 : end])
}

// AppendComment adds a comment dated now at the end of the comments section,
// creating the section when the body has none. Existing text is not rewritten.
func AppendComment(body, author, text string, now time.Time) string {
	item := formatComment(author, text, now)
	lines := strings.Split(body, "\n")
	start, end := commentsSection(lines)
	if start < 0 {
		body = strings.TrimRight(body, "\n")
		if body != "" {
			body += "\n\n"
		}
		return body + commentsHeading + "\n\n" + item + "\n"
	}

	last := end - 1
	for last > start && strings.TrimSpace(lines[last]) == "" {
		last--
	}
	existing := parseComments(lines[start+1 : end])
	var insert []string
	if len(existing) == 0 || existing[len(existing)-1].Loose {
		insert = append(insert, "")
	}
	insert = append(insert, strings.Split(item, "\n")...)
	if last+1 == len(lines) || strings.TrimSpace(lines[last+1]) != "" {
		insert = append(insert, "") // final newline, or a gap before the next heading
	}
	return strings.Join(slices.Insert(lines, last+1, insert...), "\n")
}

func formatComment(author, text string, now time.Time) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(strings.TrimRight(text, " \t\n"), "\n")
	for len(lines) > 1 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}

	head := "- [" + now.Format(commentTimeLayout) + "]"
	if author != "" {
		head += " [@" + author + "]"
	}
	if !blockStartRe.MatchString(lines[0]) {
		head += " " + strings.TrimSpace(lines[0])
		lines = lines[1:]
	}
	out := []string{head}
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			out = append(out, "")
			continue
		}
		out = append(out, commentIndent+line)
	}
	return strings.Join(out, "\n")
}

// commentsSection returns the index of the comments heading and of the line
// after the section, or -1 when there is no section. The last heading wins.
// Headings inside fenced code blocks do not count.
func commentsSection(lines []string) (start, end int) {
	start, end = -1, len(lines)
	var fence codeFence
	for i, line := range lines {
		// Inside the section, an indented fence belongs to a comment, and ends
		// with it even when it is not closed.
		maxIndent := maxFenceIndent
		if start >= 0 && end == len(lines) {
			maxIndent = len(commentIndent) - 1
		}
		if fence.contains(line, maxIndent) {
			continue
		}
		switch {
		case commentsHeadingRe.MatchString(line):
			start, end = i, len(lines)
		case start >= 0 && end == len(lines) && sectionEndRe.MatchString(line):
			end = i
		}
	}
	return start, end
}

func parseComments(lines []string) []Comment {
	var comments []Comment
	var block []string
	loose, afterBlank := true, true
	flush := func() {
		if text := strings.Trim(strings.Join(block, "\n"), "\n"); strings.TrimSpace(text) != "" {
			c := Comment{Text: text, Loose: loose}
			if !loose {
				c = parseCommentMeta(text)
			}
			comments = append(comments, c)
		}
		block = nil
	}

	var fence codeFence
	for _, line := range lines {
		inFence := fence.contains(line, len(commentIndent)-1)
		blank := strings.TrimSpace(line) == ""
		indented := strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")
		marker := commentItemRe.FindString(line)
		switch {
		case !inFence && marker != "":
			flush()
			loose = false
			line = line[len(marker):]
		case loose:
		case blank:
		case !inFence && indented:
			line = dedentComment(line)
		case inFence || afterBlank:
			// Unindented text ends the comment, unless it directly continues a
			// paragraph as markdown allows.
			flush()
			loose = true
		}
		block = append(block, line)
		afterBlank = blank
	}
	flush()
	return comments
}

func dedentComment(line string) string {
	if strings.HasPrefix(line, "\t") {
		return line[1:]
	}
	for range len(commentIndent) {
		line = strings.TrimPrefix(line, " ")
	}
	return line
}

// parseCommentMeta reads the optional [date] and [@author] prefixes, in either
// order and at most one of each. Any other bracket is part of the text.
func parseCommentMeta(text string) Comment {
	var c Comment
	for {
		match := commentMetaRe.FindStringSubmatch(text)
		if match == nil {
			break
		}
		author, isAuthor := strings.CutPrefix(match[1], "@")
		switch {
		case isAuthor && c.Author == "" && strings.TrimSpace(author) != "":
			c.Author = strings.TrimSpace(author)
		case !isAuthor && c.Date == "" && isCommentDate(match[1]):
			c.Date = match[1]
		default:
			c.Text = text
			return c
		}
		text = text[len(match[0]):]
	}
	c.Text = strings.TrimLeft(text, "\n")
	return c
}

func isCommentDate(s string) bool {
	for _, layout := range []string{commentTimeLayout, commentDateLayout} {
		if _, err := time.Parse(layout, s); err == nil {
			return true
		}
	}
	return false
}

// codeFence tracks whether consecutive lines are inside a fenced code block.
type codeFence struct {
	marker string // opening fence; empty outside a block
}

// contains advances to line and reports whether it is part of a fenced block,
// fences included. Opening fences indented beyond maxIndent are ignored.
func (f *codeFence) contains(line string, maxIndent int) bool {
	match := fenceRe.FindStringSubmatch(line)
	if f.marker != "" {
		if match != nil && len(match[1]) <= maxFenceIndent &&
			strings.HasPrefix(match[2], f.marker) && strings.TrimSpace(match[3]) == "" {
			f.marker = ""
		}
		return true
	}
	if match == nil || len(match[1]) > maxIndent ||
		(match[2][0] == '`' && strings.Contains(match[3], "`")) {
		return false
	}
	f.marker = match[2]
	return true
}
