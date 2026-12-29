package reconciliation

// What can be checked about the SQL without a PostgreSQL. None of this proves the
// statements run; TestPostgresStoresIsolation does that, in CI.

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestEveryStatementNamesTheOwner reads the source: a string that touches a
// reconciliation table has to mention owner_id.
func TestEveryStatementNamesTheOwner(t *testing.T) {
	files, err := filepath.Glob("store*.go")
	if err != nil {
		t.Fatal(err)
	}
	statements := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING || !strings.Contains(lit.Value, "tract.reconciliation_") {
				return true
			}
			statements++
			if !strings.Contains(lit.Value, "owner_id") {
				t.Errorf("%s: statement without owner_id:\n%s", fset.Position(lit.Pos()), lit.Value)
			}
			return true
		})
	}
	if statements < 40 {
		t.Fatalf("found %d statements; the scan is looking in the wrong place", statements)
	}
}

var (
	placeholder = regexp.MustCompile(`\$(\d+)`)
	ownerFilter = regexp.MustCompile(`owner_id = \$(\d+)`)
)

// TestStatementsBindTheOwner runs the store against a driver that only listens, and
// checks each statement binds the account and as many values as it has placeholders.
func TestStatementsBindTheOwner(t *testing.T) {
	const owner = "acct_listening"
	rec := &listeningDriver{}
	db := sql.OpenDB(rec)
	defer func() { _ = db.Close() }()
	s := NewPostgresStores(db).For(owner)

	ids := seedIsolated(t, s, owner)
	for _, attack := range isolationCases() {
		// The answers mean nothing here; only the statements are of interest.
		attack(&testing.T{}, s, ids, ids)
	}
	if len(rec.seen) < 40 {
		t.Fatalf("heard %d statements, expected one per method at least", len(rec.seen))
	}
	for _, q := range rec.seen {
		highest := 0
		for _, m := range placeholder.FindAllStringSubmatch(q.text, -1) {
			n, _ := strconv.Atoi(m[1])
			highest = max(highest, n)
		}
		if highest != len(q.args) {
			t.Errorf("%d placeholders, %d values:\n%s", highest, len(q.args), q.text)
		}
		for _, m := range ownerFilter.FindAllStringSubmatch(q.text, -1) {
			if n, _ := strconv.Atoi(m[1]); n > len(q.args) || q.args[n-1] != driver.Value(owner) {
				t.Errorf("owner_id is compared with another value:\n%s", q.text)
			}
		}
		if !slices.Contains(q.args, driver.Value(owner)) {
			t.Errorf("statement does not bind the owner:\n%s", q.text)
		}
	}
}

// listeningDriver accepts every write, counts every parent as owned and finds no row.
type listeningDriver struct {
	seen []heard
}

type heard struct {
	text string
	args []driver.Value
}

func (d *listeningDriver) hear(text string, named []driver.NamedValue) []driver.Value {
	args := make([]driver.Value, len(named))
	for i, n := range named {
		args[i] = n.Value
	}
	d.seen = append(d.seen, heard{text, args})
	return args
}

func (d *listeningDriver) Connect(context.Context) (driver.Conn, error) { return listeningConn{d}, nil }
func (d *listeningDriver) Driver() driver.Driver                        { return nil }

type listeningConn struct{ d *listeningDriver }

func (c listeningConn) Prepare(query string) (driver.Stmt, error) {
	return listeningStmt{c.d, query}, nil
}
func (c listeningConn) Close() error              { return nil }
func (c listeningConn) Begin() (driver.Tx, error) { return listeningTx{}, nil }
func (c listeningConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.d.hear(query, args)
	return driver.RowsAffected(1), nil
}
func (c listeningConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	values := c.d.hear(query, args)
	if strings.HasPrefix(query, "SELECT COUNT(*)") {
		if strings.Contains(query, "ANY(") {
			// An array of n ids has n-1 commas.
			return &listeningRows{count: int64(strings.Count(values[1].(string), ",") + 1), left: 1}, nil
		}
		return &listeningRows{left: 1}, nil
	}
	return &listeningRows{}, nil
}

type listeningTx struct{}

func (listeningTx) Commit() error   { return nil }
func (listeningTx) Rollback() error { return nil }

type listeningStmt struct {
	d     *listeningDriver
	query string
}

func (listeningStmt) Close() error  { return nil }
func (listeningStmt) NumInput() int { return -1 }
func (s listeningStmt) Exec(args []driver.Value) (driver.Result, error) {
	s.d.seen = append(s.d.seen, heard{s.query, args})
	return driver.RowsAffected(1), nil
}
func (listeningStmt) Query([]driver.Value) (driver.Rows, error) { return &listeningRows{}, nil }

type listeningRows struct {
	count int64
	left  int
}

func (*listeningRows) Columns() []string { return []string{"count"} }
func (*listeningRows) Close() error      { return nil }
func (r *listeningRows) Next(dest []driver.Value) error {
	if r.left == 0 {
		return io.EOF
	}
	r.left--
	dest[0] = r.count
	return nil
}

var _ driver.QueryerContext = listeningConn{}
var _ driver.ExecerContext = listeningConn{}
