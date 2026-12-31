package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/antopolskiy/kanban-md/internal/config"
	"github.com/antopolskiy/kanban-md/internal/task"
)

const statusFieldActive = "in-progress"

// readFormTask reads task #1 back from disk.
func readFormTask(t *testing.T, cfg *config.Config) *task.Task {
	t.Helper()
	path, err := task.FindByID(cfg.TasksPath(), 1)
	if err != nil {
		t.Fatal(err)
	}
	tk, err := task.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	return tk
}

// editStatus opens the form for the first task and presses right on its status.
func editStatus(b *Board, presses int) {
	b.selectTaskByID(1)
	b.handleEditStart()
	imageKey(b, tea.KeyTab)
	for range presses {
		imageKey(b, tea.KeyRight)
	}
}

func setFormStatus(cfg *config.Config, name string, change func(*config.StatusConfig)) {
	for i := range cfg.Statuses {
		if cfg.Statuses[i].Name == name {
			change(&cfg.Statuses[i])
		}
	}
}

func TestStatusField_SavesLikeAMove(t *testing.T) {
	b, cfg := newWorkflowBoard(t, []*task.Task{{ID: 1, Status: dragStatusBacklog}})
	setFormStatus(cfg, statusFieldActive, func(s *config.StatusConfig) { s.RequireClaim = true })
	editStatus(b, 2)
	if v := b.View(); !strings.Contains(v, "● "+statusFieldActive) || strings.Contains(v, config.ArchivedStatus) {
		t.Fatalf("unexpected status options:\n%s", v)
	}
	imageKey(b, tea.KeyEnter)

	got := readFormTask(t, cfg)
	if got.Status != statusFieldActive || got.Started == nil || got.ClaimedBy != tuiClaimant() || got.ClaimedAt == nil {
		t.Errorf("saved task = %+v", got)
	}
	if selected := b.selectedTask(); selected == nil || selected.ID != 1 {
		t.Error("selection did not follow the task to its new column")
	}
	log, err := os.ReadFile(filepath.Join(cfg.Dir(), "activity.jsonl"))
	if err != nil || !strings.Contains(string(log), `"move"`) {
		t.Errorf("move not logged: %s, %v", log, err)
	}
}

func TestStatusField_WIPLimitKeepsDraft(t *testing.T) {
	b, cfg := newWorkflowBoard(t, []*task.Task{{ID: 1, Status: dragStatusTodo}, {ID: 2, Status: statusFieldActive}})
	cfg.WIPLimits = map[string]int{statusFieldActive: 1}
	editStatus(b, 1)
	imageKey(b, tea.KeyEnter)
	if v := b.View(); b.view != viewCreate || !strings.Contains(v, "● "+statusFieldActive) || !strings.Contains(v, "Error:") {
		t.Fatalf("draft or error lost:\n%s", v)
	}
	if got := readFormTask(t, cfg).Status; got != dragStatusTodo {
		t.Errorf("status = %q", got)
	}
}

func TestStatusField_KeepsExternalMove(t *testing.T) {
	for _, reload := range []bool{true, false} {
		b, cfg := newWorkflowBoard(t, []*task.Task{{ID: 1, Status: dragStatusTodo}})
		editStatus(b, 0)
		path, err := task.FindByID(cfg.TasksPath(), 1)
		if err != nil {
			t.Fatal(err)
		}
		moved := readFormTask(t, cfg)
		moved.Status = statusFieldActive
		if err := task.Write(path, moved); err != nil {
			t.Fatal(err)
		}
		if reload {
			b.Update(ReloadMsg{})
			if v := b.View(); !strings.Contains(v, "● "+statusFieldActive) {
				t.Errorf("external move not shown:\n%s", v)
			}
		}
		imageKey(b, tea.KeyEnter)
		if got := readFormTask(t, cfg).Status; got != statusFieldActive {
			t.Errorf("reload %v: external move reverted to %q", reload, got)
		}
	}
}

func TestStatusField_KeepsUnknownStatus(t *testing.T) {
	b, cfg := newWorkflowBoard(t, nil)
	b.handleCreateStart()
	b.createStatus = "removed"
	b.createStep = stepStatus
	imageKey(b, tea.KeyLeft)
	if b.createStatus != "removed" {
		t.Errorf("status changed to %q", b.createStatus)
	}
	imageKey(b, tea.KeyRight)
	if want := cfg.BoardStatuses()[0]; b.createStatus != want {
		t.Errorf("status = %q, want %q", b.createStatus, want)
	}
}

func TestStatusField_CreatesInSelectedStatus(t *testing.T) {
	b, cfg := newWorkflowBoard(t, nil)
	b.handleCreateStart()
	b.createTitleInput.SetValue("Created")
	b.createStatus = dragStatusTodo
	b.createStep = stepStatus
	imageKey(b, tea.KeyRight)
	imageKey(b, tea.KeyEnter)
	if got := readFormTask(t, cfg).Status; got != statusFieldActive {
		t.Errorf("status = %q", got)
	}
}
