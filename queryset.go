package pgtalk

import (
	"context"
	"fmt"
	"log/slog"
	"reflect"
)

type QuerySet[T any] struct {
	unimplementedBooleanExpression
	preparedName       string
	tableInfo          TableInfo
	tableAliasOverride string
	selectors          []ColumnAccessor
	distinct           bool
	condition          SQLWriter
	limit              int
	offset             int
	groupBy            []ColumnAccessor
	having             SQLExpression
	orderBy            []SQLWriter
	sortOption         string
	selectFor          string
	skipLocked         bool
}

func MakeQuerySet[T any](tableInfo TableInfo, selectors []ColumnAccessor) QuerySet[T] {
	return QuerySet[T]{
		tableInfo: tableInfo,
		selectors: selectors,
		condition: EmptyCondition}
}

// querySet
func (q QuerySet[T]) selectAccessors() []ColumnAccessor { return q.selectors }
func (q QuerySet[T]) whereCondition() SQLWriter         { return q.condition }
func (q QuerySet[T]) fromSectionOn(w WriteContext) {
	mustWriteString(w, fmt.Sprintf("%s.%s %s", q.tableInfo.Schema, q.tableInfo.Name, w.TableAlias(q.tableInfo.Name, q.tableInfo.Alias)))
}

func (q QuerySet[T]) augmentedContext(w WriteContext) WriteContext {
	if q.tableAliasOverride != "" {
		return w.WithAlias(q.tableInfo.Name, q.tableAliasOverride)
	}
	return w
}

func (q QuerySet[T]) SQLOn(w WriteContext) {
	w = q.augmentedContext(w)
	mustWriteString(w, "SELECT")
	if q.distinct {
		mustWriteString(w, " DISTINCT\n")
	} else {
		mustWriteString(w, "\n")
	}
	writeAccessOn(q.selectors, w)
	mustWriteString(w, "\nFROM ")
	q.fromSectionOn(w)
	if _, ok := q.condition.(noCondition); !ok {
		mustWriteString(w, "\nWHERE ")
		q.condition.SQLOn(w)
	}
	if len(q.groupBy) > 0 {
		mustWriteString(w, "\nGROUP BY\n")
		writeAccessOn(q.groupBy, w)
	}
	if q.having != nil {
		mustWriteString(w, "\nHAVING ")
		q.having.SQLOn(w)
	}
	if len(q.orderBy) > 0 {
		mustWriteString(w, "\nORDER BY\n")
		writeListOn(q.orderBy, w)
	}
	if q.sortOption != "" {
		mustWriteString(w, " "+q.sortOption)
	}
	if q.limit > 0 {
		mustWriteString(w, fmt.Sprintf("\nLIMIT %d", q.limit))
	}
	if q.offset > 0 {
		mustWriteString(w, fmt.Sprintf("\nOFFSET %d", q.offset))
	}
	if q.selectFor != "" {
		mustWriteString(w, fmt.Sprintf("\nFOR %s", q.selectFor))
	}
	if q.skipLocked {
		mustWriteString(w, "\nSKIP LOCKED")
	}
}

// TableAlias will override the default table or view alias
func (q QuerySet[T]) TableAlias(alias string) QuerySet[T] { q.tableAliasOverride = alias; return q }

// Named sets the name for preparing the statement
func (q QuerySet[T]) Named(preparedName string) QuerySet[T] { q.preparedName = preparedName; return q }

// Distinct is a SQL instruction
func (q QuerySet[T]) Distinct() QuerySet[T] { q.distinct = true; return q }

// Ascending is a SQL instruction for ASC sort option
func (q QuerySet[T]) Ascending() QuerySet[T] { q.sortOption = "ASC"; return q }

// Descending is a SQL instruction for DESC sort option
func (q QuerySet[T]) Descending() QuerySet[T] { q.sortOption = "DESC"; return q }

// Where is a SQL instruction
func (q QuerySet[T]) Where(condition SQLExpression) QuerySet[T] { q.condition = condition; return q }

// Limit is a SQL instruction
func (q QuerySet[T]) Limit(limit int) QuerySet[T] { q.limit = limit; return q }

// Offset is a SQL instruction
func (q QuerySet[T]) Offset(offset int) QuerySet[T] { q.offset = offset; return q }

// GroupBy is a SQL instruction
func (q QuerySet[T]) GroupBy(cas ...ColumnAccessor) QuerySet[T] {
	q.groupBy = cas
	return q
}
func (q QuerySet[T]) Having(condition SQLExpression) QuerySet[T] { q.having = condition; return q }
func (q QuerySet[T]) OrderBy(cas ...SQLWriter) QuerySet[T] {
	q.orderBy = cas
	return q
}

func (q QuerySet[T]) Exists() unaryExpression {
	return unaryExpression{Operator: "EXISTS", Operand: q}
}

func (d QuerySet[T]) Iterate(ctx context.Context, conn querier, parameters ...*QueryParameter) (*resultIterator[T], error) {
	params := argumentValues(parameters)
	query, params := parameterizedSQL(d, params)
	query, err := prepareNamedQuery(ctx, conn, d.preparedName, query)
	if err != nil {
		return nil, err
	}
	rows, err := conn.Query(ctx, query, params...)
	if err != nil {
		return nil, err
	}
	// order the selectors once
	fds := rows.FieldDescriptions()
	ordered := make([]ColumnAccessor, len(fds))

	// create a map for faster lookup
	selectorMap := make(map[string]ColumnAccessor, len(d.selectors))
	for _, sel := range d.selectors {
		selectorMap[sel.Column().columnName] = sel
	}

	for i, fd := range fds {
		sel, ok := selectorMap[fd.Name]
		if !ok {
			return nil, fmt.Errorf("no selector found for field '%s'", fd.Name)
		}
		ordered[i] = sel
	}

	return &resultIterator[T]{
		queryError:       err,
		rows:             rows,
		orderedSelectors: ordered,
		params:           params,
		scanValues:       make([]any, len(ordered)),
	}, err
}

