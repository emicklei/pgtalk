package test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var testConnect *pgx.Conn

func TestMain(m *testing.M) {
	connectionString := os.Getenv("PGTALK_CONN")
	if len(connectionString) == 0 {
		println("no database env set")
		return
	}
	fmt.Println("db open ...", connectionString)
	conn, err := pgx.Connect(context.Background(), connectionString)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Unable to connect to database: %v\n", err)
		println("no database available so tests in this package are skipped")
		os.Exit(0)
	}
	testConnect = conn
	if err := ensureTables(conn); err != nil {
		fmt.Println("DB WARN:", err)
	}
	uuid.EnableRandPool()
	code := m.Run()
	fmt.Println("... db close")
	if err := conn.Close(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "unable to close database connection: %v\n", err)
		if code == 0 {
			code = 1
		}
	}
	os.Exit(code)
}

func ensureTables(conn *pgx.Conn) error {
	ctx := context.Background()
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	_, err = conn.Exec(ctx, `
	drop table IF EXISTS things;
	create table things(
		id uuid,
		tDate date,
		tTimestamp timestamp without time zone,
		TJSONB jsonb,
		TJSON json,
		tText text,
		tNumeric numeric,
		tDecimal decimal,
		tTextArray text[],
		tInterval interval,
		tReal real
	);
	drop table IF EXISTS products;
	create table products(
		id serial primary key,
		created_at  timestamp with time zone,
		updated_at  timestamp with time zone,
		deleted_at  timestamp with time zone,
		code       text,
		price      bigint,
		category_id integer			
	);
	drop table IF EXISTS categories;
	create table categories(
		id serial primary key,
		title character varying(255),
		title_tokens tsvector
	);
	drop table IF EXISTS new_types;
	create table new_types(
		id serial primary key,
		a_smallint smallint,
		a_real real,
		a_time time,
		a_xml xml,
		a_money money,
		a_char char(4),
		a_line line,
		a_lseg lseg,
		a_box box,
		a_path path,
		a_polygon polygon,
		a_circle circle,
		a_cidr cidr,
		a_inet inet,
		a_macaddr macaddr,
		a_bit bit(8),
		a_varbit bit varying(8)
	);
	`)
	if err != nil {
		if rollbackErr := tx.Rollback(ctx); rollbackErr != nil {
			return errors.Join(err, fmt.Errorf("unable to roll back table setup: %w", rollbackErr))
		}
		return err
	}
	return tx.Commit(ctx)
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

func oneliner(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(s, "\t", " "), "\n", " "), "  ", " ")
}
