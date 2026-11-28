// Command poolbench measures how database/sql reuses connections between short bursts.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"sync"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

const (
	workers          = 8
	queriesPerWorker = 8
	bursts           = 3
	rounds           = 5
	queryDelay       = 2 * time.Millisecond
	burstGap         = 60 * time.Millisecond
)

type profile struct {
	Open, Idle int
	Lifetime   time.Duration
}

type trial struct {
	Round                                 int
	Open, Idle                            int
	Lifetime                              string
	RowsInTable, Queries                  int
	ActiveMS, WaitMS                      float64
	WaitCount, IdleClosed, LifetimeClosed int64
	EndIdle                               int
}

func burst(ctx context.Context, db *sql.DB, expected int) error {
	const query = "SELECT (SELECT count(*) FROM tasks) FROM pg_sleep($1)"
	start := make(chan struct{})
	errs := make(chan error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for j := 0; j < queriesPerWorker; j++ {
				var n int
				if err := db.QueryRowContext(ctx, query, queryDelay.Seconds()).Scan(&n); err != nil {
					errs <- err
					return
				}
				if n != expected {
					errs <- fmt.Errorf("number of tasks changed during the benchmark: got %d, expected %d", n, expected)
					return
				}
			}
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	return <-errs // A closed channel with no errors yields nil.
}

func measure(dsn string, p profile, round int) (trial, error) {
	t := trial{Round: round, Open: p.Open, Idle: p.Idle, Lifetime: p.Lifetime.String()}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return t, err
	}
	defer db.Close()
	db.SetMaxOpenConns(p.Open)
	db.SetMaxIdleConns(p.Idle)
	db.SetConnMaxLifetime(p.Lifetime)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM tasks").Scan(&t.RowsInTable); err != nil {
		return t, err
	}
	before := db.Stats()
	var active time.Duration
	for i := 0; i < bursts; i++ {
		if i > 0 {
			time.Sleep(burstGap)
		}
		start := time.Now()
		if err := burst(ctx, db, t.RowsInTable); err != nil {
			return t, err
		}
		active += time.Since(start)
	}
	after := db.Stats()
	t.Queries = workers * queriesPerWorker * bursts
	t.ActiveMS = float64(active) / float64(time.Millisecond)
	t.WaitMS = float64(after.WaitDuration-before.WaitDuration) / float64(time.Millisecond)
	t.WaitCount = after.WaitCount - before.WaitCount
	t.IdleClosed = after.MaxIdleClosed - before.MaxIdleClosed
	t.LifetimeClosed = after.MaxLifetimeClosed - before.MaxLifetimeClosed
	t.EndIdle = after.Idle
	return t, nil
}

func run() error {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return fmt.Errorf("set DATABASE_URL to the study database")
	}
	long := 30 * time.Minute
	profiles := []profile{
		{1, 1, long}, {4, 1, long}, {8, 1, long}, {12, 1, long},
		{8, 0, long}, {8, 4, long}, {8, 8, long}, {8, 8, 25 * time.Millisecond},
	}
	report := struct {
		Go, OS, Arch                              string
		Workers, QueriesPerWorker, Bursts, Rounds int
		QueryDelayMS, BurstGapMS                  int64
		Trials                                    []trial
	}{
		Go: runtime.Version(), OS: runtime.GOOS, Arch: runtime.GOARCH,
		Workers: workers, QueriesPerWorker: queriesPerWorker, Bursts: bursts, Rounds: rounds,
		QueryDelayMS: queryDelay.Milliseconds(), BurstGapMS: burstGap.Milliseconds(),
	}
	for r := 0; r < rounds; r++ {
		for i := range profiles {
			// Rotate the first profile between rounds to spread warm-up effects.
			p := profiles[(r+i)%len(profiles)]
			result, err := measure(dsn, p, r+1)
			if err != nil {
				return err
			}
			report.Trials = append(report.Trials, result)
		}
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(report)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
