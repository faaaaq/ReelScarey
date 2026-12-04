package library

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/faaaaq/ReelScarey/internal/database"
	"modernc.org/sqlite"
)

// planningStatements counts the statements a planning request issues. It wraps
// the real SQLite driver so production code stays free of test hooks.
type planningStatements struct {
	total    atomic.Int64
	planning atomic.Int64
}

func (c *planningStatements) reset() {
	c.total.Store(0)
	c.planning.Store(0)
}

type countingDriver struct {
	base    *sqlite.Driver
	counter *planningStatements
}

func (d *countingDriver) Open(name string) (driver.Conn, error) {
	conn, err := d.base.Open(name)
	if err != nil {
		return nil, err
	}
	return &countingConn{Conn: conn, counter: d.counter}, nil
}

type countingConn struct {
	driver.Conn
	counter *planningStatements
}

func (c *countingConn) note(query string) {
	c.counter.total.Add(1)
	// The planning CTE is wrapped by CREATE TEMP TABLE AS, so match it anywhere
	// in the statement rather than only at the start.
	if strings.Contains(query, "WITH clock AS") {
		c.counter.planning.Add(1)
	}
}

func (c *countingConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.note(query)
	if q, ok := c.Conn.(driver.QueryerContext); ok {
		return q.QueryContext(ctx, query, args)
	}
	return nil, driver.ErrSkip
}

func (c *countingConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.note(query)
	if e, ok := c.Conn.(driver.ExecerContext); ok {
		return e.ExecContext(ctx, query, args)
	}
	return nil, driver.ErrSkip
}

func (c *countingConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	if b, ok := c.Conn.(driver.ConnBeginTx); ok {
		return b.BeginTx(ctx, opts)
	}
	return c.Conn.Begin()
}

var countingDriverSeq atomic.Int64

// openCounting opens the same schema database.Open produces, but through a
// driver that counts statements. A single connection keeps the count stable.
func openCounting(t *testing.T, dir string) (*sql.DB, *planningStatements) {
	t.Helper()
	counter := &planningStatements{}
	name := fmt.Sprintf("reelscarey-planning-count-%d", countingDriverSeq.Add(1))
	sql.Register(name, &countingDriver{base: &sqlite.Driver{}, counter: counter})
	filename, err := filepath.Abs(filepath.Join(dir, "reelscarey.db"))
	if err != nil {
		t.Fatal(err)
	}
	uriPath := filepath.ToSlash(filename)
	if !strings.HasPrefix(uriPath, "/") {
		uriPath = "/" + uriPath
	}
	values := url.Values{}
	for _, pragma := range []string{"foreign_keys(1)", "busy_timeout(5000)", "journal_mode(WAL)"} {
		values.Add("_pragma", pragma)
	}
	values.Set("_txlock", "immediate")
	db, err := sql.Open(name, (&url.URL{Scheme: "file", Path: uriPath, RawQuery: values.Encode()}).String())
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	return db, counter
}

// A planning request must evaluate the filtered set once and fetch the page in
// one statement. Before the materialised query, Wanted/Calendar ran the heavy
// CTE four times and added one query per returned row.
func TestPlanningIssuesOneHeavyQueryAndOnePageQuery(t *testing.T) {
	ctx := context.Background()
	counting, counter := openCounting(t, t.TempDir())
	for _, q := range []string{
		`INSERT INTO media_items(id,kind,tmdb_id,title,year,monitored,release_date) VALUES(1,'movie',1,'Missing movie',2026,1,'2026-10-01'),(10,'series',10,'Saved Show',2026,1,'2026-01-01')`,
		`INSERT INTO series_details(media_id) VALUES(10)`,
		`INSERT INTO seasons(id,series_id,tmdb_id,number,title,overview,air_date,episode_count,monitored,loaded_at) VALUES(101,10,101,1,'First','','',8,1,'loaded')`,
		`INSERT INTO episodes(id,season_id,tmdb_id,number,title,overview,air_date,monitored) VALUES(1001,101,1001,1,'Past','','2026-10-01',1)`,
	} {
		if _, err := counting.ExecContext(ctx, q); err != nil {
			t.Fatal(q, err)
		}
	}
	store := New(counting)

	for _, tc := range []struct {
		name     string
		calendar bool
		kind     string
		status   string
		max      int64
	}{
		{"wanted all", false, "all", "all", 10},
		{"wanted movies", false, "movie", "missing", 9},
		{"calendar all", true, "all", "all", 10},
		{"calendar series", true, "series", "all", 10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			counter.reset()
			var err error
			if tc.calendar {
				_, err = store.Calendar(ctx, PlanningFilter{Kind: tc.kind, Status: tc.status, Month: "2026-10", OnlyMonitored: true}, planningNow)
			} else {
				_, err = store.Wanted(ctx, PlanningFilter{Kind: tc.kind, Status: tc.status, OnlyMonitored: true}, planningNow)
			}
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("statements=%d heavy CTE evaluations=%d", counter.total.Load(), counter.planning.Load())
			if got := counter.planning.Load(); got != 1 {
				t.Fatalf("planning CTE evaluated %d times, want 1", got)
			}
			if got := counter.total.Load(); got > tc.max {
				t.Fatalf("planning request issued %d statements, want at most %d", got, tc.max)
			}
			// A second call on the same connection must recreate the scratch
			// table cleanly after the first request dropped it.
			counter.reset()
			if tc.calendar {
				_, err = store.Calendar(ctx, PlanningFilter{Kind: tc.kind, Status: tc.status, Month: "2026-10", OnlyMonitored: true}, planningNow)
			} else {
				_, err = store.Wanted(ctx, PlanningFilter{Kind: tc.kind, Status: tc.status, OnlyMonitored: true}, planningNow)
			}
			if err != nil {
				t.Fatal("second request:", err)
			}
			if got := counter.planning.Load(); got != 1 {
				t.Fatalf("second request evaluated the CTE %d times, want 1", got)
			}
		})
	}
}
