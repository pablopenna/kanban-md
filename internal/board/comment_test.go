package board_test

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/antopolskiy/kanban-md/internal/board"
	"github.com/antopolskiy/kanban-md/internal/task"
)

func TestAddCommentConcurrently(t *testing.T) {
	cfg, _ := setupMutateBoard(t)
	created, err := board.Create(cfg, board.CreateParams{Title: "Busy task"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}

	const writers = 10
	var wg sync.WaitGroup
	for i := range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, addErr := board.AddComment(cfg, created.Task.ID, "", fmt.Sprintf("note %d", i), time.Now()); addErr != nil {
				t.Error(addErr)
			}
		}()
	}
	wg.Wait()

	path, err := task.FindByID(cfg.TasksPath(), created.Task.ID)
	if err != nil {
		t.Fatal(err)
	}
	got, err := task.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(got.Body, "] note "); n != writers {
		t.Errorf("kept %d of %d comments:\n%s", n, writers, got.Body)
	}
}
