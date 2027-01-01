package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/antopolskiy/kanban-md/internal/board"
	"github.com/antopolskiy/kanban-md/internal/output"
	"github.com/antopolskiy/kanban-md/internal/task"
)

const (
	relationGutter = 2

	treeIndent = 3 // cells of each branch
	treeBranch = "├─ "
	treeLast   = "└─ "
	treeTrunk  = "│  "

	newTaskTitle = "(new task)"
)

type detailFrame struct {
	taskID    int
	scrollOff int
	focusID   int
}

type relationSpan struct {
	taskID int
	start  int
	end    int
}

type detailDocument struct {
	lines     []string
	relations []relationSpan
	focus     formFocus // focused field; only set while creating or editing
}

func (b *Board) activeTask(id int) *task.Task {
	if b.activeByID != nil {
		return b.activeByID[id]
	}
	for _, t := range b.unfilteredTasks {
		if t.ID == id {
			return t
		}
	}
	return nil
}

// detailDocument lays out the read-only details of t.
func (b *Board) detailDocument(t *task.Task) detailDocument {
	return b.taskDocument(t, false)
}

// taskDocument lays out a task: title, metadata, tags, priority, relations and
// body. While editing, the form inputs take the place of the editable values so
// that every field stays where the details show it. A task without an ID is
// still being created.
func (b *Board) taskDocument(t *task.Task, editing bool) detailDocument {
	var doc detailDocument
	bold := lipgloss.NewStyle().Bold(true)
	if editing {
		b.appendTitleInput(&doc)
	} else {
		header := fmt.Sprintf("Task #%d: %s", t.ID, t.Title)
		for _, line := range wrapTitle(header, b.width, noLineLimit) {
			doc.lines = append(doc.lines, bold.Render(line))
		}
		doc.lines = append(doc.lines, strings.Repeat("─", min(lipgloss.Width(header), max(b.width, 0))))
	}
	doc.lines = append(doc.lines, "")
	if editing {
		b.appendStatusInput(&doc)
	} else {
		doc.lines = append(doc.lines, detailLabelStyle.Render("Status:")+"  "+t.Status)
	}
	doc.lines = append(doc.lines, detailMetadataLines(t)...)
	for _, line := range propertyDetailLines(t, b.cfg) {
		doc.lines = append(doc.lines, strings.Split(ansi.Hardwrap(line, max(b.width, 1), true), "\n")...)
	}
	if t.ID != 0 {
		doc.lines = append(doc.lines, detailTimestampLines(t)...)
	}
	if editing {
		b.appendTagsInput(&doc)
		b.appendPriorityInput(&doc)
	} else {
		tags := strings.Join(t.Tags, ", ")
		if tags == "" {
			tags = dimStyle.Render("--")
		}
		doc.lines = append(doc.lines,
			detailLabelStyle.Render("Tags:")+"  "+tags,
			detailLabelStyle.Render("Priority:")+"  "+t.Priority)
	}
	if t.Blocked {
		doc.lines = append(doc.lines, "", errorStyle.Render("BLOCKED: "+t.BlockReason))
	}
	b.appendRelations(&doc, t, editing)
	if editing {
		b.appendBodyInput(&doc)
		return doc
	}
	text, comments := task.SplitComments(t.Body)
	if text != "" {
		doc.lines = append(doc.lines, "", bold.Render("Body"))
		body := strings.Split(renderMarkdown(unescapeBody(text), b.width), "\n")
		// The markdown style starts with blank lines; keep the text under its
		// heading, where the body input shows it.
		for len(body) > 1 && strings.TrimSpace(ansi.Strip(body[0])) == "" {
			body = body[1:]
		}
		doc.lines = append(doc.lines, body...)
	}
	if len(comments) > 0 {
		doc.lines = append(doc.lines, "")
		doc.lines = append(doc.lines, commentLines(comments, b.width)...)
	}
	return doc
}

// treeRow is a task, or a marker for a broken link, in the ancestry tree.
type treeRow struct {
	id     int    // task to open from this row; 0 = plain context
	indent int    // cells before the branch
	branch string // connector to the parent row; empty for the root
	text   string
}

