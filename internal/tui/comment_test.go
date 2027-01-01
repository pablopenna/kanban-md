package tui

import (
	"os"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/antopolskiy/kanban-md/internal/config"
	"github.com/antopolskiy/kanban-md/internal/task"
)

func newCommentBoard(t *testing.T, body string) *Board {
	t.Helper()
	claimed := time.Now()
	b, _ := newWorkflowBoard(t, []*task.Task{{
		ID: 1, Title: "Commented task", Status: config.DefaultStatus, Body: body,
		ClaimedBy: "another-agent", ClaimedAt: &claimed,
	}})
	b.SetNow(func() time.Time { return time.Date(2027, 1, 1, 15, 4, 0, 0, time.UTC) })
	b.handleEnter()
	return b
}

func pressComment(b *Board, keys ...tea.KeyMsg) {
	for _, k := range keys {
		_, _ = b.Update(k)
	}
}

func commentText(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

func TestCommentFromDetails(t *testing.T) {
	b := newCommentBoard(t, strings.Repeat("Long body\n\n", 60))
	pressComment(b, commentText("c"), commentText("First"),
		tea.KeyMsg{Type: tea.KeyEnter, Alt: true}, commentText("- item"),
		tea.KeyMsg{Type: tea.KeyCtrlJ}, commentText("- other"))
	if b.view != viewComment || !strings.Contains(b.View(), "Comment on task #1") {
		t.Fatalf("comment dialog not shown:\n%s", b.View())
	}
	pressComment(b, tea.KeyMsg{Type: tea.KeyEnter})

	if b.view != viewDetail || b.err != nil {
		t.Fatalf("view = %v, err = %v; want the details", b.view, b.err)
	}
	want := "## Comments\n\n- [2027-01-01 15:04] First\n  - item\n  - other\n"
	if !strings.HasSuffix(b.detailTask.Body, want) {
		t.Errorf("body = %q, want suffix %q", b.detailTask.Body, want)
	}
	if b.detailTask.ClaimedBy != "another-agent" {
		t.Errorf("comment changed the claim to %q", b.detailTask.ClaimedBy)
	}
	if v := ansi.Strip(b.View()); !strings.Contains(v, "Comments (1)") || !strings.Contains(v, "other") {
		t.Errorf("new comment is not in view:\n%s", v)
	}
}

func TestCommentCancelAndEmpty(t *testing.T) {
	for name, keys := range map[string][]tea.KeyMsg{
		"escape": {commentText("draft"), {Type: tea.KeyEscape}},
		"empty":  {commentText("  "), {Type: tea.KeyEnter}},
	} {
		t.Run(name, func(t *testing.T) {
			b := newCommentBoard(t, "Body\n")
			pressComment(b, commentText("c"))
			pressComment(b, keys...)
			if b.view != viewDetail || b.detailTask.Body != "Body\n" {
				t.Errorf("view = %v, body = %q", b.view, b.detailTask.Body)
			}
		})
	}
}

func TestCommentFailureKeepsDraft(t *testing.T) {
	b := newCommentBoard(t, "Body\n")
	pressComment(b, commentText("c"), commentText("Keep this"))
	if err := os.Remove(b.detailTask.File); err != nil {
		t.Fatal(err)
	}
	pressComment(b, tea.KeyMsg{Type: tea.KeyEnter})
	if b.view != viewComment || b.commentInput.Value() != "Keep this" || !strings.Contains(b.View(), "Error:") {
		t.Fatalf("failed comment lost the draft or its error:\n%s", b.View())
	}
	_, _ = b.Update(ReloadMsg{})
	pressComment(b, tea.KeyMsg{Type: tea.KeyEscape})
	if b.view != viewBoard {
		t.Error("details of a deleted task stayed open")
	}
}

func TestCommentDialogFitsNarrowTerminal(t *testing.T) {
	b := newCommentBoard(t, "Body\n")
	_, _ = b.Update(tea.WindowSizeMsg{Width: 30, Height: 20})
	pressComment(b, commentText("c"), commentText(strings.Repeat("word ", 20)))
	if got := lipgloss.Width(b.View()); got > 30 {
		t.Errorf("dialog is %d cells wide:\n%s", got, b.View())
	}
}

func TestCommentLines(t *testing.T) {
	_, comments := task.SplitComments("## Comments\n\n- [2027-01-01 15:04] [@pablo] Waiting.\n" +
		"- [@ana] Two things:\n  - docs\n  - test\n- Quick note\n\nAdded by hand\n")
	lines := strings.Split(ansi.Strip(strings.Join(commentLines(comments, 60), "\n")), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	got := strings.Join(lines, "\n")
	want := `Comments (3)

• @pablo  2027-01-01 15:04
  Waiting.

• @ana
  Two things:

  • docs
  • test

• Quick note

  Added by hand`
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}
