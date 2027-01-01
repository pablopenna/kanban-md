package task

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

var commentNow = time.Date(2027, 1, 1, 15, 4, 0, 0, time.UTC)

func TestAppendComment(t *testing.T) {
	tests := []struct {
		name, body, author, text, want string
	}{
		{
			"empty body", "", "", "First",
			"## Comments\n\n- [2027-01-01 15:04] First\n",
		},
		{
			"creates the section after the body", "Description\n", "pablo", "First",
			"Description\n\n## Comments\n\n- [2027-01-01 15:04] [@pablo] First\n",
		},
		{
			"appends after the last comment", "## Comments\n\n- old\n", "", "New",
			"## Comments\n\n- old\n- [2027-01-01 15:04] New\n",
		},
		{
			"no final newline", "## Comments\n\n- old", "", "New",
			"## Comments\n\n- old\n- [2027-01-01 15:04] New\n",
		},
		{
			"empty section", "## comments ##\n", "", "New",
			"## comments ##\n\n- [2027-01-01 15:04] New\n",
		},
		{
			"keeps the following section", "## Comments\n- old\n## Next\ntext\n", "", "New",
			"## Comments\n- old\n- [2027-01-01 15:04] New\n\n## Next\ntext\n",
		},
		{
			"keeps hand-written formatting", "## Comments\n\n*   odd   \n\n\n\tspacing\n\nloose\n\n\n## Next\n", "", "New",
			"## Comments\n\n*   odd   \n\n\n\tspacing\n\nloose\n\n- [2027-01-01 15:04] New\n\n\n## Next\n",
		},
		{
			"indents lists and paragraphs", "", "", "Two things:\n- a\n  - b\n\nDone.\n",
			"## Comments\n\n- [2027-01-01 15:04] Two things:\n  - a\n    - b\n\n  Done.\n",
		},
		{
			"starts a leading list on its own line", "", "ana", "- a\n- b",
			"## Comments\n\n- [2027-01-01 15:04] [@ana]\n  - a\n  - b\n",
		},
		{
			"indents a heading so it stays in the comment", "", "", "See:\r\n## Next",
			"## Comments\n\n- [2027-01-01 15:04] See:\n  ## Next\n",
		},
		{
			"ignores a heading in a code block", "```\n## Comments\n```\n", "", "New",
			"```\n## Comments\n```\n\n## Comments\n\n- [2027-01-01 15:04] New\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := AppendComment(tt.body, tt.author, tt.text, commentNow); got != tt.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

func TestSplitComments(t *testing.T) {
	tests := []struct {
		name, body, rest string
		comments         []Comment
	}{
		{"no section", "Text\n\n### Comments\n", "Text\n\n### Comments\n", nil},
		{"empty section", "Text\n\n## Comments\n", "Text", nil},
		{
			"optional metadata in either order",
			"Text\n\n## Comments\n\n- [2027-01-01 15:04] [@pablo] One\n- [@Ana P] [2027-01-02] Two\n- [@ana] Three\n- Four\n",
			"Text",
			[]Comment{
				{Date: "2027-01-01 15:04", Author: "pablo", Text: "One"},
				{Date: "2027-01-02", Author: "Ana P", Text: "Two"},
				{Author: "ana", Text: "Three"},
				{Text: "Four"},
			},
		},
		{
			"other brackets are text",
			"## Comments\n- [WIP] a\n- [x] b\n- [@ana](url) c\n- [2027-13-45] d\n- [@a] [@b] e\n- [docs](url) f\n",
			"",
			[]Comment{
				{Text: "[WIP] a"},
				{Text: "[x] b"},
				{Text: "[@ana](url) c"},
				{Text: "[2027-13-45] d"},
				{Author: "a", Text: "[@b] e"},
				{Text: "[docs](url) f"},
			},
		},
		{
			"nested content",
			"## Comments\n- Two:\n  - a\n    - b\n\n  Paragraph\n- [@ana]\n\t- tab\n",
			"",
			[]Comment{{Text: "Two:\n- a\n  - b\n\nParagraph"}, {Author: "ana", Text: "- tab"}},
		},
		{
			"unindented text",
			"## Comments\nintro\n- one\nlazy\n\nloose\n\n```\n- code\n# code\n```\n- two\n",
			"",
			[]Comment{
				{Text: "intro", Loose: true},
				{Text: "one\nlazy"},
				{Text: "loose\n\n```\n- code\n# code\n```", Loose: true},
				{Text: "two"},
			},
		},
		{
			"unclosed fence stays in its comment",
			"## Comments\n- a\n  ```\n  code\n- b\n\n## Next\ntext\n",
			"## Next\ntext",
			[]Comment{{Text: "a\n```\ncode"}, {Text: "b"}},
		},
		{
			"text around the section", "Before\n\n## Comments\n- a\n\n# After\nmore\n", "Before\n\n# After\nmore",
			[]Comment{{Text: "a"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rest, comments := SplitComments(tt.body)
			if rest != tt.rest {
				t.Errorf("rest = %q, want %q", rest, tt.rest)
			}
			if !reflect.DeepEqual(comments, tt.comments) {
				t.Errorf("comments = %#v\nwant %#v", comments, tt.comments)
			}
		})
	}
}

func TestCommentRoundTrip(t *testing.T) {
	texts := []string{
		"plain", "- a\n- b", "1. a\n2. b", "text\n\n```go\n# x\n- y\n\n    z\n```", "## Comments",
		"> quote", "para\n\n## Heading\n\npara", "[WIP] text", "```\nunclosed", "| a |\n|---|\n| b |",
	}
	body := "Description\n"
	for _, text := range texts {
		body = AppendComment(body, "ana", text, commentNow)
	}
	rest, comments := SplitComments(body)
	if rest != "Description" || len(comments) != len(texts) {
		t.Fatalf("rest = %q, %d comments, want %d:\n%s", rest, len(comments), len(texts), body)
	}
	if strings.Count(body, "\n"+commentsHeading) != 1 {
		t.Errorf("expected one section:\n%s", body)
	}
	for i, want := range texts {
		if comments[i].Text != want || comments[i].Author != "ana" {
			t.Errorf("comment %d = %#v, want %q", i, comments[i], want)
		}
	}
}
