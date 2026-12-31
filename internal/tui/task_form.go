package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/antopolskiy/kanban-md/internal/config"
	"github.com/antopolskiy/kanban-md/internal/task"
)

const (
	formGutter       = 2  // focus marker or bar, plus its separator, before each value
	formStackedWidth = 40 // below this width, values go under their labels
)

// formFocus locates the focused field in a rendered task document.
type formFocus struct {
	start  int // first line of the field, including its label
	end    int // line after the field
	cursor int // line holding the text cursor
}

// viewCreateForm renders the task being created or edited with the layout of
// the task details, scrolled to keep the focused field visible.
func (b *Board) viewCreateForm() string {
	if b.imagePrompt {
		return dialogStyle.Render(b.viewImagePrompt())
	}
	if !b.createInputsReady {
		b.initCreateInputs()
	}
	b.applyCreateInputLayout()

	doc := b.taskDocument(b.formTask(), true)
	lines := doc.lines

	feedback := lipgloss.NewStyle().Width(max(b.width, 1)).Render(b.imageFeedback(""))
	footer := []string{"", dimStyle.Render(truncate(b.createHint(), b.width))}
	if strings.TrimSpace(ansi.Strip(feedback)) != "" {
		footer = append(footer, strings.Split(feedback, "\n")[1:]...)
	}

	viewHeight := len(lines)
	if b.height > 0 {
		// Always leave a line for the focused field.
		footer = footer[:min(len(footer), b.height-1)]
		viewHeight = b.height - len(footer)
	}
	b.scrollFormTo(doc.focus, len(lines), viewHeight)

	visible := lines[b.createScrollOff:min(b.createScrollOff+viewHeight, len(lines))]
	rows := make([]string, 0, len(visible)+len(footer))
	for _, line := range visible {
		rows = append(rows, ansi.Truncate(line, max(b.width, 1), ""))
	}
	return strings.Join(append(rows, footer...), "\n")
}

// formTask returns the task whose read-only fields surround the inputs.
func (b *Board) formTask() *task.Task {
	if !b.createIsEdit {
		return &task.Task{Title: newTaskTitle, Status: b.createStatus, Parent: b.createParent}
	}
	if t := b.activeTask(b.createEditID); t != nil {
		b.createEditTask = t
		// Follow external moves until the user selects a status.
		if b.createStatus == b.createOldStatus {
			b.createStatus = t.Status
			b.createOldStatus = t.Status
		}
	}
	if b.createParentSet {
		draft := *b.createEditTask
		draft.Parent = b.createParent
		return &draft
	}
	return b.createEditTask
}

// scrollFormTo scrolls the form as little as possible to show the focused field,
// or at least the line with the cursor when the field does not fit.
func (b *Board) scrollFormTo(focus formFocus, lineCount, viewHeight int) {
	start, end := focus.start, focus.end
	if end-start > viewHeight {
		start, end = focus.cursor, focus.cursor+1
	}
	off := b.createScrollOff
	off = min(off, start)
	off = max(off, end-viewHeight)
	b.createScrollOff = max(min(off, lineCount-viewHeight), 0)
}

func (b *Board) createHint() string {
	action := "create"
	if b.createIsEdit {
		action = "save"
	}
	if b.createStep == stepAncestry {
		if b.relationPrompt != promptNone {
			return "enter:apply  esc:back"
		}
		return "p:parent  r:remove child  c:create child  tab:next  enter:" + action + "  esc:cancel"
	}
	hint := "tab:next  shift+tab:back  enter:" + action + "  esc:cancel"
	switch b.createStep {
	case stepTitle, stepBody:
		hint += "  ctrl+v:paste  ctrl+o:image"
	case stepTags:
		hint += "  ctrl+v:paste"
	case stepStatus, stepPriority:
		hint += "  ←/→:select"
	}
	return hint
}

func (b *Board) formTitleLabel() string {
	if b.createIsEdit {
		return fmt.Sprintf("Edit task #%d: ", b.createEditID)
	}
	return "Create task: "
}

func (b *Board) formStacked() bool {
	return b.width > 0 && b.width < formStackedWidth
}

// formValueWidth returns the width left for a value next to a label, or under
// it on narrow terminals.
func (b *Board) formValueWidth(labelWidth int) int {
	if b.formStacked() {
		labelWidth = 0
	}
	return max(b.width-labelWidth-formGutter, 1)
}

func (b *Board) applyCreateInputLayout() {
	if !b.createInputsReady {
		return
	}
	// Single-line inputs draw the cursor in one extra cell after the text.
	b.createTitleInput.Width = max(b.formValueWidth(lipgloss.Width(b.formTitleLabel()))-1, 1)
	b.createTagsInput.Width = max(b.formValueWidth(detailLabelStyle.GetWidth())-1, 1)
	b.relationInput.Width = max(b.formValueWidth(0)-1, 1)
	b.createBodyInput.SetWidth(b.formValueWidth(0))
}

