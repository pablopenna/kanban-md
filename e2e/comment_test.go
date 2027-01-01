package e2e_test

import (
	"strings"
	"testing"
)

func TestComment(t *testing.T) {
	kanbanDir := initBoard(t)
	mustCreateTask(t, kanbanDir, "Comment target", "--body", "Description")
	runKanban(t, kanbanDir, "edit", "1", "--claim", claimTestAgent)

	r := runKanban(t, kanbanDir, "comment", "1", "First", "--author", "@ana")
	if r.exitCode != 0 || !strings.Contains(r.stdout, "Commented on task #1") {
		t.Fatalf("comment failed (%d): %s%s", r.exitCode, r.stdout, r.stderr)
	}
	var task taskJSON
	r = runKanbanJSON(t, kanbanDir, &task, "comment", "1", "Second")
	if r.exitCode != 0 {
		t.Fatalf("comment failed: %s", r.stderr)
	}

	lines := strings.Split(strings.TrimSpace(task.Body), "\n")
	if len(lines) != 6 || lines[0] != "Description" || lines[2] != "## Comments" ||
		!strings.HasPrefix(lines[4], "- [20") || !strings.HasSuffix(lines[4], "] [@ana] First") ||
		!strings.HasSuffix(lines[5], "] Second") {
		t.Errorf("unexpected body:\n%s", task.Body)
	}
	if task.ClaimedBy != claimTestAgent {
		t.Errorf("ClaimedBy = %q, want %q", task.ClaimedBy, claimTestAgent)
	}
	if r = runKanban(t, kanbanDir, "log"); !strings.Contains(r.stdout, "comment") {
		t.Errorf("log has no comment entry:\n%s", r.stdout)
	}
}

func TestCommentBatch(t *testing.T) {
	kanbanDir := initBoard(t)
	mustCreateTask(t, kanbanDir, "One")
	mustCreateTask(t, kanbanDir, "Two")
	if r := runKanban(t, kanbanDir, "comment", "1,2", "Same note"); r.exitCode != 0 {
		t.Fatalf("batch comment failed: %s", r.stderr)
	}
	for _, id := range []string{"1", "2"} {
		var task taskJSON
		runKanbanJSON(t, kanbanDir, &task, "show", id)
		if !strings.Contains(task.Body, "] Same note") {
			t.Errorf("task %s body = %q", id, task.Body)
		}
	}
}

func TestCommentInvalidInput(t *testing.T) {
	kanbanDir := initBoard(t)
	mustCreateTask(t, kanbanDir, "Target")
	for _, args := range [][]string{
		{"comment", "1"},
		{"comment", "1", "  "},
		{"comment", "1", "text", "--author", ""},
		{"comment", "1", "text", "--author", "a]b"},
		{"comment", "99", "text"},
	} {
		if r := runKanban(t, kanbanDir, args...); r.exitCode == 0 {
			t.Errorf("%q succeeded, want an error", args)
		}
	}
	var task taskJSON
	runKanbanJSON(t, kanbanDir, &task, "show", "1")
	if task.Body != "" {
		t.Errorf("failed comments changed the body: %q", task.Body)
	}
}
