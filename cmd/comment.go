package cmd

import (
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/antopolskiy/kanban-md/internal/board"
	"github.com/antopolskiy/kanban-md/internal/clierr"
	"github.com/antopolskiy/kanban-md/internal/output"
)

var commentCmd = &cobra.Command{
	Use:   "comment ID TEXT",
	Short: "Add a comment to a task",
	Long: `Adds a dated comment to the "## Comments" section at the end of the task body,
creating the section if needed. Comments can be added to tasks claimed by
someone else. Multiple IDs can be provided as a comma-separated list.`,
	Args: cobra.ExactArgs(2), //nolint:mnd // ID and TEXT
	RunE: runComment,
}

func init() {
	commentCmd.Flags().String("author", "", "name recorded as the comment's author")
	rootCmd.AddCommand(commentCmd)
}

func runComment(cmd *cobra.Command, args []string) error {
	ids, err := parseIDs(args[0])
	if err != nil {
		return err
	}
	author, _ := cmd.Flags().GetString("author")
	if cmd.Flags().Changed("author") && strings.Trim(author, "@ \t") == "" {
		return clierr.New(clierr.InvalidInput, "author name is required (use --author NAME)")
	}

	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	if len(ids) > 1 {
		return runBatch(ids, func(id int) error {
			_, commentErr := board.AddComment(cfg, id, author, args[1], time.Now())
			return commentErr
		})
	}

	t, err := board.AddComment(cfg, ids[0], author, args[1], time.Now())
	if err != nil {
		return err
	}
	if outputFormat() == output.FormatJSON {
		return output.JSON(os.Stdout, t)
	}
	output.Messagef(os.Stdout, "Commented on task #%d: %s", t.ID, t.Title)
	return nil
}
