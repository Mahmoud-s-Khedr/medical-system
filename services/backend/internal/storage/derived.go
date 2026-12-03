package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"medical-system/backend/internal/model"
	"strconv"
	"time"
)

var ErrWaveformLimit = errors.New("waveform window exceeds 1000 chunks; request a shorter window")

func (s *Store) migrateDerived() error {
	for _, name := range []string{"measurements", "events", "issues", "waveforms"} {
		_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS derived_` + name + ` (id INTEGER PRIMARY KEY AUTOINCREMENT, device TEXT NOT NULL, session TEXT NOT NULL, version TEXT NOT NULL, batch_id INTEGER NOT NULL, ordinal INTEGER NOT NULL, end_us TEXT NOT NULL, data BLOB NOT NULL, UNIQUE(version,batch_id,ordinal)); CREATE INDEX IF NOT EXISTS idx_derived_` + name + ` ON derived_` + name + `(device,version,session,id); CREATE INDEX IF NOT EXISTS idx_window_` + name + ` ON derived_` + name + `(device,version,session,end_us,id);`)
		if err != nil {
			return err
		}
	}
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS derived_latest (device TEXT NOT NULL,version TEXT NOT NULL,metric TEXT NOT NULL,first_batch INTEGER NOT NULL,data BLOB NOT NULL,PRIMARY KEY(device,version,metric));
 CREATE INDEX IF NOT EXISTS idx_raw_processing_session ON raw_batches(device_id,session_id,id);
 CREATE INDEX IF NOT EXISTS idx_waveform_window ON derived_waveforms(device,version,session,end_us,id);
 CREATE TABLE IF NOT EXISTS processing_checkpoints (version TEXT PRIMARY KEY, cursor INTEGER NOT NULL, state BLOB NOT NULL, committed_at TEXT NOT NULL)`)
	return err
}
func (s *Store) Checkpoint(ctx context.Context, version string) (int64, []byte, error) {
	var id int64
	var state []byte
	err := s.db.QueryRowContext(ctx, `SELECT cursor,state FROM processing_checkpoints WHERE version=?`, version).Scan(&id, &state)
	if err == sql.ErrNoRows {
		return 0, []byte(`{}`), nil
	}
	return id, state, err
}
func (s *Store) PendingRaw(ctx context.Context, after int64) ([]model.RawBatch, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,device_id,session_id,sequence,end_us,received_at,payload FROM raw_batches WHERE id>? ORDER BY id LIMIT 100`, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.RawBatch{}
	for rows.Next() {
		var b model.RawBatch
		var seq, end, seen string
		if err = rows.Scan(&b.ID, &b.DeviceID, &b.SessionID, &seq, &end, &seen, &b.Payload); err != nil {
			return nil, err
		}
		if b.Sequence, err = strconv.ParseUint(seq, 10, 64); err != nil {
			return nil, err
		}
		if b.EndUS, err = strconv.ParseUint(end, 10, 64); err != nil {
			return nil, err
		}
		if b.ReceivedAt, err = time.Parse(time.RFC3339Nano, seen); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// CommitProcessing atomically publishes the outputs and their resumable state.
func (s *Store) CommitProcessing(ctx context.Context, version string, cursor int64, state []byte, outputs map[string][]model.ProcessingRecord) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, kind := range []string{"measurements", "events", "issues", "waveforms"} {
		ordinals := map[int64]int{}
		for i, r := range outputs[kind] {
			r.Version = version
			if r.StartBatchID == 0 {
				r.StartBatchID = r.BatchID
			}
			ordinal := ordinals[r.BatchID]
			ordinals[r.BatchID]++
			res, e := tx.ExecContext(ctx, `INSERT INTO derived_`+kind+`(device,session,version,batch_id,ordinal,end_us,data) VALUES(?,?,?,?,?,?,?)`, r.DeviceID, r.SessionID, version, r.BatchID, ordinal, fmt.Sprintf("%020d", r.EndUS), `{}`)
			if e != nil {
				return e
			}
			r.ID, e = res.LastInsertId()
			if e != nil {
				return e
			}
			outputs[kind][i] = r
			data, e := json.Marshal(r)
			if e != nil {
				return e
			}
			if _, e = tx.ExecContext(ctx, `UPDATE derived_`+kind+` SET data=? WHERE id=?`, data, r.ID); e != nil {
				return e
			}
			if kind == "measurements" {
				_, e = tx.ExecContext(ctx, `INSERT INTO derived_latest(device,version,metric,first_batch,data) VALUES(?,?,?,coalesce((SELECT min(id) FROM raw_batches WHERE device_id=? AND session_id=?),?),?) ON CONFLICT(device,version,metric) DO UPDATE SET first_batch=excluded.first_batch,data=excluded.data WHERE excluded.first_batch >= derived_latest.first_batch`, r.DeviceID, version, r.Metric, r.DeviceID, r.SessionID, r.BatchID, data)
				if e != nil {
					return e
				}
			}
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO processing_checkpoints VALUES(?,?,?,?) ON CONFLICT(version) DO UPDATE SET cursor=excluded.cursor,state=excluded.state,committed_at=excluded.committed_at`, version, cursor, state, time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) DerivedHistory(ctx context.Context, kind, device, session, version string, after int64, limit int, bounds ...uint64) ([]model.ProcessingRecord, error) {
	if kind != "measurements" && kind != "events" && kind != "issues" && kind != "waveforms" {
		return nil, fmt.Errorf("invalid record kind")
	}
	if limit <= 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}
	start, end := uint64(0), ^uint64(0)
	if len(bounds) > 0 {
		start = bounds[0]
	}
	if len(bounds) > 1 {
		end = bounds[1]
	}
	rows, err := s.db.QueryContext(ctx, `SELECT data FROM derived_`+kind+` WHERE device=? AND (?='' OR session=?) AND version=? AND id>? AND end_us>=? AND end_us<=? ORDER BY id LIMIT ?`, device, session, session, version, after, fmt.Sprintf("%020d", start), fmt.Sprintf("%020d", end), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.ProcessingRecord{}
	for rows.Next() {
		var data []byte
		var r model.ProcessingRecord
		if err = rows.Scan(&data); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(data, &r); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
func (s *Store) DerivedDevices(ctx context.Context, version string) ([]model.DerivedDevice, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT data FROM derived_latest WHERE version=? ORDER BY first_batch DESC,json_extract(data,'$.id') DESC`, version)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.DerivedDevice{}
	devices := map[string]int{}
	seen := map[string]bool{}
	for rows.Next() {
		var data []byte
		var r model.ProcessingRecord
		if err = rows.Scan(&data); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(data, &r); err != nil {
			return nil, err
		}
		i, ok := devices[r.DeviceID]
		if !ok {
			i = len(out)
			devices[r.DeviceID] = i
			out = append(out, model.DerivedDevice{DeviceID: r.DeviceID, SessionID: r.SessionID, Version: version, Latest: []model.ProcessingRecord{}})
		}
		key := r.DeviceID + "/" + r.Metric
		if out[i].SessionID == r.SessionID && !seen[key] {
			out[i].Latest = append(out[i].Latest, r)
			seen[key] = true
		}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for i := range out {
		var receipt, end string
		err = s.db.QueryRowContext(ctx, `SELECT received_at,end_us FROM raw_batches WHERE device_id=? AND session_id=? ORDER BY id DESC LIMIT 1`, out[i].DeviceID, out[i].SessionID).Scan(&receipt, &end)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return nil, err
		}
		t, e := time.Parse(time.RFC3339Nano, receipt)
		if e != nil {
			return nil, e
		}
		u, e := strconv.ParseUint(end, 10, 64)
		if e != nil {
			return nil, e
		}
		out[i].LastRawReceipt = &t
		out[i].AcquisitionEnd = &u
	}
	return out, nil
}
func (s *Store) ProcessingBacklog(ctx context.Context, cursor int64) (int64, error) {
	var n int64
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM raw_batches WHERE id>?`, cursor).Scan(&n)
	return n, err
}
func (s *Store) Waveforms(ctx context.Context, device, session, version string, end, duration uint64) ([]model.ProcessingRecord, error) {
	if session == "" {
		err := s.db.QueryRowContext(ctx, `SELECT json_extract(data,'$.session_id') FROM derived_latest WHERE device=? AND version=? ORDER BY first_batch DESC LIMIT 1`, device, version).Scan(&session)
		if err == sql.ErrNoRows {
			return []model.ProcessingRecord{}, nil
		}
		if err != nil {
			return nil, err
		}
	}
	if end == 0 {
		var v sql.NullString
		err := s.db.QueryRowContext(ctx, `SELECT max(end_us) FROM derived_waveforms WHERE device=? AND session=? AND version=?`, device, session, version).Scan(&v)
		if err != nil {
			return nil, err
		}
		if !v.Valid {
			return []model.ProcessingRecord{}, nil
		}
		end, _ = strconv.ParseUint(v.String, 10, 64)
	}
	start := uint64(0)
	if end > duration {
		start = end - duration
	}
	rows, err := s.db.QueryContext(ctx, `SELECT data FROM derived_waveforms WHERE device=? AND session=? AND version=? AND end_us>=? AND (length(json_extract(data,'$.start_us'))<length(?) OR (length(json_extract(data,'$.start_us'))=length(?) AND json_extract(data,'$.start_us')<=?)) ORDER BY id LIMIT 1001`, device, session, version, fmt.Sprintf("%020d", start), strconv.FormatUint(end, 10), strconv.FormatUint(end, 10), strconv.FormatUint(end, 10))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.ProcessingRecord{}
	count := 0
	for rows.Next() {
		count++
		if count > 1000 {
			return nil, ErrWaveformLimit
		}
		var data []byte
		var r model.ProcessingRecord
		if err = rows.Scan(&data); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(data, &r); err != nil {
			return nil, err
		}
		samples := []model.Sample{}
		for _, p := range r.Samples {
			if p.T >= start && p.T <= end {
				samples = append(samples, p)
			}
		}
		if len(samples) > 0 {
			r.Samples = samples
			out = append(out, r)
		}
	}
	return out, rows.Err()
}

func (s *Store) CheckpointStatus(ctx context.Context, version string) (int64, *time.Time, error) {
	var cursor int64
	var committed string
	err := s.db.QueryRowContext(ctx, `SELECT cursor,committed_at FROM processing_checkpoints WHERE version=?`, version).Scan(&cursor, &committed)
	if err == sql.ErrNoRows {
		return 0, nil, nil
	}
	if err != nil {
		return 0, nil, err
	}
	t, err := time.Parse(time.RFC3339Nano, committed)
	return cursor, &t, err
}

// Trends selects existing records, keeping the last result in each acquisition second.
// Padded decimal TEXT comparisons and substrings preserve uint64 precision in SQLite.
func (s *Store) Trends(ctx context.Context, device, session, version string, end, duration uint64) ([]model.ProcessingRecord, error) {
	if duration == 0 || duration > 300000000 {
		return nil, fmt.Errorf("duration_us must be 1..300000000")
	}
	if session == "" {
		err := s.db.QueryRowContext(ctx, `SELECT json_extract(data,'$.session_id') FROM derived_latest WHERE device=? AND version=? ORDER BY first_batch DESC LIMIT 1`, device, version).Scan(&session)
		if err == sql.ErrNoRows {
			return []model.ProcessingRecord{}, nil
		}
		if err != nil {
			return nil, err
		}
	}
	if end == 0 {
		var v sql.NullString
		err := s.db.QueryRowContext(ctx, `SELECT max(end_us) FROM derived_measurements WHERE device=? AND version=? AND session=?`, device, version, session).Scan(&v)
		if err != nil {
			return nil, err
		}
		if !v.Valid {
			return []model.ProcessingRecord{}, nil
		}
		end, _ = strconv.ParseUint(v.String, 10, 64)
	}
	start := uint64(0)
	if end > duration {
		start = end - duration
	}
	rows, err := s.db.QueryContext(ctx, `SELECT data FROM (SELECT data,end_us,id,row_number() OVER (PARTITION BY json_extract(data,'$.metric'),substr(end_us,1,14) ORDER BY end_us DESC,id DESC) AS rank FROM derived_measurements WHERE device=? AND version=? AND session=? AND end_us>=? AND end_us<=?) WHERE rank=1 ORDER BY end_us,id LIMIT 903`, device, version, session, fmt.Sprintf("%020d", start), fmt.Sprintf("%020d", end))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.ProcessingRecord{}
	for rows.Next() {
		var data []byte
		var r model.ProcessingRecord
		if err = rows.Scan(&data); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(data, &r); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
