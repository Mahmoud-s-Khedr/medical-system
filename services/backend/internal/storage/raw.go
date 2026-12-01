package storage

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"

	"medical-system/backend/internal/model"
)

var ErrRawConflict = errors.New("raw batch identity has a different payload")

func (s *Store) migrateRaw() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS raw_devices (
 device_id TEXT PRIMARY KEY, last_seen TEXT NOT NULL, session_id TEXT NOT NULL, sequence TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS raw_batches (
 id INTEGER PRIMARY KEY AUTOINCREMENT, device_id TEXT NOT NULL REFERENCES raw_devices(device_id),
 session_id TEXT NOT NULL, sequence TEXT NOT NULL, end_us TEXT NOT NULL, received_at TEXT NOT NULL,
 payload BLOB NOT NULL, UNIQUE(device_id,session_id,sequence));
 CREATE INDEX IF NOT EXISTS idx_raw_batches_device_id ON raw_batches(device_id,id);`)
	return err
}

// SaveRaw commits the batch and last-seen together. Exact byte retries are idempotent.
func (s *Store) SaveRaw(ctx context.Context, b model.RawBatch) (duplicate bool, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	seq := strconv.FormatUint(b.Sequence, 10)
	var previous []byte
	err = tx.QueryRowContext(ctx, `SELECT payload FROM raw_batches WHERE device_id=? AND session_id=? AND sequence=?`, b.DeviceID, b.SessionID, seq).Scan(&previous)
	if err == nil {
		if bytes.Equal(previous, b.Payload) {
			return true, nil
		}
		return false, ErrRawConflict
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	received := b.ReceivedAt.UTC().Format(time.RFC3339Nano)
	_, err = tx.ExecContext(ctx, `INSERT INTO raw_devices (device_id,last_seen,session_id,sequence) VALUES (?,?,?,?) ON CONFLICT(device_id) DO UPDATE SET last_seen=excluded.last_seen,session_id=excluded.session_id,sequence=excluded.sequence`, b.DeviceID, received, b.SessionID, seq)
	if err != nil {
		return false, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO raw_batches(device_id,session_id,sequence,end_us,received_at,payload) VALUES (?,?,?,?,?,?)`, b.DeviceID, b.SessionID, seq, strconv.FormatUint(b.EndUS, 10), received, []byte(b.Payload))
	if err != nil {
		return false, err
	}
	return false, tx.Commit()
}
func (s *Store) ListRawDevices(ctx context.Context) ([]model.RawDevice, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT device_id,last_seen,session_id,sequence FROM raw_devices ORDER BY last_seen DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.RawDevice, 0)
	for rows.Next() {
		var d model.RawDevice
		var seen, seq string
		if err = rows.Scan(&d.DeviceID, &seen, &d.SessionID, &seq); err != nil {
			return nil, err
		}
		d.LastSeen, err = time.Parse(time.RFC3339Nano, seen)
		if err != nil {
			return nil, err
		}
		d.Sequence, err = strconv.ParseUint(seq, 10, 64)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}
func (s *Store) RawBatches(ctx context.Context, device string, after int64, limit int) ([]model.RawBatch, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id,device_id,session_id,sequence,end_us,received_at,payload FROM raw_batches WHERE device_id=? AND id>? ORDER BY id LIMIT ?`, device, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.RawBatch, 0)
	for rows.Next() {
		var b model.RawBatch
		var seq, end, seen string
		if err = rows.Scan(&b.ID, &b.DeviceID, &b.SessionID, &seq, &end, &seen, &b.Payload); err != nil {
			return nil, err
		}
		b.Sequence, err = strconv.ParseUint(seq, 10, 64)
		if err != nil {
			return nil, err
		}
		b.EndUS, err = strconv.ParseUint(end, 10, 64)
		if err != nil {
			return nil, err
		}
		b.ReceivedAt, err = time.Parse(time.RFC3339Nano, seen)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
