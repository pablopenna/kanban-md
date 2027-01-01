//go:build !windows

package e2e_test

import (
	"strings"
	"testing"
)

func TestE2E_TUI_CommentSaveKeys(t *testing.T) {
	for name, save := range map[string]byte{"ctrl+s": 0x13, "ctrl+j": '\n'} {
		t.Run(name, func(t *testing.T) {
			kanbanDir := initBoard(t)
			mustCreateTask(t, kanbanDir, "Comment target")
			session := startTUIProcess(t, kanbanDir)
			session.waitForOutput("Comment target")

			session.pressKeys("enter")
			session.waitForOutput("c:comment")
			session.pressKeys("c")
			session.waitForOutput("Comment on task #1")
			session.typeText("First line")
			session.pressKeys("enter")
			session.typeText("second line")
			if err := session.writeRaw([]byte{save}); err != nil {
				t.Fatal(err)
			}
			session.waitForOutput("Comments (1)")
			session.pressKeys("q", "q")
			session.waitForExit()

			var task taskJSON
			runKanbanJSON(t, kanbanDir, &task, "show", "1")
			if !strings.HasSuffix(task.Body, "] First line\n  second line\n") {
				t.Errorf("body = %q", task.Body)
			}
		})
	}
}
