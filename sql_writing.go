package pgtalk

import (
	"bytes"
	"context"
	"io"
	"strings"
)

type WriteContext interface {
	Write(p []byte) (n int, err error)
	WithAlias(tableName, alias string) WriteContext
	TableAlias(tableName, defaultAlias string) string
}

type wc struct {
	writer     io.Writer
	aliases    map[string]string
	parameters *sqlParameterState
}

type sqlParameterState struct {
	values []any
}

func (s *sqlParameterState) add(value any) int {
	s.values = append(s.values, value)
	return len(s.values)
}

type sqlParameterWriter interface {
	addSQLParameter(value any) (int, bool)
}

// NewWriteContext returns a new WriteContext to produce SQL
func NewWriteContext(w io.Writer) WriteContext {
	return wc{
		writer:  w,
		aliases: map[string]string{},
	}
}

func mustWriteString(w io.Writer, s string) {
	n, err := io.WriteString(w, s)
	if err != nil {
		panic(err)
	}
	if n != len(s) {
		panic(io.ErrShortWrite)
	}
}

// WithAlias returns a new context that knows about the table alias
func (w wc) WithAlias(tableName, alias string) WriteContext {
	cp := wc{
		writer:     w.writer,
		aliases:    map[string]string{},
		parameters: w.parameters,
	}
	cp.aliases[tableName] = alias
	return cp
}

func (w wc) addSQLParameter(value any) (int, bool) {
	if w.parameters == nil {
		return 0, false
	}
	return w.parameters.add(value), true
}

// Write is part of io.Writer
func (w wc) Write(p []byte) (n int, err error) {
	return w.writer.Write(p)
}

// TableAlias returns the alias for a tableName if present.
func (w wc) TableAlias(tableName, defaultAlias string) string {
	a, ok := w.aliases[tableName]
	if ok {
		return a
	}
	return defaultAlias
}

// onelineWriter is a writer that replaces newlines and tabs with spaces,
// and collapses multiple spaces into a single space.
type onelineWriter struct {
	b                *strings.Builder
	lastCharWasSpace bool
}

func newOnelineWriter(b *strings.Builder) *onelineWriter {
	return &onelineWriter{b: b, lastCharWasSpace: true}
}

func (w *onelineWriter) Write(p []byte) (n int, err error) {
	for _, b := range p {
		if b == '\n' || b == '\t' || b == ' ' {
			if !w.lastCharWasSpace {
				w.b.WriteByte(' ')
				w.lastCharWasSpace = true
			}
		} else {
			w.b.WriteByte(b)
			w.lastCharWasSpace = false
		}
	}
	return len(p), nil
}

// IndentedSQL returns source with tabs and lines trying to have a formatted view.
func IndentedSQL(some SQLWriter) string {
	buf := new(bytes.Buffer)
	some.SQLOn(NewWriteContext(buf))
	return buf.String()
}

// SQL returns source as a oneliner without tabs or line ends.
func SQL(some SQLWriter) string {
	var b strings.Builder
	w := newOnelineWriter(&b)
	some.SQLOn(NewWriteContext(w))
	return strings.TrimRight(b.String(), " ")
}

func parameterizedSQL(some SQLWriter, params []any) (string, []any) {
	var b strings.Builder
	state := &sqlParameterState{values: params}
	w := wc{
		writer:     newOnelineWriter(&b),
		aliases:    map[string]string{},
		parameters: state,
	}
	some.SQLOn(w)
	return strings.TrimRight(b.String(), " "), state.values
}

func prepareNamedQuery(ctx context.Context, conn querier, name, query string) (string, error) {
	if name == "" {
		return query, nil
	}
	p, ok := conn.(preparer)
	if !ok {
		return query, nil
	}
	if _, err := p.Prepare(ctx, name, query); err != nil {
		return "", err
	}
	return name, nil
}
