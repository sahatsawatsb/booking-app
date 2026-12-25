package main

import (
	"context"
	"database/sql"
	"errors"

	_ "modernc.org/sqlite"
)

var (
	ErrTaken    = errors.New("this time is already booked")
	ErrNotFound = errors.New("booking not found")
)

const schema = `
CREATE TABLE IF NOT EXISTS bookings (
	code         TEXT PRIMARY KEY,
	service_id   TEXT NOT NULL,
	customer     TEXT NOT NULL,
	phone        TEXT NOT NULL,
	date         TEXT NOT NULL,
	start_minute INTEGER NOT NULL,
	end_minute   INTEGER NOT NULL,
	CHECK (start_minute < end_minute)
);
CREATE INDEX IF NOT EXISTS bookings_by_date ON bookings (date, start_minute);`

type Booking struct {
	Code      string
	ServiceID string
	Customer  string
	Phone     string
	Date      string
	Span      Span
}

type Store struct {
	db *sql.DB
}

func OpenStore(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	// SQLite allows one writer at a time. One connection makes requests wait their
	// turn instead of failing with "database is locked".
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) BookedSpans(ctx context.Context, date string) ([]Span, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT start_minute, end_minute FROM bookings WHERE date = ? ORDER BY start_minute`, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var spans []Span
	for rows.Next() {
		var span Span
		if err := rows.Scan(&span.Start, &span.End); err != nil {
			return nil, err
		}
		spans = append(spans, span)
	}
	return spans, rows.Err()
}

// Add saves a booking, or returns ErrTaken if it overlaps another one. The check and
// the insert are one statement, so two people cannot get the same time.
func (s *Store) Add(ctx context.Context, b Booking) error {
	result, err := s.db.ExecContext(ctx, `
		INSERT INTO bookings (code, service_id, customer, phone, date, start_minute, end_minute)
		SELECT ?, ?, ?, ?, ?, ?, ?
		WHERE NOT EXISTS (
			SELECT 1 FROM bookings WHERE date = ? AND start_minute < ? AND ? < end_minute
		)`,
		b.Code, b.ServiceID, b.Customer, b.Phone, b.Date, b.Span.Start, b.Span.End,
		b.Date, b.Span.End, b.Span.Start)
	if err != nil {
		return err
	}
	return requireRow(result, ErrTaken)
}

func (s *Store) Cancel(ctx context.Context, code string) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM bookings WHERE code = ?`, code)
	if err != nil {
		return err
	}
	return requireRow(result, ErrNotFound)
}

func requireRow(result sql.Result, otherwise error) error {
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return otherwise
	}
	return nil
}
