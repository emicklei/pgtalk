package pgtalk

import "testing"

func TestJoinSQLForJoinTypes(t *testing.T) {
	rightTable := TableInfo{Name: "other_polies", Schema: "public", Alias: "p2"}
	rightColumn := NewFloat64Access(MakeColumnInfo(rightTable, "ffloat", NotPrimary, Nullable, 1), nil)
	left := MakeQuerySet[poly](polyTable, []ColumnAccessor{polyFFloat})
	right := MakeQuerySet[poly](rightTable, []ColumnAccessor{rightColumn})
	condition := polyFFloat.Equals(rightColumn)

	tests := []struct {
		name  string
		build func() join
		type_ string
	}{
		{name: "inner", build: func() join { return left.Join(right).On(condition) }, type_: "INNER"},
		{name: "left outer", build: func() join { return left.LeftOuterJoin(right).On(condition) }, type_: "LEFT OUTER"},
		{name: "right outer", build: func() join { return left.RightOuterJoin(right).On(condition) }, type_: "RIGHT OUTER"},
		{name: "full outer", build: func() join { return left.FullJoin(right).On(condition) }, type_: "FULL OUTER"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, want := SQL(tt.build()), "SELECT p1.ffloat, p2.ffloat FROM public.polies p1 "+tt.type_+" JOIN public.other_polies p2 ON (p1.ffloat = p2.ffloat)"
			if got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}

func TestMultiJoinSQLIncludesFiltersAndPagination(t *testing.T) {
	rightTable := TableInfo{Name: "other_polies", Schema: "public", Alias: "p2"}
	thirdTable := TableInfo{Name: "third_polies", Schema: "public", Alias: "p3"}
	rightColumn := NewFloat64Access(MakeColumnInfo(rightTable, "ffloat", NotPrimary, Nullable, 1), nil)
	thirdColumn := NewFloat64Access(MakeColumnInfo(thirdTable, "ffloat", NotPrimary, Nullable, 1), nil)

	left := MakeQuerySet[poly](polyTable, []ColumnAccessor{polyFFloat})
	right := MakeQuerySet[poly](rightTable, []ColumnAccessor{rightColumn}).
		Where(rightColumn.Compare(">", 10.0))
	third := MakeQuerySet[poly](thirdTable, []ColumnAccessor{thirdColumn})

	query := left.LeftOuterJoin(right).
		On(polyFFloat.Equals(rightColumn)).
		Join(third).
		On(rightColumn.Equals(thirdColumn)).
		Limit(5).
		Offset(2)

	got, want := SQL(query), "SELECT p1.ffloat, p2.ffloat, p3.ffloat FROM public.polies p1 LEFT OUTER JOIN public.other_polies p2 ON (p1.ffloat = p2.ffloat) INNER JOIN public.third_polies p3 ON (p2.ffloat = p3.ffloat) WHERE (p2.ffloat > 10) LIMIT 5 OFFSET 2"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
