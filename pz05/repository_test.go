package main

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
)

func testDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("PZ5_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("integration test needs PZ5_TEST_DATABASE_URL or scripts/check.sh")
	}
	return dsn
}

func testRepo(t *testing.T) (context.Context, *Repo) {
	t.Helper()
	cfg, err := pgx.ParseConfig(testDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	// Every connection can see only its temporary tables, never the application's tasks.
	cfg.RuntimeParams["search_path"] = "pg_temp"
	db := stdlib.OpenDB(*cfg)
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	t.Cleanup(func() { db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	const ddl = "CREATE TEMP TABLE tasks (id SERIAL PRIMARY KEY, title TEXT NOT NULL, done BOOLEAN NOT NULL DEFAULT FALSE, created_at TIMESTAMPTZ NOT NULL DEFAULT NOW())"
	if _, err := db.ExecContext(ctx, ddl); err != nil {
		t.Fatal(err)
	}
	return ctx, NewRepo(db)
}

func titlesOf(tasks []Task) []string {
	titles := make([]string, len(tasks))
	for i, t := range tasks {
		titles[i] = t.Title
	}
	return titles
}

func TestRequiresDSN(t *testing.T) {
	if _, err := openDB(context.Background(), ""); err == nil {
		t.Fatal("empty DSN was accepted")
	}
}

func TestOpenAndPing(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	db, err := openDB(ctx, testDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var version int
	if err := db.QueryRowContext(ctx, "SELECT current_setting('server_version_num')::int").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version < 140000 || db.Stats().MaxOpenConnections != maxOpenConnections {
		t.Fatalf("version %d, pool %+v", version, db.Stats())
	}
}

func TestInsertListAndFind(t *testing.T) {
	ctx, r := testRepo(t)
	empty, err := r.ListTasks(ctx)
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty list: %v, %v", empty, err)
	}
	want := []string{"Разобрать книгу O'Reilly", "Сдать ПЗ №5"}
	var ids []int
	for _, title := range want {
		id, err := r.CreateTask(ctx, title)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	tasks, err := r.ListTasks(ctx)
	if err != nil || !slices.Equal(titlesOf(tasks), want) || ids[1] <= ids[0] {
		t.Fatalf("list %v, IDs %v, error %v", tasks, ids, err)
	}
	for i, row := range tasks {
		got, err := r.FindByID(ctx, ids[i])
		if err != nil || got == nil || *got != row || row.Done || row.CreatedAt.IsZero() {
			t.Fatalf("read-back: %+v, error %v", got, err)
		}
	}
}

func TestFindMissing(t *testing.T) {
	ctx, r := testRepo(t)
	got, err := r.FindByID(ctx, 1000)
	if got != nil || !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("got %v, error %v", got, err)
	}
}

func TestListDone(t *testing.T) {
	ctx, r := testRepo(t)
	if err := r.CreateMany(ctx, []string{"Первая", "Вторая", "Третья"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.db.ExecContext(ctx, "UPDATE tasks SET done=$1 WHERE title=$2", true, "Вторая"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		done bool
		want []string
	}{{true, []string{"Вторая"}}, {false, []string{"Первая", "Третья"}}} {
		rows, err := r.ListDone(ctx, tc.done)
		if err != nil || !slices.Equal(titlesOf(rows), tc.want) {
			t.Fatalf("done=%t: rows %v, error %v", tc.done, rows, err)
		}
		for _, row := range rows {
			if row.Done != tc.done {
				t.Fatalf("unexpected done flag on %v", row)
			}
		}
	}
}

func TestBatchCommitAndEmptyBatch(t *testing.T) {
	ctx, r := testRepo(t)
	want := []string{"Один", "Два", "Три"}
	if err := r.CreateMany(ctx, want); err != nil {
		t.Fatal(err)
	}
	if err := r.CreateMany(ctx, nil); err != nil {
		t.Fatal(err)
	}
	got, err := r.ListTasks(ctx)
	if err != nil || !slices.Equal(titlesOf(got), want) {
		t.Fatalf("committed %v, error %v", got, err)
	}
}

func TestBatchRollback(t *testing.T) {
	ctx, r := testRepo(t)
	// This constraint applies only to the test's temporary table.
	if _, err := r.db.ExecContext(ctx, "ALTER TABLE tasks ADD CHECK (title <> '')"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.CreateTask(ctx, "Исходная задача"); err != nil {
		t.Fatal(err)
	}
	err := r.CreateMany(ctx, []string{"Первая в пакете", "", "Третья в пакете"})
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23514" || !strings.Contains(err.Error(), "item 2:") {
		t.Fatalf("unexpected batch error: %v", err)
	}
	got, err := r.ListTasks(ctx)
	if err != nil || !slices.Equal(titlesOf(got), []string{"Исходная задача"}) {
		t.Fatalf("after rollback: %v, error %v", got, err)
	}
	t.Log("SQLSTATE 23514 on item 2; rows after rollback: 1 (Исходная задача)")
}

func TestDeadlineWaitingForConnection(t *testing.T) {
	ctx, r := testRepo(t)
	held, err := r.db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	short, cancel := context.WithTimeout(ctx, 35*time.Millisecond)
	defer cancel()
	_, err = r.ListTasks(short)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("waiting for occupied connection: %v", err)
	}
	if err := held.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := r.CreateTask(ctx, "После таймаута"); err != nil {
		t.Fatal(err)
	}
}
