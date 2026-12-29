package pgtalk

import (
	"bytes"
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	ti = TableInfo{
		Name:   "things",
		Schema: "public",
		Alias:  "t1",
	}
	ci = ColumnInfo{
		tableInfo:  ti,
		columnName: "label",
	}
	polyTable = TableInfo{Name: "polies", Schema: "public", Alias: "p1"}
	polyFTime = NewTimeAccess(MakeColumnInfo(polyTable, "ftime", NotPrimary, Nullable, 1),
		func(dest any) any { return &dest.(*poly).FTime })
	polyFFloat = NewFloat64Access(MakeColumnInfo(polyTable, "ffloat", NotPrimary, Nullable, 1),
		func(dest any) any { return &dest.(*poly).FFloat })
	polyFUUID = NewFieldAccess[pgtype.UUID](MakeColumnInfo(polyTable, "fuuid", NotPrimary, Nullable, 1),
		func(dest any) any { return &dest.(*poly).FUUID })
	polyColumns = append([]ColumnAccessor{}, polyFTime, polyFFloat)

	//unmapped
	ftsvector = MakeColumnInfo(polyTable, "ftsvector", NotPrimary, Nullable, 1)
)

type poly struct {
	FTime   time.Time
	FFloat  float64
	FBool   bool
	FString string
	// pgtypes
	FUUID pgtype.UUID
	// for storing custom field expression result values
	expressionResults map[string]any
}

func diff(left, right string) string {
	//assume one line
	b := bytes.NewBufferString("\n" + left + "\n")
	leftRunes := []rune(left)
	rightRunes := []rune(right)
	size := len(leftRunes)
	if l := len(rightRunes); l < size {
		size = l
	}
	for c := 0; c < size; c++ {
		l := leftRunes[c]
		r := rightRunes[c]
		if l == r {
			b.WriteRune(l)
		} else {
			fmt.Fprintf(b, "^(%s)...", string(r))
			break
		}
	}
	return b.String()
}

func newMockConnection(t *testing.T) *fakeConnection {
	return &fakeConnection{t: t}
}

type fakeConnection struct {
	t            *testing.T
	query        string
	queryArgs    []any
	execSQL      string
	execArgs     []any
	preparedName string
	preparedSQL  string
}

type fakeRows struct {
	t *testing.T
}

func (f fakeRows) Close()                        {}
func (f fakeRows) Err() error                    { return nil }
func (f fakeRows) Conn() *pgx.Conn               { return nil }
func (f fakeRows) CommandTag() pgconn.CommandTag { return pgconn.CommandTag{} }
func (f fakeRows) FieldDescriptions() []pgconn.FieldDescription {
	return []pgconn.FieldDescription{}
}
func (f fakeRows) Next() bool { return false }
func (f fakeRows) Scan(dest ...interface{}) error {
	f.t.Helper()
	f.t.Log("destinations:", dest)
	return nil
}
func (f fakeRows) Values() ([]interface{}, error) { return []any{}, nil }
func (f fakeRows) RawValues() [][]byte            { return [][]byte{} }
func (f fakeRows) TypeMap() *pgtype.Map           { return nil }

func (f *fakeConnection) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	f.t.Helper()
	f.query = sql
	f.queryArgs = append([]any(nil), args...)
	f.t.Log("sql:", oneliner(sql))
	f.t.Log("parameters:", args)
	return fakeRows{f.t}, nil
}

func (f *fakeConnection) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	f.t.Helper()
	f.execSQL = sql
	f.execArgs = append([]any(nil), args...)
	f.t.Log("sql:", oneliner(sql))
	f.t.Log("parameters:", args)
	return pgconn.CommandTag{}, nil
}

func (f *fakeConnection) Prepare(ctx context.Context, name, sql string) (*pgconn.StatementDescription, error) {
	f.preparedName = name
	f.preparedSQL = sql
	return nil, nil
}

func (f *fakeConnection) ctx() context.Context { return context.Background() }
