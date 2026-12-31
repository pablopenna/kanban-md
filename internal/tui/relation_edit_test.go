package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/antopolskiy/kanban-md/internal/config"
	"github.com/antopolskiy/kanban-md/internal/task"
)

// relationEditTasks is a chain 1 > 2 > {3, 4}, with 3 > 5, and an unrelated 6.
func relationEditTasks() []*task.Task {
	return []*task.Task{
		{ID: 1, Title: "Root", Status: dragStatusTodo},
		{ID: 2, Title: "Middle", Status: dragStatusTodo, Parent: parentID(1)},
		{ID: 3, Title: "First", Status: dragStatusTodo, Parent: parentID(2)},
		{ID: 4, Title: "Second", Status: dragStatusTodo, Parent: parentID(2)},
		{ID: 5, Title: "Deep", Status: dragStatusTodo, Parent: parentID(3)},
		{ID: 6, Title: "Other", Status: dragStatusTodo},
	}
}

// editAncestry opens the form of a task with the ancestry section focused.
func editAncestry(t *testing.T, id int) (*Board, *config.Config) {
	t.Helper()
	b, cfg := newWorkflowBoard(t, relationEditTasks())
	cfg.NextID = 7
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	b.selectTaskByID(id)
	b.handleEditStart()
	for b.createStep != stepAncestry {
		imageKey(b, tea.KeyTab)
	}
	return b, cfg
}

func enterRelationID(b *Board, shortcut, id string) {
	workflowKey(b, shortcut)
	workflowKey(b, id)
	imageKey(b, tea.KeyEnter)
}

// requireParent checks the stored parent of a task; 0 means none.
func requireParent(t *testing.T, cfg *config.Config, id, want int) {
	t.Helper()
	path, err := task.FindByID(cfg.TasksPath(), id)
	if err != nil {
		t.Fatal(err)
	}
	tk, err := task.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	got := 0
	if tk.Parent != nil {
		got = *tk.Parent
	}
	if got != want {
		t.Errorf("parent of #%d = %d, want %d", id, got, want)
	}
}

func requireTree(t *testing.T, b *Board, want ...string) {
	t.Helper()
	if v := b.View(); !strings.Contains(v, strings.Join(want, "\n")) {
		t.Fatalf("missing tree:\n%s\n\ngot:\n%s", strings.Join(want, "\n"), v)
	}
}

func TestAncestryTree_Details(t *testing.T) {
	b, _ := newWorkflowBoard(t, relationEditTasks())
	b.selectTaskByID(2)
	b.handleEnter()
	requireTree(t, b,
		"Ancestry · Children (0/2 done)",
		"  #1 [todo] Root",
		"  └─ #2 [todo] Middle (current)",
		"     ├─ #3 [todo] First",
		"     └─ #4 [todo] Second")

	b.closeDetail()
	b.selectTaskByID(6)
	b.handleEnter()
	if v := b.View(); strings.Contains(v, "Ancestry") {
		t.Errorf("a task without relations shows a tree:\n%s", v)
	}
}

func TestAncestryTree_WrapsAndCapsIndent(t *testing.T) {
	var tasks []*task.Task
	for id := 1; id <= 40; id++ {
		tk := &task.Task{ID: id, Title: "Some long title", Status: dragStatusTodo}
		if id > 1 {
			tk.Parent = parentID(id - 1)
		}
		tasks = append(tasks, tk)
	}
	tasks = append(tasks, &task.Task{ID: 41, Title: "Last", Status: dragStatusTodo, Parent: parentID(39)})
	b := formTestBoard(30, 24, tasks[38], append(tasks[:38:38], tasks[39:]...)...)
	doc := b.detailDocument(tasks[38])
	text := strings.Join(doc.lines, "\n")
	if want := "├─ #40 [todo]\n              │  Some long"; !strings.Contains(text, want) {
		t.Errorf("child is not wrapped next to its branch:\n%s", text)
	}
	_, tree, _ := strings.Cut(text, "Ancestry")
	if w := lipgloss.Width(tree); w > 30 {
		t.Errorf("tree is %d cells wide", w)
	}
}