// appendRelations adds the ancestry tree of t: its ancestors from the root down,
// the task itself and its children. Tasks can be focused and opened in the
// details; while editing, the section is a single field.
func (b *Board) appendRelations(doc *detailDocument, t *task.Task, editing bool) {
	// A task being created has no ID, so unlike others it cannot have children.
	var children board.ChildSummary
	if t.ID != 0 {
		children = b.formChildren(t, editing)
	}
	field := editing && t.ID != 0
	if !field && t.Parent == nil && children.Total() == 0 {
		return
	}

	focused := field && b.createStep == stepAncestry
	heading := "Ancestry"
	if children.Total() > 0 {
		heading += fmt.Sprintf(" · Children (%d/%d done)", children.Done, children.Total())
	}
	doc.lines = append(doc.lines, "")
	start := len(doc.lines)
	doc.lines = append(doc.lines, formLabelStyle(lipgloss.NewStyle().Bold(true), focused).Render(
		truncateCells(heading, max(b.width, 1))))

	rows, current := b.treeRows(t, children, editing)
	cursor := start
	for i, row := range rows {
		if i == current {
			cursor = len(doc.lines)
		}
		var gutter func(line int) string
		if field {
			gutter = b.treeGutter(i, focused)
		}
		doc.appendTreeRow(row, b.width, b.detailFocusID, gutter)
	}
	if !focused {
		return
	}
	if b.relationPrompt != promptNone {
		label := ansi.Wrap(b.relationPrompt.label(), b.formValueWidth(0), "")
		for _, line := range strings.Split(label, "\n") {
			doc.lines = append(doc.lines, formGutterMark(1, true)+line)
		}
		cursor = len(doc.lines)
		doc.lines = append(doc.lines, formGutterMark(0, true)+b.relationInput.View())
	}
	doc.focus = formFocus{start: start, end: len(doc.lines), cursor: cursor}
}

// treeGutter returns the gutter of a tree row while editing. The arrow marks the
// first row, or the input below the tree while there is one.
func (b *Board) treeGutter(row int, focused bool) func(line int) string {
	first := row == 0 && b.relationPrompt == promptNone
	return func(line int) string {
		if !first {
			line++
		}
		return formGutterMark(line, focused)
	}
}

// formChildren summarizes the children of t, without the ones removed in the form.
func (b *Board) formChildren(t *task.Task, editing bool) board.ChildSummary {
	tasks := b.unfilteredTasks
	if editing && len(b.createRemoved) > 0 {
		tasks = nil
		for _, candidate := range b.unfilteredTasks {
			if !b.createRemoved[candidate.ID] {
				tasks = append(tasks, candidate)
			}
		}
	}
	children := board.SummarizeChildren(tasks, t.ID, b.cfg, false)
	board.SelectChildProperties(&children, tasks, propertyViewKeys(b.cfg))
	return children
}

// treeRows lays out the ancestry tree of t and returns the index of its own row.
func (b *Board) treeRows(t *task.Task, children board.ChildSummary, editing bool) (rows []treeRow, current int) {
	// Keep at least half of the width for the text of deeply nested tasks.
	maxIndent := max(b.width-relationGutter, 0) / 2 / treeIndent * treeIndent
	level := 0
	add := func(id int, branch, text string) {
		row := treeRow{id: id, text: text}
		if level > 0 {
			row.indent = min((level-1)*treeIndent, maxIndent)
			row.branch = branch
		}
		rows = append(rows, row)
	}

	path := b.hierarchyIndex().ancestors(t)
	if path.marker != "" {
		add(0, "", path.marker)
		level++
	}
	inPath := map[int]bool{t.ID: true}
	for _, ancestor := range path.tasks {
		inPath[ancestor.ID] = true
		id := 0
		if !editing && b.activeTask(ancestor.ID) != nil {
			id = ancestor.ID
		}
		add(id, treeLast, fmt.Sprintf("#%d [%s] %s", ancestor.ID, ancestor.Status, ancestor.Title))
		level++
	}
	current = len(rows)
	if t.ID == 0 {
		add(0, treeLast, fmt.Sprintf("[%s] %s", t.Status, t.Title))
	} else {
		add(0, treeLast, fmt.Sprintf("#%d [%s] %s (current)", t.ID, t.Status, t.Title))
	}
	level++
	for i, child := range children.Children {
		branch := treeBranch
		if i == len(children.Children)-1 {
			branch = treeLast
		}
		id := child.ID
		// A malformed cycle can put one task in both the ancestor path and
		// direct children. Keep the row, with one focus stop per task ID.
		if editing || inPath[id] && b.activeTask(id) != nil {
			id = 0
		}
		text := fmt.Sprintf("#%d [%s] %s", child.ID, child.Status, child.Title)
		if tokens := output.PropertyTokens(child.PropertyKeys, child.Properties, 0); len(tokens) > 0 {
			text += " (" + strings.Join(tokens, " ") + ")"
		}
		add(id, branch, text)
	}
	return rows, current
}

