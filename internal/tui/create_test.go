package tui_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/antopolskiy/kanban-md/internal/config"
	"github.com/antopolskiy/kanban-md/internal/task"
	"github.com/antopolskiy/kanban-md/internal/tui"
)

func TestCreate_DialogOpensAndCloses(t *testing.T) {
	b, _ := setupTestBoard(t)

	// Press 'c' to open create dialog.
	b = sendKey(b, "c")
	v := b.View()
	if !containsStr(v, "Create task:") {
		t.Error("expected create dialog, got:", v[:min(len(v), 200)])
	}

	// Press esc to cancel.
	b = sendSpecialKey(b, tea.KeyEscape)
	v = b.View()
	if containsStr(v, "Create task:") {
		t.Error("expected board view after esc, but create dialog is still showing")
	}
}

func TestCreate_TypesTitle(t *testing.T) {
	b, _ := setupTestBoard(t)

	b = sendKey(b, "c")
	b = typeText(b, "New task")

	v := b.View()
	if !containsStr(v, "New task") {
		t.Error("expected typed title in dialog")
	}
}

func TestCreate_BackspaceDeletesCharacter(t *testing.T) {
	b, _ := setupTestBoard(t)

	b = sendKey(b, "c")
	// Type "AB" then backspace.
	for _, ch := range "AB" {
		m, _ := b.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{ch}})
		b = m.(*tui.Board)
	}
	b = sendSpecialKey(b, tea.KeyBackspace)

	v := b.View()
	// Should show "A" not "AB".
	if containsStr(v, "AB") {
		t.Error("backspace should have deleted the last character")
	}
}

func TestCreate_BackspaceAliasDeletesCharacter(t *testing.T) {
	b, _ := setupTestBoard(t)

	b = sendKey(b, "c")
	// Type "AB" then simulate a terminal backspace key as ctrl+h.
	for _, ch := range "AB" {
		m, _ := b.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{ch}})
		b = m.(*tui.Board)
	}
	b = sendSpecialKey(b, tea.KeyCtrlH)

	v := b.View()
	// Should show "A" not "AB".
	if containsStr(v, "AB") {
		t.Error("backspace alias should have deleted the last character")
	}
}

// typeText sends each character as a rune key to the board.
func typeText(b *tui.Board, text string) *tui.Board {
	for _, ch := range text {
		m, _ := b.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{ch}})
		b = m.(*tui.Board)
	}
	return b
}

func TestCreate_EnterCreatesFromTitleStep(t *testing.T) {
	b, cfg := setupTestBoard(t)

	// Navigate to todo column (l once from backlog).
	b = sendKey(b, "l")

	// Open create dialog.
	b = sendKey(b, "c")

	// Type task title and Enter to create immediately.
	b = typeText(b, "My new task")
	b = sendSpecialKey(b, tea.KeyEnter)

	// Board should be back to normal view with the new task visible.
	v := b.View()
	if !containsStr(v, "My new task") {
		t.Error("expected new task in board view")
	}

	// Verify the task file was created.
	entries, err := os.ReadDir(cfg.TasksPath())
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range entries {
		if containsStr(e.Name(), "my-new-task") {
			found = true
			break
		}
	}
	if !found {
		t.Error("expected task file to be created in tasks directory")
	}
}