func (b *Board) appendTitleInput(doc *detailDocument) {
	b.appendField(doc, stepTitle, lipgloss.NewStyle().Bold(true), b.formTitleLabel(), b.createTitleInput.View())
	doc.lines = append(doc.lines, strings.Repeat("─", max(b.width, 0)))
}

func (b *Board) appendStatusInput(doc *detailDocument) {
	statuses := b.cfg.BoardStatuses()
	b.appendField(doc, stepStatus, detailLabelStyle, "Status:", renderOptions(
		statuses, config.IndexOf(statuses, b.createStatus), b.formValueWidth(detailLabelStyle.GetWidth()),
		func(string) lipgloss.Style { return lipgloss.NewStyle() }))
}

func (b *Board) appendTagsInput(doc *detailDocument) {
	b.appendField(doc, stepTags, detailLabelStyle, "Tags:", b.createTagsInput.View())
}

func (b *Board) appendPriorityInput(doc *detailDocument) {
	b.appendField(doc, stepPriority, detailLabelStyle, "Priority:", renderOptions(
		b.cfg.Priorities, b.createPriority, b.formValueWidth(detailLabelStyle.GetWidth()),
		func(priority string) lipgloss.Style {
			if style, ok := priorityStyles[priority]; ok {
				return style
			}
			return dimStyle
		}))
}

func (b *Board) appendBodyInput(doc *detailDocument) {
	rows, cursor := b.bodyRows()
	b.createBodyInput.SetHeight(max(rows, createBodyInputLines))

	focused := b.createStep == stepBody
	doc.lines = append(doc.lines, "")
	start := len(doc.lines)
	doc.lines = append(doc.lines, formLabelStyle(lipgloss.NewStyle().Bold(true), focused).Render("Body"))
	for i, line := range strings.Split(b.createBodyInput.View(), "\n") {
		doc.lines = append(doc.lines, formGutterMark(i, focused)+line)
	}
	if focused {
		doc.focus = formFocus{start: start, end: len(doc.lines), cursor: start + 1 + cursor}
	}
}

// appendField adds a labeled input, placing its value where the details show it.
func (b *Board) appendField(doc *detailDocument, step int, style lipgloss.Style, label, value string) {
	focused := b.createStep == step
	start := len(doc.lines)
	prefix := formLabelStyle(style, focused).Render(label)
	if b.formStacked() {
		doc.lines = append(doc.lines, prefix)
		prefix = ""
	}
	cursor := len(doc.lines)
	for i, line := range strings.Split(value, "\n") {
		doc.lines = append(doc.lines, prefix+formGutterMark(i, focused)+line)
		prefix = strings.Repeat(" ", lipgloss.Width(prefix))
	}
	if focused {
		doc.focus = formFocus{start: start, end: len(doc.lines), cursor: cursor}
	}
}

func formLabelStyle(style lipgloss.Style, focused bool) lipgloss.Style {
	if focused {
		return style.Foreground(createFocusStyle.GetForeground())
	}
	return style
}

// formGutterMark returns the gutter of the given line of an input. The focused
// one has an arrow and a thick bar so it stands out without relying on color.
func formGutterMark(line int, focused bool) string {
	switch {
	case !focused:
		return dimStyle.Render("│") + " "
	case line == 0:
		return createFocusStyle.Render("▸") + " "
	default:
		return createFocusStyle.Render("┃") + " "
	}
}

// renderOptions renders options side by side with the selected one marked,
// wrapping them when they do not fit in width.
func renderOptions(options []string, selected, width int, style func(string) lipgloss.Style) string {
	const separator = "   "

	var lines []string
	for i, option := range options {
		marker := "○ "
		if i == selected {
			marker = "● "
		}
		item := marker + style(option).Render(truncateCells(option, width-lipgloss.Width(marker)))

		last := len(lines) - 1
		if last >= 0 && lipgloss.Width(lines[last]+separator+item) <= width {
			lines[last] += separator + item
		} else {
			lines = append(lines, item)
		}
	}
	return strings.Join(lines, "\n")
}

// bodyRows returns how many rows the wrapped body takes and which one holds the
// cursor.
func (b *Board) bodyRows() (total, cursor int) {
	// Walk copies of the input: only their cursors move.
	up := b.createBodyInput
	info := up.LineInfo()
	cursor = info.RowOffset
	total = info.Height
	for up.Line() > 0 {
		up.CursorStart()
		up.CursorUp()
		height := up.LineInfo().Height
		cursor += height
		total += height
	}
	down := b.createBodyInput
	for down.Line() < down.LineCount()-1 {
		down.CursorEnd()
		down.CursorDown()
		total += down.LineInfo().Height
	}
	return total, cursor
}

// reserveBodyRows makes room for the rows msg may add to the body. The textarea
// scrolls its own content if the cursor leaves it, but the form already scrolls.
func (b *Board) reserveBodyRows(msg tea.KeyMsg) {
	rows, _ := b.bodyRows()
	// Rewrapping the current line at most doubles its rows, and each rune adds
	// at most a row and rewraps another.
	rows += b.createBodyInput.LineInfo().Height + 2*len(msg.Runes) + 1
	b.createBodyInput.SetHeight(max(rows, createBodyInputLines))
}