func TestAncestryEdit_Parent(t *testing.T) {
	for _, tt := range []struct {
		task, want int
		input      string
		applied    bool
	}{
		{2, 6, "6", true},
		{2, 6, "#6", true},
		{2, 0, "-1", true},
		{6, 0, "-1", true},
		{2, 1, "2", false},
		{2, 1, "5", false}, // descendant
		{2, 1, "99", false},
		{2, 1, "0", false},
		{2, 1, "-2", false},
		{2, 1, "abc", false},
		{2, 1, "", false},
	} {
		t.Run(fmt.Sprintf("%d to %q", tt.task, tt.input), func(t *testing.T) {
			b, cfg := editAncestry(t, tt.task)
			enterRelationID(b, "p", tt.input)
			if closed := b.relationPrompt == promptNone; closed != tt.applied || b.err != nil {
				t.Fatalf("prompt closed = %v, want %v; err = %v", closed, tt.applied, b.err)
			}
			if !tt.applied {
				imageKey(b, tea.KeyEscape)
			}
			imageKey(b, tea.KeyEnter)
			if b.view != viewBoard {
				t.Fatalf("form not saved:\n%s", b.View())
			}
			requireParent(t, cfg, tt.task, tt.want)
		})
	}
}

func TestAncestryEdit_PromptAndDraft(t *testing.T) {
	b, cfg := editAncestry(t, 2)
	workflowKey(b, "p")
	if v := b.View(); !strings.Contains(v, "Enter id of new parent. Use -1 to remove the parent") ||
		!strings.Contains(v, "enter:apply  esc:back") {
		t.Fatalf("prompt not shown:\n%s", v)
	}
	workflowKey(b, "6")
	imageKey(b, tea.KeyEnter)
	requireTree(t, b, "▸ #6 [todo] Other", "┃ └─ #2 [todo] Middle (current)")
	requireParent(t, cfg, 2, 1)

	// Leaving the prompt keeps the form; canceling the form drops the draft.
	workflowKey(b, "r")
	imageKey(b, tea.KeyEscape)
	if b.view != viewCreate || b.relationPrompt != promptNone {
		t.Fatal("Esc should only close the prompt")
	}
	imageKey(b, tea.KeyEscape)
	if b.view != viewBoard {
		t.Fatal("Esc should close the form")
	}
	requireParent(t, cfg, 2, 1)

	b.handleEditStart()
	if b.createParentSet || len(b.createRemoved) != 0 {
		t.Fatal("canceled relations leaked into the next form")
	}
}

func TestAncestryEdit_RemoveChild(t *testing.T) {
	b, cfg := editAncestry(t, 2)
	for _, id := range []string{"1", "5", "6", "2", "99", "x"} { // not children
		enterRelationID(b, "r", id)
		if b.relationPrompt == promptNone || len(b.createRemoved) != 0 {
			t.Fatalf("%q was accepted", id)
		}
		imageKey(b, tea.KeyEscape)
	}
	enterRelationID(b, "r", "3")
	if v := b.View(); strings.Contains(v, "First") || !strings.Contains(v, "└─ #4 [todo] Second") {
		t.Fatalf("draft still shows the child:\n%s", v)
	}
	requireParent(t, cfg, 3, 2)
	imageKey(b, tea.KeyEnter)
	requireParent(t, cfg, 3, 0)
	requireParent(t, cfg, 4, 2)
	requireParent(t, cfg, 5, 3)
	requireParent(t, cfg, 2, 1)
}

