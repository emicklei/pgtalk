package pgtalk

import (
	"io"
	"testing"
)

type configuredWriter struct {
	n   int
	err error
}

func (w configuredWriter) Write([]byte) (int, error) {
	return w.n, w.err
}

func TestLazySQL(t *testing.T) {
	q := MakeQuerySet[poly](polyTable, polyTable.Columns)
	q.condition = IsNotNull(polyFUUID)
	if got, want := q.String(), "SELECT FROM public.polies p1 WHERE (p1.fuuid IS NOT NULL)"; got != want {
		t.Errorf("got [%[1]v:%[1]T] want [%[2]v:%[2]T]", got, want)
	}
}

func TestMustWriteStringPanicsOnWriteFailure(t *testing.T) {
	for name, writer := range map[string]configuredWriter{
		"error":       {err: io.ErrClosedPipe},
		"short write": {},
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("expected write failure to panic")
				}
			}()
			mustWriteString(writer, "sql")
		})
	}
}
