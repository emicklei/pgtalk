package pgtalk

import (
	"context"
	"fmt"
	"io"
	"log/slog"
)

const (
	MutationDelete = iota
	MutationInsert
	MutationUpdate
)

type MutationSet[T any] struct {
	tableInfo     TableInfo
	selectors     []ColumnAccessor
	condition     SQLExpression
	returning     []ColumnAccessor
	operationType int
}

func MakeMutationSet[T any](tableInfo TableInfo, selectors []ColumnAccessor, operationType int) MutationSet[T] {
	return MutationSet[T]{
		tableInfo:     tableInfo,
		selectors:     selectors,
		condition:     EmptyCondition,
		operationType: operationType}
}

// SQLOn returns the full SQL mutation query
func (m MutationSet[T]) SQLOn(w WriteContext) {
	if m.operationType == MutationInsert {
		mustWriteString(w, "INSERT INTO ")
		mustWriteString(w, fmt.Sprintf("%s.%s", m.tableInfo.Schema, m.tableInfo.Name))
		mustWriteString(w, " (")
		m.columnsSectionOn(m.selectors, w)
		mustWriteString(w, ")\nVALUES (")
		m.valuesSectionOn(w)
		mustWriteString(w, ")")
		if len(m.returning) > 0 {
			mustWriteString(w, "\nRETURNING ")
			m.columnsSectionOn(m.returning, w)
		}
		return
	}
	if m.operationType == MutationDelete {
		mustWriteString(w, "DELETE FROM\n")
		m.tableInfo.SQLOn(w)
		if m.condition != EmptyCondition {
			mustWriteString(w, "\nWHERE ")
			m.condition.SQLOn(w)
		}
		if len(m.returning) > 0 {
			mustWriteString(w, "\nRETURNING ")
			m.columnsSectionOn(m.returning, w)
		}
		return
	}
	if m.operationType == MutationUpdate {
		mustWriteString(w, "UPDATE ")
		m.tableInfo.SQLOn(w)
		mustWriteString(w, "\nSET ")
		m.setSectionOn(w)
		if m.condition != EmptyCondition {
			mustWriteString(w, "\nWHERE ")
		}
		m.condition.SQLOn(w)
		if len(m.returning) > 0 {
			mustWriteString(w, "\nRETURNING ")
			m.columnsSectionOn(m.returning, w)
		}
		return
	}
}

func (m MutationSet[T]) Where(condition SQLExpression) MutationSet[T] {
	m.condition = condition
	return m
}

func (m MutationSet[T]) Returning(columns ...ColumnAccessor) MutationSet[T] {
	m.returning = columns
	return m
}

// todo
func (m MutationSet[T]) On() MutationSet[T] {
	return m
}

// Pre: must be run inside transaction.
// The iterator is closed unless it has data to return (set via Returning).
// The iterator must be closed on error or after consuming all data.
func (m MutationSet[T]) Exec(ctx context.Context, conn querier, parameters ...*QueryParameter) ResultIterator[T] {
	// first collect parameters with query indices
	params := m.valuesToInsert(parameters)
	// then compose SQL
	query := SQL(m)
	// query or exe?
	if !m.canProduceResults() {
		ct, err := conn.Exec(ctx, query, params...)
		return &resultIterator[T]{queryError: err, commandTag: ct, params: params}
	}
	rows, err := conn.Query(ctx, query, params...)
	if err != nil {
		return &resultIterator[T]{queryError: err}
	}
	if !m.canProduceResults() {
		rows.Close()
	}
	// order the selectors once
	fds := rows.FieldDescriptions()
	ordered := make([]ColumnAccessor, len(fds))

	// create a map for faster lookup
	selectorMap := make(map[string]ColumnAccessor, len(m.returning))
	for _, sel := range m.returning {
		selectorMap[sel.Column().columnName] = sel
	}

	for i, fd := range fds {
		sel, ok := selectorMap[fd.Name]
		if !ok {
			// this should not happen
			return &resultIterator[T]{queryError: fmt.Errorf("selector not found for column %s", fd.Name)}
		}
		ordered[i] = sel
	}
	return &resultIterator[T]{rows: rows, orderedSelectors: ordered, params: params}
}

// valuesToInsert returns the parameters values for the mutation query.
// These are composed of all selectors and query arguments.
func (m MutationSet[T]) valuesToInsert(params []*QueryParameter) []any {
	args := make([]any, len(m.selectors)+len(params))
	for i, each := range m.selectors {
		args[i] = each.ValueToInsert()
	}
	for i, each := range params {
		argIndex := len(m.selectors) + i
		// update queryIndex
		each.queryIndex = argIndex + 1
		args[argIndex] = each.value
	}
	return args
}

func (m MutationSet[T]) canProduceResults() bool {
	return len(m.returning) > 0
}

func (m MutationSet[T]) columnsSectionOn(which []ColumnAccessor, buf io.Writer) {
	for i, each := range which {
		if i > 0 {
			mustWriteString(buf, ",")
		}
		mustWriteString(buf, each.Name())
	}
}

func (m MutationSet[T]) valuesSectionOn(buf io.Writer) {
	for i := range m.selectors {
		if i > 0 {
			mustWriteString(buf, ",")
		}
		mustWriteString(buf, fmt.Sprintf("$%d", i+1))
	}
}

func (m MutationSet[T]) setSectionOn(w io.Writer) {
	for i, each := range m.selectors {
		if i > 0 {
			mustWriteString(w, ",")
		}
		mustWriteString(w, fmt.Sprintf("%s = %s", each.Name(), each.SetSource(i+1)))
	}
}

// String implements the Stringer interface for MutationSet.
// It is used for logging.
func (m MutationSet[T]) String() string {
	return SQL(m)
}

// LogValue implements the LogValuer interface for MutationSet.
// It is used for slog.
func (m MutationSet[T]) LogValue() slog.Value {
	return slog.StringValue(SQL(m))
}