func TestCreate_FullWizardCreatesTask(t *testing.T) {
	b, cfg := setupTestBoard(t)

	// Navigate to todo column.
	b = sendKey(b, "l")

	// Open create dialog.
	b = sendKey(b, "c")

	// Step 1: Title.
	if !formFocused(b.View(), sectionTitle) {
		t.Fatal("expected step 1 (Title)")
	}
	b = typeText(b, "Wizard task")
	b = sendSpecialKey(b, tea.KeyTab) // advance to status

	// Step 2: Status, preselected from the column.
	if !formFocused(b.View(), sectionStatus) {
		t.Fatal("expected step 2 (Status)")
	}
	b = sendSpecialKey(b, tea.KeyTab) // advance to tags

	// Step 3: Tags.
	if !formFocused(b.View(), sectionTags) {
		t.Fatal("expected step 3 (Tags)")
	}
	b = typeText(b, "test,wizard")
	b = sendSpecialKey(b, tea.KeyTab) // advance to priority

	// Step 4: Priority.
	if !formFocused(b.View(), sectionPriority) {
		t.Fatal("expected step 4 (Priority)")
	}
	b = sendKey(b, "j")               // move to next priority
	b = sendSpecialKey(b, tea.KeyTab) // advance to body

	// Step 5: Body.
	if !formFocused(b.View(), sectionBody) {
		t.Fatal("expected step 5 (Body)")
	}
	b = typeText(b, "Task description")
	b = sendSpecialKey(b, tea.KeyEnter) // create

	// Board should show the new task.
	v := b.View()
	if !containsStr(v, "Wizard task") {
		t.Error("expected new task in board view")
	}

	// Verify file was created.
	entries, err := os.ReadDir(cfg.TasksPath())
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range entries {
		if containsStr(e.Name(), "wizard-task") {
			found = true
			break
		}
	}
	if !found {
		t.Error("expected task file to be created in tasks directory")
	}
}

func TestCreate_TabAdvancesToStatusStep(t *testing.T) {
	b, _ := setupTestBoard(t)

	b = sendKey(b, "c")
	b = typeText(b, "Some title")
	b = sendSpecialKey(b, tea.KeyTab)

	v := b.View()
	if !formFocused(v, sectionStatus) {
		t.Error("expected status step after Tab on title")
	}
}

func TestCreate_EmptyTitleCancels(t *testing.T) {
	b, cfg := setupTestBoard(t)

	initialCount := countTaskFiles(t, cfg.TasksPath())

	// Open and immediately press enter (empty title).
	b = sendKey(b, "c")
	b = sendSpecialKey(b, tea.KeyEnter)

	// Should be back at board with no new task.
	v := b.View()
	if containsStr(v, "Create task:") {
		t.Error("expected board view after empty enter")
	}

	if got := countTaskFiles(t, cfg.TasksPath()); got != initialCount {
		t.Errorf("task count changed: %d -> %d, empty title should not create", initialCount, got)
	}
}

func TestCreate_UsesCurrentColumnStatus(t *testing.T) {
	b, _ := setupTestBoard(t)

	// Navigate to in-progress column (l twice from backlog).
	b = sendKey(b, "l") // todo
	b = sendKey(b, "l") // in-progress

	// Open create dialog — should show "in-progress" in the prompt.
	b = sendKey(b, "c")
	v := b.View()
	if !containsStr(v, "in-progress") {
		t.Error("expected 'in-progress' in create dialog")
	}
}

func TestCreate_NextIDIncrements(t *testing.T) {
	b, cfg := setupTestBoard(t)

	initialNextID := cfg.NextID

	// Create a task using Enter to finish immediately from title.
	b = sendKey(b, "c")
	b = typeText(b, "Increment test")
	_ = sendSpecialKey(b, tea.KeyEnter)

	// Reload config and check NextID incremented.
	reloaded, err := config.Load(cfg.Dir())
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.NextID != initialNextID+1 {
		t.Errorf("NextID = %d, want %d", reloaded.NextID, initialNextID+1)
	}
}

func TestCreate_SpaceInTitle(t *testing.T) {
	b, _ := setupTestBoard(t)

	b = sendKey(b, "c")
	b = typeText(b, "hello world")

	v := b.View()
	if !containsStr(v, "hello world") {
		t.Error("expected 'hello world' in dialog")
	}
}

func TestCreate_TitleInputWraps(t *testing.T) {
	b, _ := setupTestBoard(t)
	b = sendKey(b, "c")
	b = typeText(b, "This title keeps typing forever")

	if !containsStr(b.View(), "This title keeps typing forever") {
		t.Error("expected typed title in dialog")
	}
}

