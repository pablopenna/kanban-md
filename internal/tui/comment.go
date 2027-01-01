package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/antopolskiy/kanban-md/internal/board"
	"github.com/antopolskiy/kanban-md/internal/task"
)

const (
	maxCommentInputWidth = 76
	commentBullet        = "• "
)

func (b *Board) startComment() {
	if b.detailTask == nil {
		return
	}
	b.commentInput = textarea.New()
	b.commentInput.Prompt = ""
	b.commentInput.ShowLineNumbers = false
	b.commentInput.CharLimit = 0
	b.commentInput.MaxHeight = 0
	// Enter saves, as in the create and edit dialogs.
	b.commentInput.KeyMap.InsertNewline = key.NewBinding(key.WithKeys("alt+enter", "ctrl+j"))
	b.commentInput.SetHeight(createBodyInputLines)
	b.commentInput.Focus()
	b.view = viewComment
}

func (b *Board) handleCommentKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case msg.Type == tea.KeyEscape:
		b.closeComment()
		return b, nil
	case msg.Type == tea.KeyEnter && !msg.Alt:
		return b.saveComment()
	}
	return b.updateCommentInput(msg)
}

func (b *Board) updateCommentInput(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	b.commentInput, cmd = b.commentInput.Update(msg)
	return b, cmd
}

func (b *Board) saveComment() (tea.Model, tea.Cmd) {
	text := b.commentInput.Value()
	if strings.TrimSpace(text) == "" {
		b.closeComment()
		return b, nil
	}
	id := b.detailTask.ID
	if _, err := board.AddComment(b.cfg, id, "", text, b.now()); err != nil {
		b.err = fmt.Errorf("commenting on task #%d: %w", id, err)
		return b, nil
	}
	b.reloadKeepingSelection()
	b.detailScrollOff = maxScrollOff // show the new comment
	b.closeComment()
	return b, nil
}

// closeComment returns to the details, which may have changed on disk meanwhile.
func (b *Board) closeComment() {
	b.commentInput.Reset()
	b.view = viewDetail
	b.refreshDetailTask()
}

func (b *Board) viewCommentDialog() string {
	width := max(min(b.width-createInputOverhead, maxCommentInputWidth), 1)
	b.commentInput.SetWidth(width)

	wrap := lipgloss.NewStyle().Width(width)
	title := fmt.Sprintf("Comment on task #%d", b.detailTask.ID)
	content := wrap.Bold(true).Render(title) + "\n\n" +
		b.commentInput.View() + "\n\n" +
		dimStyle.Width(width).Render("enter:save  alt+enter:new line  esc:cancel")
	if b.err != nil {
		content += "\n" + errorStyle.Width(width).Render("Error: "+b.err.Error())
	}
	return dialogStyle.Render(content)
}

// commentLines renders the comments section of the task details.
func commentLines(comments []task.Comment, width int) []string {
	count := 0
	for _, c := range comments {
		if !c.Loose {
			count++
		}
	}
	lines := []string{lipgloss.NewStyle().Bold(true).Render(fmt.Sprintf("Comments (%d)", count))}
	for _, c := range comments {
		lines = append(lines, "")
		text := trimBlankLines(strings.Split(renderMarkdown(unescapeBody(c.Text), width), "\n"))
		var meta []string
		if c.Author != "" {
			meta = append(meta, "@"+c.Author)
		}
		if c.Date != "" {
			meta = append(meta, c.Date)
		}
		switch {
		case c.Loose:
		case len(meta) > 0:
			lines = append(lines, dimStyle.Render(truncate(commentBullet+strings.Join(meta, "  "), max(width, 1))))
		case len(text) > 0:
			// The markdown margin leaves room for the bullet.
			text[0] = commentBullet + ansi.TruncateLeft(text[0], lipgloss.Width(commentBullet), "")
		}
		lines = append(lines, text...)
	}
	return lines
}

func trimBlankLines(lines []string) []string {
	blank := func(s string) bool { return strings.TrimSpace(ansi.Strip(s)) == "" }
	for len(lines) > 0 && blank(lines[0]) {
		lines = lines[1:]
	}
	for len(lines) > 0 && blank(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}
	return lines
}
