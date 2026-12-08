package db

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"my-ple-backend/model"
)

func TestSubmitOvertimeQueryFailure(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL required")
	}
	conn, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	if _, err := conn.Exec(`CREATE TEMP TABLE overtime_sheets(id uuid, user_id uuid, period date, status text, version int);
		CREATE TEMP TABLE overtime_entries(sheet_id uuid)`); err != nil {
		t.Fatal(err)
	}
	database := NewDatabase(conn)
	user := NewID()
	submit := func() error {
		_, err := database.SubmitOvertimeSheet(context.Background(), user, "2026-12", 0)
		return err
	}
	if err := submit(); !errors.Is(err, ErrOvertimeInvalid) {
		t.Fatalf("missing sheet: %v", err)
	}
	if _, err := conn.Exec("INSERT INTO overtime_sheets VALUES ($1,$2,'2026-12-01','DRAFT',0)", NewID(), user); err != nil {
		t.Fatal(err)
	}
	if err := submit(); !errors.Is(err, ErrOvertimeInvalid) {
		t.Fatalf("empty sheet: %v", err)
	}
	if _, err := conn.Exec("ALTER TABLE pg_temp.overtime_entries RENAME COLUMN sheet_id TO other_id"); err != nil {
		t.Fatal(err)
	}
	var dbErr *pgconn.PgError
	if err := submit(); !errors.As(err, &dbErr) || dbErr.Code != "42703" {
		t.Fatalf("expected PostgreSQL undefined_column, got %v", err)
	}
}

func TestNormalizeOvertimeEntriesClassifiesAndAuditsOverrides(t *testing.T) {
	items, err := normalizeOvertimeEntries("2026-10", []model.OvertimeEntryInput{
		{WorkDate: "2026-10-10", StartTime: "08:00", EndTime: "10:00", DayType: "HOLIDAY", Project: "internal", Description: "Testing"},
		{WorkDate: "2026-10-12", StartTime: "08:00", EndTime: "10:00", DayType: "HOLIDAY", OverrideReason: "Tanggal merah", Project: "internal", Description: "Support"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if items[0].IsOverride || !items[1].IsOverride || items[1].OverrideReason != "Tanggal merah" {
		t.Fatalf("unexpected override state: %#v", items)
	}
}

func TestNormalizeOvertimeEntriesRejectsUnexplainedOverride(t *testing.T) {
	_, err := normalizeOvertimeEntries("2026-10", []model.OvertimeEntryInput{{WorkDate: "2026-10-12", StartTime: "08:00", EndTime: "10:00", DayType: "HOLIDAY", Project: "internal", Description: "Support"}})
	if err == nil {
		t.Fatal("expected unexplained override to fail")
	}
}

func TestNormalizeOvertimeEntriesUsesRoundedActualForPayment(t *testing.T) {
	for _, end := range []string{"18:29", "18:30"} {
		items, err := normalizeOvertimeEntries("2026-10", []model.OvertimeEntryInput{
			{WorkDate: "2026-10-12", StartTime: "17:00", EndTime: end, DayType: "WORKDAY", Project: "internal", Description: "Support"},
		})
		if err != nil {
			t.Fatal(err)
		}
		want := 60
		if end == "18:30" {
			want = 120
		}
		if items[0].ActualMinutes != want || items[0].WeightedMinutes != want {
			t.Fatalf("end=%s: got actual=%d weighted=%d, want %d", end, items[0].ActualMinutes, items[0].WeightedMinutes, want)
		}
	}
}

func TestNormalizeOvertimeEntriesRejectsRoundedZero(t *testing.T) {
	_, err := normalizeOvertimeEntries("2026-10", []model.OvertimeEntryInput{
		{WorkDate: "2026-10-12", StartTime: "17:00", EndTime: "17:29", DayType: "WORKDAY", Project: "internal", Description: "Support"},
	})
	if err == nil {
		t.Fatal("expected overtime rounded to zero to fail")
	}
}