func TestCreate_BodyInputWraps(t *testing.T) {
	b, cfg := setupTestBoard(t)
	b = sendKey(b, "c")
	b = typeText(b, "Body wrap test")
	b = focusBody(b)
	b = typeText(b, "Body text should display across a narrow textarea")

	_, _ = b.Update(tea.KeyMsg{Type: tea.KeyEnter})

	tasks, err := task.ReadAll(cfg.TasksPath())
	if err != nil {
		t.Fatalf("reading tasks: %v", err)
	}
	var createdTask *task.Task
	for _, tk := range tasks {
		if tk.Title == "Body wrap test" {
			createdTask = tk
			break
		}
	}
	if createdTask == nil {
		t.Fatalf("expected task with title %q to be created", "Body wrap test")
	} else if !strings.Contains(createdTask.Body, "Body text should display across a narrow textarea") {
		t.Error("expected typed body text in created task")
	}
}

func TestCreate_StatusBarShowsCreateHint(t *testing.T) {
	b, _ := setupTestBoard(t)
	v := b.View()
	if !containsStr(v, "create") {
		t.Error("expected 'create' in status bar")
	}
}

func TestCreate_ShiftTabNavigatesBack(t *testing.T) {
	b, _ := setupTestBoard(t)

	b = sendKey(b, "c")
	b = typeText(b, "Title")
	b = sendSpecialKey(b, tea.KeyTab) // → status

	v := b.View()
	if !formFocused(v, sectionStatus) {
		t.Fatal("expected status step")
	}

	// Shift+Tab back to title.
	m, _ := b.Update(tea.KeyMsg{Type: tea.KeyShiftTab})
	b = m.(*tui.Board)

	v = b.View()
	if !formFocused(v, sectionTitle) {
		t.Error("expected title step after shift+tab")
	}
	// Title should still be preserved.
	if !containsStr(v, "Title") {
		t.Error("expected title text preserved after navigating back")
	}
}

func TestCreate_PrioritySelection(t *testing.T) {
	b, _ := setupTestBoard(t)

	b = sendKey(b, "c")
	b = typeText(b, "Priority test")
	b = sendSpecialKey(b, tea.KeyTab) // → status
	b = sendSpecialKey(b, tea.KeyTab) // → tags
	b = sendSpecialKey(b, tea.KeyTab) // → priority

	v := b.View()
	if !formFocused(v, sectionPriority) {
		t.Fatal("expected priority step")
	}
	// Should show priority options.
	if !containsStr(v, "low") {
		t.Error("expected 'low' in priority options")
	}
	if !containsStr(v, "high") {
		t.Error("expected 'high' in priority options")
	}
}

func TestCreate_EscCancelsFromAnyStep(t *testing.T) {
	b, cfg := setupTestBoard(t)
	initialCount := countTaskFiles(t, cfg.TasksPath())

	// Open wizard, advance to body step, then cancel.
	b = sendKey(b, "c")
	b = typeText(b, "Cancel test")
	b = focusBody(b)
	b = sendSpecialKey(b, tea.KeyEscape)

	v := b.View()
	if containsStr(v, "Create task:") {
		t.Error("expected board view after esc from body step")
	}

	if got := countTaskFiles(t, cfg.TasksPath()); got != initialCount {
		t.Errorf("task count changed: %d -> %d, cancel should not create", initialCount, got)
	}
}

