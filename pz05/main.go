package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"
)

const usage = "usage: pz5-db [list | done true|false | find ID | batch TITLE ...]"

func main() {
	if err := run(context.Background(), os.Getenv("DATABASE_URL"), os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(parent context.Context, dsn string, args []string, out io.Writer) error {
	db, err := openDB(parent, dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	fmt.Fprintln(out, "Connected to PostgreSQL")

	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()
	r := NewRepo(db)
	if len(args) == 0 {
		return demo(ctx, r, out)
	}
	switch args[0] {
	case "list":
		if len(args) == 1 {
			tasks, err := r.ListTasks(ctx)
			return printList(out, tasks, err)
		}
	case "done":
		if len(args) == 2 && (args[1] == "true" || args[1] == "false") {
			tasks, err := r.ListDone(ctx, args[1] == "true")
			return printList(out, tasks, err)
		}
	case "find":
		if len(args) == 2 {
			id, err := strconv.Atoi(args[1])
			if err == nil && id > 0 {
				return printTaskByID(ctx, r, id, out)
			}
		}
	case "batch":
		if len(args) > 1 {
			if err := r.CreateMany(ctx, args[1:]); err != nil {
				return err
			}
			fmt.Fprintf(out, "Committed %d tasks\n", len(args)-1)
			return nil
		}
	}
	return errors.New(usage)
}

func demo(ctx context.Context, r *Repo, out io.Writer) error {
	titles := []string{"Сделать ПЗ №5", "Купить кофе", "Проверить отчёты"}
	var firstID int
	for i, title := range titles {
		id, err := r.CreateTask(ctx, title)
		if err != nil {
			return fmt.Errorf("create task: %w", err)
		}
		if i == 0 {
			firstID = id
		}
		fmt.Fprintf(out, "Inserted task id=%d (%s)\n", id, title)
	}

	tasks, err := r.ListTasks(ctx)
	if err := printList(out, tasks, err); err != nil {
		return err
	}
	return printTaskByID(ctx, r, firstID, out)
}

func printList(out io.Writer, tasks []Task, err error) error {
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "=== Tasks ===")
	for _, t := range tasks {
		printTask(out, t)
	}
	return nil
}

func printTaskByID(ctx context.Context, r *Repo, id int, out io.Writer) error {
	t, err := r.FindByID(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("task %d not found: %w", id, err)
	}
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "=== FindByID ===")
	printTask(out, *t)
	return nil
}

func printTask(out io.Writer, t Task) {
	fmt.Fprintf(out, "#%d | %s | done=%t | %s\n", t.ID, t.Title, t.Done, t.CreatedAt.UTC().Format(time.RFC3339Nano))
}
