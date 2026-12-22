package pgtalk

import (
	"fmt"
	"strings"
)

const (
	validComparisonOperators = "= > < >= <= <>"
)

type binaryExpression struct {
	Operator string
	Left     SQLExpression
	Right    SQLExpression
}

func (o binaryExpression) SQLOn(w WriteContext) {
	mustWriteString(w, "(")
	o.Left.SQLOn(w)
	// inline comparison operators
	if strings.Contains(validComparisonOperators, o.Operator) {
		mustWriteString(w, " ")
	} else {
		mustWriteString(w, "\n\t")
	}
	mustWriteString(w, fmt.Sprintf("%s ", o.Operator))
	o.Right.SQLOn(w)
	mustWriteString(w, ")")
}

func makeBinaryOperator(left SQLExpression, operator string, right SQLExpression) binaryExpression {
	return binaryExpression{
		Left:     left,
		Operator: operator,
		Right:    right,
	}
}

func (o binaryExpression) And(right SQLExpression) SQLExpression {
	return binaryExpression{
		Left:     o,
		Operator: "AND",
		Right:    right,
	}
}

func (o binaryExpression) Or(right SQLExpression) SQLExpression {
	return binaryExpression{
		Left:     o,
		Operator: "OR",
		Right:    right,
	}
}

func (o binaryExpression) Like(pattern string) SQLExpression {
	return binaryExpression{
		Left:     o,
		Operator: "LIKE",
		Right:    valuePrinter{v: pattern},
	}
}

type betweenAnd struct {
	Column SQLExpression
	Begin  SQLExpression
	End    SQLExpression
}

func (b betweenAnd) SQLOn(w WriteContext) {
	mustWriteString(w, "(")
	b.Column.SQLOn(w)
	mustWriteString(w, " BETWEEN ")
	b.Begin.SQLOn(w)
	mustWriteString(w, " AND ")
	b.End.SQLOn(w)
	mustWriteString(w, ")")
}

func makeBetweenAnd(col SQLExpression, begin, end SQLExpression) betweenAnd {
	return betweenAnd{Column: col, Begin: begin, End: end}
}

type unaryExpression struct {
	Operator string
	Operand  SQLExpression
}

func (u unaryExpression) SQLOn(w WriteContext) {
	mustWriteString(w, fmt.Sprintf("%s (", u.Operator))
	u.Operand.SQLOn(w)
	mustWriteString(w, ")")
}

func (u unaryExpression) And(right SQLExpression) SQLExpression {
	return binaryExpression{
		Left:     u,
		Operator: "AND",
		Right:    right,
	}
}
func (u unaryExpression) Or(right SQLExpression) SQLExpression {
	return binaryExpression{
		Left:     u,
		Operator: "OR",
		Right:    right,
	}
}

type nullCheck struct {
	Operand SQLExpression
	// IsNot == true -> IS NOT NULL
	IsNot bool
}

func (n nullCheck) SQLOn(w WriteContext) {
	mustWriteString(w, "(")
	n.Operand.SQLOn(w)
	if n.IsNot {
		mustWriteString(w, " IS NOT NULL)")
		return
	}
	mustWriteString(w, " IS NULL)")
}

func (n nullCheck) And(right SQLExpression) SQLExpression {
	return makeBinaryOperator(n, "AND", right)
}

func (n nullCheck) Or(right SQLExpression) SQLExpression {
	return makeBinaryOperator(n, "OR", right)
}

// IsNotNull returns an expression with the IS NOT NULL condition
func IsNotNull(e SQLExpression) nullCheck {
	return nullCheck{Operand: e, IsNot: true}
}

// IsNull returns an expression with the IS NULL condition
func IsNull(e SQLExpression) nullCheck {
	return nullCheck{Operand: e, IsNot: false}
}

type constantExpression struct {
	v any
}

func makeConstantExpression(v any) constantExpression {
	return constantExpression{v: v}
}
func (c constantExpression) SQLOn(w WriteContext) {
	makeValuePrinter(c.v).SQLOn(w)
}
func (c constantExpression) Or(right SQLExpression) SQLExpression {
	return makeBinaryOperator(c, "OR", right)
}
func (c constantExpression) And(right SQLExpression) SQLExpression {
	return makeBinaryOperator(c, "AND", right)
}