func TestCreate_FullWizardTaskHasCorrectFields(t *testing.T) {
	b, cfg := setupTestBoard(t)

	b = sendKey(b, "c")

	// Title.
	b = typeText(b, "Field test")
	b = sendSpecialKey(b, tea.KeyTab) // → status
	b = sendSpecialKey(b, tea.KeyTab) // → tags

	// Tags.
	b = typeText(b, "backend, api")
	b = sendSpecialKey(b, tea.KeyTab) // → priority

	// Priority: default is medium (index 1). Move down to high (index 2).
	b = sendKey(b, "j")
	b = sendSpecialKey(b, tea.KeyTab) // → body

	// Body.
	b = typeText(b, "Description here")
	_ = sendSpecialKey(b, tea.KeyEnter) // create

	// Read the created task and verify fields.
	entries, err := os.ReadDir(cfg.TasksPath())
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if containsStr(e.Name(), "field-test") {
			tk, err := task.Read(filepath.Join(cfg.TasksPath(), e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			if tk.Title != "Field test" {
				t.Errorf("title = %q, want %q", tk.Title, "Field test")
			}
			if tk.Body != "Description here\n" {
				t.Errorf("body = %q, want %q", tk.Body, "Description here\n")
			}
			if tk.Priority != "high" {
				t.Errorf("priority = %q, want %q", tk.Priority, "high")
			}
			if len(tk.Tags) != 2 || tk.Tags[0] != "backend" || tk.Tags[1] != "api" {
				t.Errorf("tags = %v, want [backend api]", tk.Tags)
			}
			return
		}
	}
	t.Error("task file not found")
}

func TestCreate_EnterCreatesFromBodyStep(t *testing.T) {
	b, cfg := setupTestBoard(t)

	b = sendKey(b, "c")
	b = typeText(b, "Quick create")
	b = focusBody(b)
	b = typeText(b, "Some body")
	b = sendSpecialKey(b, tea.KeyEnter) // create from body step

	v := b.View()
	if !containsStr(v, "Quick create") {
		t.Error("expected task in board after enter from body step")
	}

	// Verify body was saved.
	entries, err := os.ReadDir(cfg.TasksPath())
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if containsStr(e.Name(), "quick-create") {
			tk, err := task.Read(filepath.Join(cfg.TasksPath(), e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			if tk.Body != "Some body\n" {
				t.Errorf("body = %q, want %q", tk.Body, "Some body\n")
			}
			return
		}
	}
	t.Error("task file not found")
}

func TestCreate_EnterCreatesFromPriorityStep(t *testing.T) {
	b, cfg := setupTestBoard(t)

	b = sendKey(b, "c")
	b = typeText(b, "Priority create")
	b = sendSpecialKey(b, tea.KeyTab)   // → status
	b = sendSpecialKey(b, tea.KeyTab)   // → tags
	b = sendSpecialKey(b, tea.KeyTab)   // → priority
	b = sendKey(b, "j")                 // select next priority
	b = sendSpecialKey(b, tea.KeyEnter) // create from priority step

	v := b.View()
	if !containsStr(v, "Priority create") {
		t.Error("expected task in board after enter from priority step")
	}

	// Verify task was created.
	entries, err := os.ReadDir(cfg.TasksPath())
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if containsStr(e.Name(), "priority-create") {
			tk, err := task.Read(filepath.Join(cfg.TasksPath(), e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			if tk.Priority != "high" {
				t.Errorf("priority = %q, want %q", tk.Priority, "high")
			}
			return
		}
	}
	t.Error("task file not found")
}

const (
	sectionTitle    = "Title"
	sectionTags     = "Tags"
	sectionStatus   = "Status"
	sectionPriority = "Priority"
	sectionBody     = "Body"
)

// formSections lists the create/edit form sections in display order.
var formSections = []string{sectionTitle, sectionStatus, sectionTags, sectionPriority, sectionBody}

var formLabels = map[string]string{
	sectionTitle:    `(Create task|Edit task #\d+):`,
	sectionStatus:   `Status:`,
	sectionTags:     `Tags:`,
	sectionPriority: `Priority:`,
	sectionBody:     sectionBody,
}

func formShows(view, section string) bool {
	return regexp.MustCompile(formLabels[section]).MatchString(view)
}

// formFocused reports whether the focus arrow follows the label of a section,
// either next to it or on the next line.
func formFocused(view, section string) bool {
	return regexp.MustCompile(formLabels[section] + `\s+▸`).MatchString(view)
}

// focusBody moves the focus from the title to the body.
func focusBody(b *tui.Board) *tui.Board {
	for range len(formSections) - 1 {
		b = sendSpecialKey(b, tea.KeyTab)
	}
	return b
}

func TestCreate_ShowsAllSectionsAndCyclesFocus(t *testing.T) {
	b, _ := setupTestBoard(t)
	b = sendKey(b, "c")

	assertFocus := func(want string) {
		t.Helper()
		v := b.View()
		for _, label := range formSections {
			if !formShows(v, label) {
				t.Errorf("section %q is not visible while %q is focused", label, want)
			}
			if got := formFocused(v, label); got != (label == want) {
				t.Errorf("section %q focused = %v, want focus on %q", label, got, want)
			}
		}
	}

	height := strings.Count(b.View(), "\n")
	for _, want := range append(slices.Clone(formSections), formSections[0]) {
		assertFocus(want)
		if got := strings.Count(b.View(), "\n"); got != height {
			t.Errorf("form height changed from %d to %d on %q", height, got, want)
		}
		b = sendSpecialKey(b, tea.KeyTab)
	}
	for _, want := range []string{sectionStatus, sectionTitle, sectionBody, sectionPriority} {
		assertFocus(want)
		b = sendSpecialKey(b, tea.KeyShiftTab)
	}
}

func TestCreate_FormFitsTerminal(t *testing.T) {
	for _, size := range []tea.WindowSizeMsg{
		{Width: 120, Height: 40},
		{Width: 80, Height: 24},
		{Width: 60, Height: 16},
		{Width: 40, Height: 20},
		{Width: 30, Height: 10},
		{Width: 24, Height: 8},
	} {
		b, _ := setupTestBoard(t)
		b.Update(size)
		b = sendKey(b, "c")
		for _, label := range formSections {
			v := b.View()
			if !formFocused(v, label) {
				t.Errorf("%dx%d: focused section %q is not visible:\n%s", size.Width, size.Height, label, v)
			}
			if got := lipgloss.Height(v); got > size.Height {
				t.Errorf("%dx%d: %q form is %d lines tall", size.Width, size.Height, label, got)
			}
			if got := lipgloss.Width(v); got > size.Width {
				t.Errorf("%dx%d: %q form is %d cells wide", size.Width, size.Height, label, got)
			}
			b = sendSpecialKey(b, tea.KeyTab)
		}
	}
}

func TestEdit_FocusingLongBodyShowsCursor(t *testing.T) {
	b, cfg := setupTestBoard(t)
	addLongBodyToTask(t, cfg, 1, 30)
	b = sendKey(b, "r")
	b = sendKey(b, "e")
	b = focusBody(b)
	before := b.View()

	// The cursor starts at the end of the body, so typing must not scroll it.
	b = typeText(b, "~")
	if after := strings.Replace(b.View(), "~", " ", 1); after != before {
		t.Errorf("body scrolled on the first keypress\nbefore:\n%s\nafter:\n%s", before, after)
	}

	b.Update(tea.WindowSizeMsg{Width: 80, Height: 16})
	if !containsStr(b.View(), "~") {
		t.Errorf("cursor line hidden after resize:\n%s", b.View())
	}
}

func TestSnapshot_EditForm(t *testing.T) {
	b, _ := setupTestBoard(t)
	b.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	b = sendKey(b, "e")
	b = focusBody(b)
	b = typeText(b, "Some details")
	assertGolden(t, "edit_form", b.View())
}

func TestCreate_ConsistentHints(t *testing.T) {
	b, _ := setupTestBoard(t)
	b = sendKey(b, "c")

	// Title step: should show tab:next and enter:create (no alt+enter).
	v := b.View()
	if !containsStr(v, "tab:next") {
		t.Error("expected 'tab:next' hint on title step")
	}
	if !containsStr(v, "enter:create") {
		t.Error("expected 'enter:create' hint on title step")
	}
	if containsStr(v, "alt+enter") {
		t.Error("should not show 'alt+enter' hint")
	}

	for _, step := range formSections[1:] {
		b = sendSpecialKey(b, tea.KeyTab)
		v = b.View()
		for _, hint := range []string{"tab:next", "shift+tab:back", "enter:create", "esc:cancel"} {
			if !containsStr(v, hint) {
				t.Errorf("expected %q hint on %s step", hint, step)
			}
		}
	}
}

func TestCreate_TitleCursorMovementInsertsAtCursor(t *testing.T) {
	b, cfg := setupTestBoard(t)

	b = sendKey(b, "c")
	b = typeText(b, "Task")
	b = sendSpecialKey(b, tea.KeyLeft)
	b = sendSpecialKey(b, tea.KeyLeft)
	b = typeText(b, "X")
	_ = sendSpecialKey(b, tea.KeyEnter)

	entries, err := os.ReadDir(cfg.TasksPath())
	if err != nil {
		t.Fatal(err)
	}

	found := false
	for _, e := range entries {
		if containsStr(e.Name(), "taxsk") {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("expected title insertion at cursor (slug taxsk), but cursor movement was not applied")
	}
}

func TestCreate_ReloadsNextIDFromDisk(t *testing.T) {
	b, cfg := setupTestBoard(t)

	// setupTestBoard creates tasks 1-4 but leaves NextID=1.
	// First, sync NextID to 5 on disk AND in memory (realistic starting state).
	cfg.NextID = 5
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}

	// Simulate an external process (CLI) creating task-5 while TUI is running.
	// Write the task file and bump NextID on disk, but WITHOUT updating the
	// Board's in-memory config (to simulate a stale TUI).
	externalTask := &task.Task{
		ID:       5,
		Title:    "External task",
		Status:   "todo",
		Priority: "medium",
		Created:  testRefTime,
		Updated:  testRefTime,
	}
	slug := task.GenerateSlug("External task")
	filename := task.GenerateFilename(5, slug)
	path := filepath.Join(cfg.TasksPath(), filename)
	if err := task.Write(path, externalTask); err != nil {
		t.Fatal(err)
	}
	// Write NextID=6 to disk directly (bypassing in-memory cfg pointer).
	diskCfg, err := config.Load(cfg.Dir())
	if err != nil {
		t.Fatal(err)
	}
	diskCfg.NextID = 6
	if saveErr := diskCfg.Save(); saveErr != nil {
		t.Fatal(saveErr)
	}
	// Verify the Board's in-memory NextID is still stale (5).
	if cfg.NextID != 5 {
		t.Fatalf("expected stale in-memory NextID=5, got %d", cfg.NextID)
	}

	// Now create a task via TUI — it must NOT use the stale NextID (5).
	b = sendKey(b, "c")
	b = typeText(b, "TUI task after external")
	_ = sendSpecialKey(b, tea.KeyEnter)

	// Read all tasks and verify no duplicate IDs.
	tasks, err := task.ReadAll(cfg.TasksPath())
	if err != nil {
		t.Fatal(err)
	}
	ids := make(map[int]int, len(tasks))
	for _, tk := range tasks {
		ids[tk.ID]++
	}
	for id, count := range ids {
		if count > 1 {
			t.Errorf("duplicate task ID %d (found %d times)", id, count)
		}
	}

	// The TUI-created task should have ID 6, not the stale 5.
	for _, tk := range tasks {
		if tk.Title == "TUI task after external" {
			if tk.ID == 5 {
				t.Errorf("TUI task got stale ID 5, same as external task")
			}
			if tk.ID != 6 {
				t.Errorf("TUI task ID = %d, want 6", tk.ID)
			}
		}
	}
}

func countTaskFiles(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".md" {
			count++
		}
	}
	return count
}