func (d QuerySet[T]) Exec(ctx context.Context, conn querier, parameters ...*QueryParameter) (list []*T, err error) {
	params := argumentValues(parameters)
	query, params := parameterizedSQL(d, params)
	query, err = prepareNamedQuery(ctx, conn, d.preparedName, query)
	if err != nil {
		return nil, err
	}
	rows, err := conn.Query(ctx, query, params...)
	if err != nil {
		return
	}
	defer rows.Close()
	sw := make([]any, len(d.selectors))
	for rows.Next() {
		entity := new(T)
		for i, each := range d.selectors {
			sw[i] = each.FieldValueToScan(entity)
		}
		if err := rows.Scan(sw...); err != nil {
			return list, err
		}
		list = append(list, entity)
	}
	return
}

// ExecIntoMaps executes the query and returns a list of generic maps (column->value).
// This can be used if you do not want to get full records types or have multiple custom values.
func (d QuerySet[T]) ExecIntoMaps(ctx context.Context, conn querier, parameters ...*QueryParameter) (list []map[string]any, err error) {
	params := argumentValues(parameters)
	query, params := parameterizedSQL(d, params)
	query, err = prepareNamedQuery(ctx, conn, d.preparedName, query)
	if err != nil {
		return nil, err
	}
	return execIntoMapsWithValues(ctx, conn, query, d.selectors, params...)
}

func execIntoMapsWithValues(ctx context.Context, conn querier, query string, selectors []ColumnAccessor, params ...any) (list []map[string]any, err error) {
	rows, err := conn.Query(ctx, query, params...)
	if err != nil {
		return
	}
	defer rows.Close()
	sw := make([]any, 0, len(selectors))
	for rows.Next() {
		sw = sw[:0]
		for _, each := range selectors {
			sw = each.AppendScannable(sw)
		}
		if err := rows.Scan(sw...); err != nil {
			return list, err
		}
		row := make(map[string]any, len(selectors))
		for i, each := range selectors {
			// sw[i] is the address of the valueToInsert of each (ColumnAccessor)
			// use reflect version of dereferencing
			rv := reflect.ValueOf(sw[i])
			row[each.Column().columnName] = rv.Elem().Interface()
		}
		list = append(list, row)
	}
	return
}

func (d QuerySet[T]) Join(otherQuerySet querySet) join {
	return join{
		leftSet:  d,
		rightSet: otherQuerySet,
		joinType: innerJoinType,
	}
}

func (d QuerySet[T]) LeftOuterJoin(otherQuerySet querySet) join {
	return join{
		leftSet:  d,
		rightSet: otherQuerySet,
		joinType: leftOuterJoinType,
	}
}

// Deprecated: use RightOuterJoin
func (d QuerySet[T]) RightJoin(otherQuerySet querySet) join {
	return d.RightOuterJoin(otherQuerySet)
}

func (d QuerySet[T]) RightOuterJoin(otherQuerySet querySet) join {
	return join{
		leftSet:  d,
		rightSet: otherQuerySet,
		joinType: rightOuterJoinType,
	}
}

func (d QuerySet[T]) FullJoin(otherQuerySet querySet) join {
	return join{
		leftSet:  d,
		rightSet: otherQuerySet,
		joinType: fullOuterJoinType,
	}
}

type SQL_FOR string

const (
	FOR_UPDATE        SQL_FOR = "UPDATE"
	FOR_NO_KEY_UPDATE SQL_FOR = "NO KEY UPDATE"
	FOR_SHARE         SQL_FOR = "SHARE"
	FOR_KEY_SHARE     SQL_FOR = "KEY SHARE"
)

func (d QuerySet[T]) For(f SQL_FOR) QuerySet[T] {
	d.selectFor = string(f)
	return d
}

func (d QuerySet[T]) SkipLocked() QuerySet[T] {
	d.skipLocked = true
	return d
}

// There are some mandatory rules for UNION operations such as the
// number of columns, data types, and other columns must be the same
// in both UNION statements for the UNION operator to work correctly.
func (d QuerySet[T]) Union(o QueryCombineable, all ...bool) QueryCombineable {
	return queryCombination{
		left:     d,
		operator: combineOperator("UNION", all...),
		right:    o,
	}
}

// There are some mandatory rules for EXCEPT operations such as the
// number of columns, data types, and other columns must be the same
// in both EXCEPT statements for the EXCEPT operator to work correctly.
func (d QuerySet[T]) Except(o QueryCombineable, all ...bool) QueryCombineable {
	return queryCombination{
		left:     d,
		operator: combineOperator("EXCEPT", all...),
		right:    o,
	}
}

// There are some mandatory rules for INTERSECT operations such as the
// number of columns, data types, and other columns must be the same
// in both INTERSECT statements for the INTERSECT operator to work correctly.
func (d QuerySet[T]) Intersect(o QueryCombineable, all ...bool) QueryCombineable {
	return queryCombination{
		left:     d,
		operator: combineOperator("INTERSECT", all...),
		right:    o,
	}
}

// String implements the Stringer interface for QuerySet.
// It is used for logging.
func (d QuerySet[T]) String() string {
	return SQL(d)
}

// LogValue implements the LogValuer interface for MutationSet.
// It is used for slog.
func (d QuerySet[T]) LogValue() slog.Value {
	return slog.StringValue(SQL(d))
}
