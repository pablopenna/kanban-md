package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/antopolskiy/kanban-md/internal/config"
	"github.com/antopolskiy/kanban-md/internal/task"
)

func formTestBoard(width, height int, target *task.Task, others ...*task.Task) *Board {
	b := &Board{cfg: config.NewDefault("Form"), width: width, height: height}
	b.unfilteredTasks = append([]*task.Task{target}, others...)
	return b
}

func TestTaskForm_KeepsDetailLayout(t *testing.T) {
	parent := 2
	target := &task.Task{
		ID: 1, Title: "Target", Status: dragStatusTodo, Priority: "high", Class: "standard", Assignee: "sam",
		Tags: []string{"one"}, DependsOn: []int{7}, Estimate: "4h", ClaimedBy: "agent",
		Blocked: true, BlockReason: "waiting", Parent: &parent, Body: "First line\n\nSecond line",
	}
	b := formTestBoard(80, 60, target,
		&task.Task{ID: 2, Title: "Parent", Status: dragStatusTodo},
		&task.Task{ID: 3, Title: "Child", Status: dragStatusTodo, Parent: &target.ID})

	b.detailTask = target
	details := strings.Split(b.viewDetail(), "\n")
	b.startEdit(target)
	form := strings.Split(b.viewCreateForm(), "\n")

	for _, want := range []string{
		"Target", "Status:", "Class:", "Assignee:", "Depends on:", "Estimate:", "Created:", "Updated:", "Claimed:",
		"Tags:", "Priority:", "BLOCKED: waiting", "Ancestry", "#2 [todo] Parent", "Children", "#3 [todo] Child",
		"Body", "First line", "Second line",
	} {
		row := func(lines []string) int {
			for i, line := range lines {
				if strings.Contains(line, want) {
					return i
				}
			}
			return -1
		}
		if got, wantRow := row(form), row(details); got != wantRow || got < 0 {
			t.Errorf("%q is on line %d of the form and line %d of the details", want, got, wantRow)
		}
	}
	if t.Failed() {
		t.Logf("details:\n%s\nform:\n%s", strings.Join(details, "\n"), strings.Join(form, "\n"))
	}
}

func TestTaskForm_KeepsBodiesLongerThanTextareaDefault(t *testing.T) {
	var lines []string
	for i := range 150 {
		lines = append(lines, fmt.Sprintf("line %d", i))
	}
	body := strings.Join(lines, "\n")
	target := &task.Task{ID: 1, Title: "Long", Status: dragStatusTodo, Body: body}
	b := formTestBoard(80, 24, target)
	b.startEdit(target)
	if got := b.createBodyInput.Value(); got != body {
		t.Fatalf("body has %d lines, want %d", strings.Count(got, "\n")+1, len(lines))
	}

	b.createStep = stepBody
	b.focusCreateField()
	if v := b.viewCreateForm(); !strings.Contains(v, "line 149") {
		t.Fatalf("end of the body is not visible:\n%s", v)
	}
	for range 149 {
		b.handleCreateKey(tea.KeyMsg{Type: tea.KeyUp})
		b.viewCreateForm()
	}
	if v := b.viewCreateForm(); !strings.Contains(v, "▸ line 0") {
		t.Fatalf("start of the body is not visible:\n%s", v)
	}
}

func TestTaskForm_BodyNeverScrollsInternally(t *testing.T) {
	for _, width := range []int{12, 23, 40, 41, 80} {
		target := &task.Task{ID: 1, Title: "Wrap", Status: dragStatusTodo, Body: "FIRST"}
		b := formTestBoard(width, 0, target)
		b.startEdit(target)
		b.createStep = stepBody
		b.focusCreateField()
		inputs := []string{" word", " longerword", "\nx\n\ny", strings.Repeat("z", 90), " 日本語テキスト"}
		for i := range 40 {
			text := inputs[i%len(inputs)]
			b.handleCreateKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(text), Paste: true})
			b.handleCreateKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("~")})
			v := b.viewCreateForm()
			if !strings.Contains(v, "▸ FIRST") {
				t.Fatalf("width %d, step %d: first body line scrolled away:\n%s", width, i, v)
			}
			// The cursor follows the last typed mark, on the reported row or
			// at the end of the previous one when the text fills it.
			doc := b.taskDocument(target, true)
			last := -1
			for row, line := range doc.lines {
				if strings.Contains(line, "~") {
					last = row
				}
			}
			if doc.focus.cursor != last && doc.focus.cursor != last+1 {
				t.Fatalf("width %d, step %d: cursor on line %d, text ends on %d", width, i, doc.focus.cursor, last)
			}
			b.handleCreateKey(tea.KeyMsg{Type: tea.KeyBackspace})
		}
	}
}

func TestTaskForm_FitsWithErrorAndRelations(t *testing.T) {
	target := &task.Task{ID: 1, Title: "Many", Status: dragStatusTodo, Body: "text"}
	var children []*task.Task
	for i := range 30 {
		children = append(children, &task.Task{ID: i + 2, Title: "Child", Status: dragStatusTodo, Parent: &target.ID})
	}
	for _, size := range [][2]int{{80, 24}, {30, 8}, {20, 3}, {12, 1}} {
		b := formTestBoard(size[0], size[1], target, children...)
		b.startEdit(target)
		b.err = fmt.Errorf("saving: %s", strings.Repeat("long reason ", 5))
		for range stepCount {
			v := b.viewCreateForm()
			if !strings.ContainsAny(v, "▸┃") {
				t.Errorf("%v: focused field %d is not visible:\n%s", size, b.createStep, v)
			}
			if h, w := lipgloss.Height(v), lipgloss.Width(v); h > size[1] || w > size[0] {
				t.Errorf("%v: form takes %dx%d", size, w, h)
			}
			b.handleCreateKey(tea.KeyMsg{Type: tea.KeyTab})
		}
	}
}