// appendTreeRow adds a row, wrapping its text next to the branch. Without a
// gutter function, the gutter marks the row of the focused task.
func (d *detailDocument) appendTreeRow(row treeRow, width, focusID int, gutter func(line int) string) {
	if gutter == nil {
		gutter = func(line int) string {
			if line == 0 && row.id != 0 && row.id == focusID {
				return "> "
			}
			return "  "
		}
	}
	indent := strings.Repeat(" ", row.indent)
	prefix := indent + row.branch
	rest := strings.Repeat(" ", lipgloss.Width(prefix))
	if row.branch == treeBranch {
		rest = indent + treeTrunk
	}
	start := len(d.lines)
	textWidth := max(width-relationGutter-lipgloss.Width(prefix), 1)
	for i, line := range strings.Split(ansi.Wrap(row.text, textWidth, ""), "\n") {
		if row.id != 0 {
			line = lipgloss.NewStyle().Underline(true).Render(line)
		}
		d.lines = append(d.lines, ansi.Truncate(gutter(i)+prefix+line, max(width, 1), ""))
		prefix = rest
	}
	if row.id != 0 {
		d.relations = append(d.relations, relationSpan{taskID: row.id, start: start, end: len(d.lines)})
	}
}

func (d detailDocument) relation(id int) *relationSpan {
	for i := range d.relations {
		if d.relations[i].taskID == id {
			return &d.relations[i]
		}
	}
	return nil
}

func (b *Board) focusRelation(reverse bool) {
	if b.detailTask == nil {
		return
	}
	doc := b.detailDocument(b.detailTask)
	if len(doc.relations) == 0 {
		b.detailFocusID = 0
		return
	}
	idx := -1
	for i, relation := range doc.relations {
		if relation.taskID == b.detailFocusID {
			idx = i
			break
		}
	}
	if reverse {
		if idx < 0 {
			idx = 0
		}
		idx = (idx + len(doc.relations) - 1) % len(doc.relations)
	} else {
		idx = (idx + 1) % len(doc.relations)
	}
	relation := doc.relations[idx]
	b.detailFocusID = relation.taskID
	viewHeight := b.detailViewportHeight(len(doc.lines))
	if relation.end-relation.start > viewHeight || relation.start < b.detailScrollOff {
		b.detailScrollOff = relation.start
	} else if relation.end > b.detailScrollOff+viewHeight {
		b.detailScrollOff = relation.end - viewHeight
	}
	b.clampDetailScroll()
}

func (b *Board) openRelation(id int) {
	if b.detailTask == nil || id == b.detailTask.ID {
		return
	}
	target := b.activeTask(id)
	if target == nil || b.detailDocument(b.detailTask).relation(id) == nil {
		return
	}
	b.clampDetailScroll()
	b.detailHistory = append(b.detailHistory, detailFrame{
		taskID: b.detailTask.ID, scrollOff: b.detailScrollOff, focusID: id,
	})
	b.detailTask = target
	b.detailScrollOff = 0
	b.detailFocusID = 0
	b.invalidatePointerState()
}

func (b *Board) backDetail() {
	for len(b.detailHistory) > 0 {
		last := len(b.detailHistory) - 1
		frame := b.detailHistory[last]
		b.detailHistory = b.detailHistory[:last]
		if t := b.activeTask(frame.taskID); t != nil {
			b.detailTask = t
			b.detailScrollOff = frame.scrollOff
			b.detailFocusID = frame.focusID
			b.refreshDetailFocus()
			b.invalidatePointerState()
			return
		}
	}
	b.closeDetail()
}

func (b *Board) closeDetail() {
	b.view = viewBoard
	b.detailTask = nil
	b.detailScrollOff = 0
	b.detailFocusID = 0
	b.detailHistory = nil
	if b.detailOriginID != 0 {
		b.selectTaskByID(b.detailOriginID)
	}
	b.detailOriginID = 0
	b.invalidatePointerState()
}

func (b *Board) refreshDetailFocus() {
	if b.detailTask != nil && b.detailDocument(b.detailTask).relation(b.detailFocusID) == nil {
		b.detailFocusID = 0
	}
	b.clampDetailScroll()
}

func (b *Board) detailViewportHeight(lineCount int) int {
	if height := b.height - detailChrome; height > 0 {
		return height
	}
	return max(lineCount, 1)
}