func TestAncestryEdit_RemoveClaimedChildKeepsForm(t *testing.T) {
	b, cfg := editAncestry(t, 2)
	claimed := time.Now() // claims expire against the real clock
	changeWorkflowTask(t, cfg, 3, func(tk *task.Task) {
		tk.ClaimedBy = "someone"
		tk.ClaimedAt = &claimed
	})
	enterRelationID(b, "r", "3")
	enterRelationID(b, "r", "4")
	imageKey(b, tea.KeyEnter)
	if v := b.View(); b.view != viewCreate || !strings.Contains(v, "removing child #3") {
		t.Fatalf("error not shown:\n%s", v)
	}
	requireParent(t, cfg, 3, 2)
	requireParent(t, cfg, 4, 0)

	changeWorkflowTask(t, cfg, 3, func(tk *task.Task) { tk.ClaimedBy, tk.ClaimedAt = "", nil })
	imageKey(b, tea.KeyEnter)
	if b.view != viewBoard {
		t.Fatalf("retry failed:\n%s", b.View())
	}
	requireParent(t, cfg, 3, 0)
}

func TestAncestryEdit_CreateChild(t *testing.T) {
	b, cfg := editAncestry(t, 2)
	b.createTitleInput.SetValue("Middle draft")
	workflowKey(b, "c")
	requireTree(t, b, "  #1 [todo] Root", "  └─ #2 [todo] Middle", "     └─ [backlog] (new task)")
	for range stepCount {
		if b.createStep == stepAncestry {
			t.Fatal("ancestry should not be focusable while creating")
		}
		imageKey(b, tea.KeyTab)
	}
	b.createTitleInput.SetValue("Third")
	imageKey(b, tea.KeyEnter)
	requireParent(t, cfg, 7, 2)
	if b.view != viewCreate || b.createEditID != 2 || b.createStep != stepAncestry ||
		b.createTitleInput.Value() != "Middle draft" {
		t.Fatalf("did not return to the draft:\n%s", b.View())
	}
	requireTree(t, b, "┃    └─ #7 [backlog] Third")
	imageKey(b, tea.KeyEnter)
	if got := b.selectedTask(); got == nil || got.ID != 2 || got.Title != "Middle draft" {
		t.Errorf("selected task = %+v", got)
	}
}

func TestAncestryEdit_CancelCreateChild(t *testing.T) {
	for _, key := range []tea.KeyType{tea.KeyEscape, tea.KeyEnter} { // Enter without a title
		b, cfg := editAncestry(t, 2)
		workflowKey(b, "c")
		imageKey(b, key)
		if b.view != viewCreate || b.createEditID != 2 {
			t.Fatalf("did not return to the edit form:\n%s", b.View())
		}
		if _, err := task.FindByID(cfg.TasksPath(), 7); err == nil {
			t.Error("canceled child was created")
		}
		// The next task created from the board is unrelated.
		imageKey(b, tea.KeyEscape)
		b.handleCreateStart()
		b.createTitleInput.SetValue("Loose")
		imageKey(b, tea.KeyEnter)
		requireParent(t, cfg, 7, 0)
	}
}

func TestAncestryEdit_ShortcutsAreTextElsewhere(t *testing.T) {
	b, _ := editAncestry(t, 2)
	imageKey(b, tea.KeyTab) // body
	for _, key := range []string{"p", "r", "c"} {
		workflowKey(b, key)
	}
	if got := b.createBodyInput.Value(); got != "prc" || b.relationPrompt != promptNone {
		t.Errorf("body = %q", got)
	}
}

func TestAncestryEdit_PromptFits(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {30, 8}, {20, 3}, {12, 1}} {
		b, _ := editAncestry(t, 2)
		workflowKey(b, "p")
		workflowKey(b, "42")
		b.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		v := b.View()
		if !strings.Contains(v, "▸ 42") {
			t.Errorf("%v: input is not visible:\n%s", size, v)
		}
		if h, w := lipgloss.Height(v), lipgloss.Width(v); h > size[1] || w > size[0] {
			t.Errorf("%v: form takes %dx%d", size, w, h)
		}
	}
}
