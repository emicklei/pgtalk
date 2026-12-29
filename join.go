package pgtalk

import (
	"context"
	"fmt"
	"io"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

type joinType int

const (
	innerJoinType joinType = iota
	leftOuterJoinType
	rightOuterJoinType
	fullOuterJoinType
)

type join struct {
	preparedName string
	leftSet      querySet
	rightSet     querySet
	condition    SQLExpression
	joinType     joinType
	limit        int
	offset       int
}

func (i join) SQLOn(w WriteContext) {
	mustWriteString(w, "SELECT\n")
	if i.leftSet == nil {
		mustWriteString(w, "ERROR: no left queryset set")
		return
	}
	if i.rightSet == nil {
		mustWriteString(w, "ERROR: no right queryset set")
		return
	}
	left := i.leftSet.selectAccessors()
	wl := i.leftSet.augmentedContext(w)
	wr := i.rightSet.augmentedContext(w)
	writeAccessOn(left, wl)
	right := i.rightSet.selectAccessors()
	if len(right) > 0 {
		mustWriteString(wl, ",")
	}
	writeAccessOn(right, wr)
	mustWriteString(w, "\nFROM ")
	i.leftSet.fromSectionOn(wl)
	writeJoinType(i.joinType, w)
	i.rightSet.fromSectionOn(wr)
	mustWriteString(w, "\nON ")
	if i.condition == nil {
		mustWriteString(w, "ERROR: no condition set")
		return
	}
	i.condition.SQLOn(w) // TODO which tableInfo to use?
	if _, ok := i.leftSet.whereCondition().(noCondition); !ok {
		mustWriteString(wl, "\nWHERE ")
		i.leftSet.whereCondition().SQLOn(wl)
	}
	if i.limit > 0 {
		mustWriteString(wl, fmt.Sprintf("\nLIMIT %d", i.limit))
	}
	if i.offset > 0 {
		mustWriteString(wl, fmt.Sprintf("\nOFFSET %d", i.offset))
	}
	// TODO RightSet where
}

func writeJoinType(t joinType, w io.Writer) {
	switch t {
	case innerJoinType:
		mustWriteString(w, "\nINNER JOIN ")
	case leftOuterJoinType:
		mustWriteString(w, "\nLEFT OUTER JOIN ")
	case rightOuterJoinType:
		mustWriteString(w, "\nRIGHT OUTER JOIN ")
	case fullOuterJoinType:
		mustWriteString(w, "\nFULL OUTER JOIN ")
	}
}

func (i join) Named(preparedName string) join {
	i.preparedName = preparedName
	return i
}

func (i join) On(condition SQLExpression) join {
	i.condition = condition
	return i
}

func (i join) Limit(limit int) join {
	i.limit = limit
	return i
}

func (i join) Offset(offset int) join {
	i.offset = offset
	return i
}

func (i join) Join(q querySet) (m multiJoin) {
	m.sets = append(m.sets, i.leftSet, i.rightSet, q)
	m.joinTypes = append(m.joinTypes, i.joinType, innerJoinType)
	m.conditions = append(m.conditions, i.condition)
	return
}

func (i join) RightJoin(q querySet) (m multiJoin) {
	m.sets = append(m.sets, i.leftSet, i.rightSet, q)
	m.joinTypes = append(m.joinTypes, i.joinType, rightOuterJoinType)
	m.conditions = append(m.conditions, i.condition)
	return
}

func (i join) LeftOuterJoin(q querySet) (m multiJoin) {
	m.sets = append(m.sets, i.leftSet, i.rightSet, q)
	m.joinTypes = append(m.joinTypes, i.joinType, leftOuterJoinType)
	m.conditions = append(m.conditions, i.condition)
	return
}

func (i join) FullOuterJoin(q querySet) (m multiJoin) {
	m.sets = append(m.sets, i.leftSet, i.rightSet, q)
	m.joinTypes = append(m.joinTypes, i.joinType, fullOuterJoinType)
	m.conditions = append(m.conditions, i.condition)
	return
}

func (i join) Exec(ctx context.Context, conn querier, parameters ...*QueryParameter) (it joinResultIterator, err error) {
	params := argumentValues(parameters)
	sql, params := parameterizedSQL(i, params)
	sql, err = prepareNamedQuery(ctx, conn, i.preparedName, sql)
	if err != nil {
		return joinResultIterator{queryError: err}, err
	}
	rows, err := conn.Query(ctx, sql, params...)
	result := joinResultIterator{queryError: err, leftSet: i.leftSet, rightSet: i.rightSet, rows: rows}
	if err == nil {
		result.scanPlan = newScanPlan(rows, []querySet{i.leftSet, i.rightSet}, false)
	}
	return result, err
}

type joinResultIterator struct {
	queryError error
	leftSet    querySet
	rightSet   querySet
	rows       pgx.Rows
	scanPlan   *scanPlan
}

func (i *joinResultIterator) HasNext() bool {
	if i.queryError != nil {
		return false
	}
	if i.rows.Next() {
		return true
	} else {
		i.rows.Close()
	}
	return false
}

func (i *joinResultIterator) Err() error {
	if i.queryError != nil {
		return i.queryError
	}
	return i.rows.Err()
}

// Next scans the row values into structs (models)
// models can have a nil element which means skip scanning values into that model.
func (i *joinResultIterator) Next(left any, right any) error {
	if i.queryError != nil {
		return i.queryError
	}
	return i.scanPlan.scan(i.rows, []any{left, right})
}

type multiJoin struct {
	preparedName string
	sets         []querySet
	joinTypes    []joinType
	conditions   []SQLExpression
	limit        int
	offset       int
}

// Limit is a SQL instruction
func (m multiJoin) Limit(limit int) multiJoin { m.limit = limit; return m }

func (m multiJoin) Offset(offset int) multiJoin {
	m.offset = offset
	return m
}

func (m multiJoin) On(condition SQLExpression) multiJoin {
	m.conditions = append(m.conditions, condition)
	return m
}

func (m multiJoin) LeftOuterJoin(q querySet) multiJoin {
	m.sets = append(m.sets, q)
	m.joinTypes = append(m.joinTypes, leftOuterJoinType)
	return m
}

func (m multiJoin) Join(q querySet) multiJoin {
	m.sets = append(m.sets, q)
	m.joinTypes = append(m.joinTypes, innerJoinType)
	return m
}

func (m multiJoin) RightOuterJoin(q querySet) multiJoin {
	m.sets = append(m.sets, q)
	m.joinTypes = append(m.joinTypes, rightOuterJoinType)
	return m
}

func (m multiJoin) FullOuterJoin(q querySet) multiJoin {
	m.sets = append(m.sets, q)
	m.joinTypes = append(m.joinTypes, fullOuterJoinType)
	return m
}

func (m multiJoin) Named(preparedName string) multiJoin {
	m.preparedName = preparedName
	return m
}

func (m multiJoin) Exec(ctx context.Context, conn querier) (*multiJoinResultIterator, error) {
	sql, params := parameterizedSQL(m, nil)
	sql, err := prepareNamedQuery(ctx, conn, m.preparedName, sql)
	if err != nil {
		return &multiJoinResultIterator{queryError: err}, err
	}
	rows, err := conn.Query(ctx, sql, params...)
	result := &multiJoinResultIterator{queryError: err, querySets: m.sets, rows: rows}
	if err == nil {
		result.scanPlan = newScanPlan(rows, m.sets, true)
	}
	return result, err
}

func (m multiJoin) SQLOn(w WriteContext) {
	mustWriteString(w, "SELECT ")
	for i, each := range m.sets {
		if i > 0 && len(each.selectAccessors()) > 0 {
			mustWriteString(w, ",")
		}
		writeAccessOn(each.selectAccessors(), w)
	}
	mustWriteString(w, " FROM ")
	first := m.sets[0]
	first.fromSectionOn(w)
	// collect all conditions from all sets
	wheres := []SQLWriter{}
	for _, each := range m.sets {
		if each.whereCondition() != EmptyCondition {
			wheres = append(wheres, each.whereCondition())
		}
	}
	for j := range m.joinTypes {
		jt := m.joinTypes[j]
		writeJoinType(jt, w)
		set := m.sets[j+1]
		set.fromSectionOn(w)
		if j < len(m.conditions) {
			mustWriteString(w, " ON ")
			m.conditions[j].SQLOn(w)
		}
	}
	if len(wheres) > 0 {
		mustWriteString(w, " WHERE ")
		for i, each := range wheres {
			if i > 0 {
				mustWriteString(w, " AND ")
			}
			each.SQLOn(w)
		}
	}
	if m.limit > 0 {
		mustWriteString(w, fmt.Sprintf(" LIMIT %d", m.limit))
	}
	if m.offset > 0 {
		mustWriteString(w, fmt.Sprintf("\nOFFSET %d", m.offset))
	}
}

type multiJoinResultIterator struct {
	queryError error
	querySets  []querySet
	rows       pgx.Rows
	scanPlan   *scanPlan
}

func (i *multiJoinResultIterator) Err() error {
	if i.queryError != nil {
		return i.queryError
	}
	return i.rows.Err()
}

func (i *multiJoinResultIterator) HasNext() bool {
	if i.queryError != nil {
		return false
	}
	if i.rows.Next() {
		return true
	} else {
		i.rows.Close()
	}
	return false
}

// Next scans the row values into structs (models)
// models can have a nil element which means skip scanning values into that model.
func (i *multiJoinResultIterator) Next(models ...any) error {
	if i.queryError != nil {
		return i.queryError
	}
	// count non-empty querysets
	countNonEmpty := 0
	for _, each := range i.querySets {
		if len(each.selectAccessors()) != 0 {
			countNonEmpty++
		}
	}
	// check models count matches
	if mc, qc := len(models), countNonEmpty; mc != qc {
		return fmt.Errorf("number of models [%d] does not match select count [%d]", mc, qc)
	}
	return i.scanPlan.scan(i.rows, models)
}

type scanTarget struct {
	accessors    []ColumnAccessor
	fields       []pgconn.FieldDescription
	destinations []any
	modelIndex   int
}

type scanPlan struct {
	typeMap *pgtype.Map
	targets []scanTarget
}

func newScanPlan(rows pgx.Rows, querySets []querySet, compactEmptySets bool) *scanPlan {
	fields := rows.FieldDescriptions()
	plan := &scanPlan{
		typeMap: rows.Conn().TypeMap(),
		targets: make([]scanTarget, 0, len(querySets)),
	}
	offset := 0
	modelIndex := 0
	for index, set := range querySets {
		accessors := set.selectAccessors()
		end := offset + len(accessors)
		target := scanTarget{
			accessors:    accessors,
			fields:       fields[offset:end],
			destinations: make([]any, len(accessors)),
			modelIndex:   index,
		}
		if compactEmptySets && len(accessors) == 0 {
			offset = end
			continue
		}
		if compactEmptySets {
			target.modelIndex = modelIndex
			modelIndex++
		}
		plan.targets = append(plan.targets, target)
		offset = end
	}
	return plan
}

// scan writes each set's selected fields into its corresponding model.
func (p *scanPlan) scan(rows pgx.Rows, models []any) error {
	raw := rows.RawValues()
	offset := 0
	for index := range p.targets {
		target := &p.targets[index]
		end := offset + len(target.accessors)
		subvalues := raw[offset:end]
		offset = end
		model := models[target.modelIndex]
		if model == nil || hasNullsOnly(subvalues) {
			continue
		}
		for i, accessor := range target.accessors {
			target.destinations[i] = accessor.FieldValueToScan(model)
		}
		if err := pgx.ScanRow(p.typeMap, target.fields, subvalues, target.destinations...); err != nil {
			return err
		}
	}
	return nil
}

func hasNullsOnly(sub [][]byte) bool {
	for _, each := range sub {
		if len(each) != 0 {
			return false
		}
	}
	return true
}

func (m multiJoin) String() string {
	return SQL(m)
}
