package board

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/antopolskiy/kanban-md/internal/clierr"
	"github.com/antopolskiy/kanban-md/internal/config"
	"github.com/antopolskiy/kanban-md/internal/filelock"
	"github.com/antopolskiy/kanban-md/internal/task"
)

// AddComment appends a comment to a task. Unlike other mutations it ignores
// claims: commenting does not take over the work, and the person who needs to
// say something is often not the one holding the task.
func AddComment(cfg *config.Config, id int, author, text string, now time.Time) (*task.Task, error) {
	if strings.TrimSpace(text) == "" {
		return nil, clierr.New(clierr.InvalidInput, "comment text is required")
	}
	author = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(author), "@"))
	if strings.ContainsAny(author, "[]\r\n") {
		return nil, clierr.New(clierr.InvalidInput, "comment author cannot contain brackets or line breaks")
	}

	// Several people can comment on a task at once, so do not lose any of them.
	unlock, err := filelock.Lock(filepath.Join(cfg.Dir(), ".lock"))
	if err != nil {
		return nil, fmt.Errorf("acquiring lock: %w", err)
	}
	defer unlock() //nolint:errcheck // best-effort unlock

	path, err := task.FindByID(cfg.TasksPath(), id)
	if err != nil {
		return nil, err
	}
	t, err := task.Read(path)
	if err != nil {
		return nil, err
	}

	t.Body = task.AppendComment(t.Body, author, text, now)
	t.Updated = now
	if err := task.Write(path, t); err != nil {
		return nil, fmt.Errorf("writing task: %w", err)
	}

	LogMutation(cfg.Dir(), "comment", t.ID, t.Title)
	return t, nil
}
