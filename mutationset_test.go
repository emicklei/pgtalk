package pgtalk

import (
	"testing"
	"time"
)

func TestMutationSet_Insert(t *testing.T) {
	m := MakeMutationSet[poly](polyTable, polyColumns, MutationInsert)
	if got, want := oneliner(SQL(m)), "INSERT INTO public.polies (ftime,ffloat) VALUES ($1,$2)"; got != want {
		t.Errorf("got [%v:%T] want [%v:%T]", got, got, want, want)
	}
	{
		m := MakeMutationSet[poly](polyTable, polyColumns, MutationDelete)
		if got, want := oneliner(SQL(m)), "DELETE FROM public.polies p1"; got != want {
			t.Errorf("got [%v:%T] want [%v:%T]", got, got, want, want)
		}
	}
	{
		m := MakeMutationSet[poly](polyTable, polyColumns, MutationDelete)
		m = m.Where(polyFFloat.Equals(42.0))
		if got, want := oneliner(SQL(m)), "DELETE FROM public.polies p1 WHERE (p1.ffloat = 42)"; got != want {
			t.Errorf("got [%v:%T] want [%v:%T]", got, got, want, want)
		}
	}
	{
		toUpdate := []ColumnAccessor{}
		toUpdate = append(toUpdate, polyFFloat.Set(42.0))
		m := MakeMutationSet[poly](polyTable, toUpdate, MutationUpdate)
		if got, want := oneliner(SQL(m)), "UPDATE public.polies p1 SET ffloat = $1"; got != want {
			t.Errorf("got [%v:%T] want [%v:%T]", got, got, want, want)
		}
	}
	{
		toUpdate := []ColumnAccessor{}
		toUpdate = append(toUpdate, polyFFloat.Set(42.0))
		m := MakeMutationSet[poly](polyTable, toUpdate, MutationUpdate)
		m = m.Where(polyFFloat.Equals(12.0))
		if got, want := oneliner(SQL(m)), "UPDATE public.polies p1 SET ffloat = $1 WHERE (p1.ffloat = 12)"; got != want {
			t.Errorf("got [%v:%T] want [%v:%T]", got, got, want, want)
		}
	}
}

func TestInsertWithQueryArgument(t *testing.T) {
	toUpdate := []ColumnAccessor{}
	toUpdate = append(toUpdate, polyFFloat.Set(42.0))

	v12 := NewParameter(12.0)

	m := MakeMutationSet[poly](polyTable, toUpdate, MutationUpdate).Where(polyFFloat.Equals(v12))
	if got, want := oneliner(SQL(m)), "UPDATE public.polies p1 SET ffloat = $1 WHERE (p1.ffloat = ?)"; got != want {
		t.Errorf("got [%v:%T] want [%v:%T]", got, got, want, want)
	}
}

func TestInsertTSVector(t *testing.T) {
	toUpdate := []ColumnAccessor{}
	toUpdate = append(toUpdate, NewTSVector(ftsvector, "help me"))
	m := MakeMutationSet[poly](polyTable, toUpdate, MutationUpdate)
	if got, want := oneliner(SQL(m)), "UPDATE public.polies p1 SET ftsvector = to_tsvector($1)"; got != want {
		t.Errorf("got [%v:%T] want [%v:%T]", got, got, want, want)
	}
}

func TestMutationSetReturning(t *testing.T) {
	tests := []struct {
		name string
		set  MutationSet[poly]
		want string
	}{
		{
			name: "insert",
			set:  MakeMutationSet[poly](polyTable, polyColumns, MutationInsert).Returning(polyFUUID),
			want: "INSERT INTO public.polies (ftime,ffloat) VALUES ($1,$2) RETURNING fuuid",
		},
		{
			name: "update",
			set: MakeMutationSet[poly](polyTable, []ColumnAccessor{polyFFloat.Set(42)}, MutationUpdate).
				Where(polyFFloat.Equals(12.0)).
				Returning(polyFUUID),
			want: "UPDATE public.polies p1 SET ffloat = $1 WHERE (p1.ffloat = 12) RETURNING fuuid",
		},
		{
			name: "delete",
			set: MakeMutationSet[poly](polyTable, nil, MutationDelete).
				Where(polyFFloat.Equals(12.0)).
				Returning(polyFUUID),
			want: "DELETE FROM public.polies p1 WHERE (p1.ffloat = 12) RETURNING fuuid",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := oneliner(SQL(tt.set)); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestMutationValuesToInsertAssignsParameterIndexes(t *testing.T) {
	parameter := NewParameter(12.0)
	set := MakeMutationSet[poly](polyTable, []ColumnAccessor{polyFFloat.Set(42)}, MutationUpdate)

	got := set.valuesToInsert([]*QueryParameter{parameter})

	if len(got) != 2 || got[0] != float64(42) || got[1] != 12.0 {
		t.Fatalf("got values %v, want [42 12]", got)
	}
	if parameter.queryIndex != 2 {
		t.Errorf("parameter index = %d, want 2", parameter.queryIndex)
	}
}

func TestMutationBindsConditionAfterSetValues(t *testing.T) {
	set := MakeMutationSet[poly](polyTable, []ColumnAccessor{polyFFloat.Set(42)}, MutationUpdate).
		Where(polyFFloat.Equals(12.0))
	mock := newMockConnection(t)

	result := set.Exec(mock.ctx(), mock)
	if result.Err() != nil {
		t.Fatal(result.Err())
	}
	if got, want := mock.execSQL, "UPDATE public.polies p1 SET ffloat = $1 WHERE (p1.ffloat = $2)"; got != want {
		t.Errorf("executed SQL = %q, want %q", got, want)
	}
	if len(mock.execArgs) != 2 || mock.execArgs[0] != float64(42) || mock.execArgs[1] != float64(12) {
		t.Errorf("executed args = %v, want [42 12]", mock.execArgs)
	}
}

func TestBulkInsertRendersRowsAndFlattensValues(t *testing.T) {
	set, err := MakeBulkInsert[poly](polyTable,
		[]ColumnAccessor{polyFFloat.Set(42), polyFTime.Set(time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC))},
		[]ColumnAccessor{polyFFloat.Set(43), polyFTime.Set(time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC))},
	)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := oneliner(SQL(set)), "INSERT INTO public.polies (ffloat,ftime) VALUES ($1,$2),($3,$4)"; got != want {
		t.Errorf("SQL = %q, want %q", got, want)
	}

	got := set.valuesToInsert(nil)
	if len(got) != 4 || got[0] != float64(42) || got[1] != time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC) ||
		got[2] != float64(43) || got[3] != time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC) {
		t.Errorf("values = %v, want row-major values for both rows", got)
	}
	mock := newMockConnection(t)
	result := set.Exec(mock.ctx(), mock)
	if result.Err() != nil {
		t.Fatal(result.Err())
	}
	if mock.execSQL != "INSERT INTO public.polies (ffloat,ftime) VALUES ($1,$2),($3,$4)" {
		t.Errorf("executed SQL = %q", mock.execSQL)
	}
	if len(mock.execArgs) != 4 || mock.execArgs[0] != float64(42) || mock.execArgs[2] != float64(43) {
		t.Errorf("executed args = %v, want row-major values for both rows", mock.execArgs)
	}
}

func TestBulkInsertRejectsMismatchedColumns(t *testing.T) {
	_, err := MakeBulkInsert[poly](polyTable,
		[]ColumnAccessor{polyFFloat.Set(42)},
		[]ColumnAccessor{polyFTime.Set(time.Now())},
	)
	if err == nil {
		t.Fatal("expected mismatched columns to be rejected")
	}
}
