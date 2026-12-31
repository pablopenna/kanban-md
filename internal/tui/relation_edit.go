package tui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/antopolskiy/kanban-md/internal/board"
	"github.com/antopolskiy/kanban-md/internal/task"
)

// relationPrompt is the task ID being asked for in the ancestry section.
type relationPrompt int

const (
	promptNone relationPrompt = iota
	promptParent
	promptRemoveChild
)

// removeParentID is entered instead of a task ID to leave a task without parent.
const removeParentID = -1

func (p relationPrompt) label() string {
	if p == promptParent {
		return fmt.Sprintf("Enter id of new parent. Use %d to remove the parent:", removeParentID)
	}
	return "Enter id of the child to remove:"
}

// handleAncestryKey handles the shortcuts of the focused ancestry section.
func (b *Board) handleAncestryKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "p":
		b.openRelationPrompt(promptParent)
	case "r":
		b.openRelationPrompt(promptRemoveChild)
	case "c":
		b.startCreateChild()
	}
	return b, nil
}

// startCreateChild opens the create form for a child of the edited task, whose
// own form is kept to return to it.
func (b *Board) startCreateChild() {
	editForm := b.createForm
	parent := b.createEditID
	b.startCreate(b.cfg.Defaults.Status, &parent)
	b.createReturn = &editForm
}

func (b *Board) openRelationPrompt(prompt relationPrompt) {
	b.relationPrompt = prompt
	b.relationInput = textinput.New()
	b.relationInput.Prompt = ""
	b.relationInput.Focus()
	b.applyCreateInputLayout()
}

func (b *Board) closeRelationPrompt() {
	b.relationPrompt = promptNone
	b.relationInput.Blur()
}

// handleRelationPromptKey handles a key while an ID is being entered. Keys that
// move the focus close the prompt and are left to the form.
func (b *Board) handleRelationPromptKey(msg tea.KeyMsg) (tea.Cmd, bool) {
	if b.relationPrompt == promptNone {
		return nil, false
	}
	switch msg.String() {
	case keyEsc:
		b.closeRelationPrompt()
		return nil, true
	case keyEnter:
		// An ID that cannot be used changes nothing, so it can be corrected.
		if b.applyRelationPrompt() {
			b.closeRelationPrompt()
		}
		return nil, true
	case keyTab, keyShiftTab:
		b.closeRelationPrompt()
		return nil, false
	}
	return b.applyCreateTextInput(msg, &b.relationInput), true
}

// applyRelationPrompt applies the entered ID to the draft and reports whether it
// was valid.
func (b *Board) applyRelationPrompt() bool {
	id, err := strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(b.relationInput.Value()), "#"))
	if err != nil {
		return false
	}
	if b.relationPrompt == promptRemoveChild {
		if !b.isFormChild(b.hierarchyIndex().byID[id]) {
			return false
		}
		if b.createRemoved == nil {
			b.createRemoved = make(map[int]bool)
		}
		b.createRemoved[id] = true
		return true
	}
	if id == removeParentID {
		b.createParent = nil
		b.createParentSet = true
		return true
	}
	if !b.validParent(id) {
		return false
	}
	b.createParent = &id
	b.createParentSet = true
	return true
}

// validParent reports whether the edited task can be placed under id. The task
// is saved before its removed children, so they still count as descendants.
func (b *Board) validParent(id int) bool {
	byID := b.hierarchyIndex().byID
	if byID[id] == nil {
		return false
	}
	tasks := make([]*task.Task, 0, len(byID))
	for _, t := range byID {
		tasks = append(tasks, t)
	}
	return board.ParentCyclePath(tasks, b.createEditID, id) == nil
}

// isFormChild reports whether t is a child of the edited task in the draft.
func (b *Board) isFormChild(t *task.Task) bool {
	return t != nil && t.ID != b.createEditID && t.Parent != nil && *t.Parent == b.createEditID &&
		!b.createRemoved[t.ID]
}

// detachRemovedChildren writes the removals of the draft. Tasks that are no
// longer children of the edited one are left alone.
func (b *Board) detachRemovedChildren() error {
	editID := b.createEditID
	ids := make([]int, 0, len(b.createRemoved))
	for id := range b.createRemoved {
		t := b.hierarchyIndex().byID[id]
		if t != nil && t.Parent != nil && *t.Parent == editID {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	sort.Ints(ids)

	var failed error
	for _, id := range ids {
		_, err := board.Edit(b.cfg, id, tuiClaimant(), false, func(t *task.Task) (bool, error) {
			// It may have been moved to another parent since it was loaded.
			if t.Parent != nil && *t.Parent == editID {
				t.Parent = nil
			}
			return true, nil
		}, b.now())
		if err != nil && failed == nil {
			failed = fmt.Errorf("removing child #%d: %w", id, err)
		}
	}
	b.loadTasks()
	b.selectTaskByID(editID)
	return failed
}
