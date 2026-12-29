package pgtalk

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"github.com/emicklei/pgtalk/convert"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

var EmptyColumnAccessor = []ColumnAccessor{}

// ColumnAccessorSlice is a slice of ColumnAccessor
type ColumnAccessorSlice []ColumnAccessor

// Returns a ColumnAccessorSlice which can be initialized with a list of ColumnAccessor.
// This can be used to conditionally build a list of columns e.g when updating.
func NewColumns(cas ...ColumnAccessor) (list ColumnAccessorSlice) { return cas }

// Add appends a non-nil column accessor to the list
func (s *ColumnAccessorSlice) Add(c ColumnAccessor) {
	if c != nil {
		*s = append(*s, c)
	}
}

type valuePrinter struct {
	unimplementedBooleanExpression
	v any
}

func makeValuePrinter(v any) valuePrinter { return valuePrinter{v: v} }

func (p valuePrinter) SQLOn(w WriteContext) {
	if e, ok := p.v.(SQLWriter); ok {
		e.SQLOn(w)
		return
	}
	if pw, ok := w.(sqlParameterWriter); ok {
		if index, enabled := pw.addSQLParameter(p.v); enabled {
			mustWriteString(w, fmt.Sprintf("$%d", index))
			return
		}
	}
	// TODO rewrite using type switch
	if e, ok := p.v.(string); ok {
		mustWriteString(w, fmt.Sprintf("'%s'", e))
		return
	}
	if e, ok := p.v.(pgtype.UUID); ok {
		mustWriteString(w, fmt.Sprintf("'%s'::uuid", encodeUUID(e.Bytes)))
		return
	}
	if e, ok := p.v.(pgtype.Date); ok {
		mustWriteString(w, fmt.Sprintf("'%s'::date", toJSON(e)))
		return
	}
	if e, ok := p.v.(pgtype.Text); ok {
		mustWriteString(w, fmt.Sprintf("'%s'", e.String))
		return
	}
	if e, ok := p.v.(pgtype.Timestamptz); ok {
		// '2015-07-16 00:00:00'
		// RFC3339     = "2006-01-02T15:04:05Z07:00"
		mustWriteString(w, fmt.Sprintf("timestamp '%s'", e.Time.Format("2006-01-02 15:04:05")))
		return
	}
	if e, ok := p.v.(pgtype.Timestamp); ok {
		mustWriteString(w, fmt.Sprintf("timestamp '%s'", e.Time.Format("2006-01-02 15:04:05")))
		return
	}
	if e, ok := p.v.(uuid.UUID); ok {
		mustWriteString(w, fmt.Sprintf("'%s'::uuid", e.String()))
		return
	}
	if e, ok := p.v.(pgtype.Int4); ok {
		mustWriteString(w, fmt.Sprintf("%d", e.Int32))
		return
	}
	if e, ok := p.v.(pgtype.Int8); ok {
		mustWriteString(w, fmt.Sprintf("%d", e.Int64))
		return
	}
	if e, ok := p.v.(pgtype.Float4); ok {
		mustWriteString(w, fmt.Sprintf("%f", e.Float32))
		return
	}
	if e, ok := p.v.(pgtype.Float8); ok {
		mustWriteString(w, fmt.Sprintf("%f", e.Float64))
		return
	}
	mustWriteString(w, fmt.Sprintf("%v", p.v))
}

type unimplementedBooleanExpression struct{}

func (unimplementedBooleanExpression) And(e SQLExpression) SQLExpression { panic("unsupported And") }
func (unimplementedBooleanExpression) Or(e SQLExpression) SQLExpression  { panic("unsupported Or") }

// hack
func toJSON(m json.Marshaler) string {
	data, _ := m.MarshalJSON()
	return strings.Trim(string(data), "\"")
}

// encodeUUID converts a uuid byte array to UUID standard string form.
func encodeUUID(src [16]byte) string {
	return fmt.Sprintf("%x-%x-%x-%x-%x", src[0:4], src[4:6], src[6:8], src[8:10], src[10:16])
}

type valuesPrinter struct {
	unimplementedBooleanExpression
	vs []any
}

func (p valuesPrinter) SQLOn(w WriteContext) {
	mustWriteString(w, "(")
	for i, each := range p.vs {
		if i > 0 {
			mustWriteString(w, ",")
		}
		valuePrinter{v: each}.SQLOn(w)
	}
	mustWriteString(w, ")")
}

type literalString struct {
	unimplementedBooleanExpression
	value string
}

func newLiteralString(s string) literalString {
	return literalString{value: s}
}

func (l literalString) SQLOn(w WriteContext) {
	if pw, ok := w.(sqlParameterWriter); ok {
		if index, enabled := pw.addSQLParameter(l.value); enabled {
			mustWriteString(w, fmt.Sprintf("$%d", index))
			return
		}
	}
	mustWriteString(w, "'")
	mustWriteString(w, l.value)
	mustWriteString(w, "'")
}

type noCondition struct{}

var EmptyCondition SQLExpression = noCondition{}

func (n noCondition) SQLOn(w WriteContext) {}

// And returns the argument as the receiver is a no operation
func (n noCondition) And(ex SQLExpression) SQLExpression {
	return ex
}

// And returns the argument as the receiver is a no operation
func (n noCondition) Or(ex SQLExpression) SQLExpression {
	return ex
}

const (
	IsPrimary  = true
	NotPrimary = false
	NotNull    = true
	Nullable   = false
)

func writeAccessOn(list []ColumnAccessor, w WriteContext) {
	for i, each := range list {
		if i > 0 {
			mustWriteString(w, ",\n")
		}
		mustWriteString(w, "\t")
		each.SQLOn(w)
	}
}

func writeListOn(list []SQLWriter, w WriteContext) {
	for i, each := range list {
		if i > 0 {
			mustWriteString(w, ",\n")
		}
		mustWriteString(w, "\t")
		each.SQLOn(w)
	}
}

const HideNilValues = true

func StringWithFields(v any, includePresent bool) string {
	vt := reflect.TypeOf(v)
	if vt.Kind() == reflect.Pointer {
		vt = vt.Elem()
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Pointer {
		rv = rv.Elem()
	}
	b := new(bytes.Buffer)
	fmt.Fprint(b, vt.PkgPath())
	fmt.Fprint(b, ".")
	fmt.Fprint(b, vt.Name())
	fmt.Fprint(b, "{")
	for i := 0; i < vt.NumField(); i++ {
		f := vt.Field(i)
		if !f.IsExported() {
			continue
		}
		fv := rv.Field(i)
		if fv.IsZero() {
			continue
		}
		var fi any
		// check fields that have pointer type
		if fv.Kind() == reflect.Pointer {
			fi = fv.Elem().Interface()
		} else {
			fi = fv.Interface()
		}
		// StringWithFields is for debugging purposes so we try to display the xxx-xxx-xxx representation of a UUID
		if uid, ok := fi.(pgtype.UUID); ok {
			fmt.Fprintf(b, "%s:%s ", f.Name, convert.UUIDToString(uid))
		} else {
			fmt.Fprintf(b, "%s:%v ", f.Name, fi)
		}
	}
	fmt.Fprint(b, "}")
	return b.String()
}

type SQLLiteral struct {
	Literal string
}

func (l SQLLiteral) SQLOn(w WriteContext) {
	mustWriteString(w, l.Literal)
}
