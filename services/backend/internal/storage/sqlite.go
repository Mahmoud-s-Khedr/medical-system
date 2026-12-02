package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"medical-system/backend/internal/model"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

func Open(dbPath string) (*Store, error) {
	if dbPath != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
			return nil, fmt.Errorf("create db dir: %w", err)
		}
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// Single writer connection prevents SQLITE_BUSY under concurrent MQTT/HTTP load.
	db.SetMaxOpenConns(1)

	if _, err := db.Exec(`PRAGMA journal_mode=WAL; PRAGMA foreign_keys=ON;`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("sqlite pragmas: %w", err)
	}

	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate() error {
	const schema = `
CREATE TABLE IF NOT EXISTS devices (
	device_id  TEXT PRIMARY KEY,
	firmware   TEXT NOT NULL,
	simulated  INTEGER NOT NULL,
	last_seen  TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS vitals (
	id              INTEGER PRIMARY KEY AUTOINCREMENT,
	device_id       TEXT NOT NULL,
	firmware        TEXT NOT NULL,
	simulated       INTEGER NOT NULL,
	seq             INTEGER NOT NULL,
	timestamp_ms    INTEGER NOT NULL,
	received_at     TEXT NOT NULL,
	temp_c          REAL NOT NULL,
	temp_valid      INTEGER NOT NULL,
	hr_bpm          REAL NOT NULL,
	spo2_pct        REAL NOT NULL,
	ir_raw          INTEGER NOT NULL,
	red_raw         INTEGER NOT NULL,
	finger_detected INTEGER NOT NULL,
	ecg_raw         INTEGER NOT NULL,
	ecg_samples     TEXT NOT NULL DEFAULT '[]',
	sample_rate_hz  INTEGER NOT NULL DEFAULT 100,
	leads_off       INTEGER NOT NULL,
	FOREIGN KEY(device_id) REFERENCES devices(device_id)
);

CREATE INDEX IF NOT EXISTS idx_vitals_device_time ON vitals(device_id, id DESC);

CREATE TABLE IF NOT EXISTS alerts (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	device_id    TEXT NOT NULL,
	severity     TEXT NOT NULL,
	code         TEXT NOT NULL,
	message      TEXT NOT NULL,
	created_at   TEXT NOT NULL,
	acknowledged INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_alerts_created ON alerts(id DESC);
CREATE INDEX IF NOT EXISTS idx_alerts_device ON alerts(device_id, id DESC);
`
	if _, err := s.db.Exec(schema); err != nil {
		return fmt.Errorf("migrate sqlite: %w", err)
	}
	if err := s.migrateRaw(); err != nil {
		return err
	}
	return s.migrateDerived()
}

func (s *Store) SaveVitals(ctx context.Context, p *model.VitalsPacket) error {
	if p.ReceivedAt.IsZero() {
		p.ReceivedAt = time.Now().UTC()
	}
	receivedStr := p.ReceivedAt.UTC().Format(time.RFC3339Nano)

	samplesJSON, err := json.Marshal(p.Ad8232.EcgSamples)
	if err != nil {
		samplesJSON = []byte("[]")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.ExecContext(ctx, `
		INSERT INTO devices (device_id, firmware, simulated, last_seen)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(device_id) DO UPDATE SET
			firmware  = excluded.firmware,
			simulated = excluded.simulated,
			last_seen = excluded.last_seen
	`, p.DeviceID, p.Firmware, boolToInt(p.Simulated), receivedStr)
	if err != nil {
		return err
	}

	res, err := tx.ExecContext(ctx, `
		INSERT INTO vitals (
			device_id, firmware, simulated, seq, timestamp_ms, received_at,
			temp_c, temp_valid, hr_bpm, spo2_pct, ir_raw, red_raw, finger_detected,
			ecg_raw, ecg_samples, sample_rate_hz, leads_off
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		p.DeviceID, p.Firmware, boolToInt(p.Simulated), p.Seq, p.TimestampMs, receivedStr,
		p.Max30205.TempC, boolToInt(p.Max30205.Valid),
		p.Max30101.HRBpm, p.Max30101.SpO2Pct, p.Max30101.IRRaw, p.Max30101.RedRaw, boolToInt(p.Max30101.FingerDetected),
		p.Ad8232.EcgRaw, string(samplesJSON), p.Ad8232.SampleRateHz, boolToInt(p.Ad8232.LeadsOff),
	)
	if err != nil {
		return err
	}

	id, _ := res.LastInsertId()
	p.ID = id
	return tx.Commit()
}

func (s *Store) ListDevices(ctx context.Context) ([]model.DeviceSummary, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT device_id, firmware, simulated, last_seen
		FROM devices
		ORDER BY last_seen DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	devices := make([]model.DeviceSummary, 0)
	for rows.Next() {
		var d model.DeviceSummary
		var simInt int
		var lastSeenStr string
		if err := rows.Scan(&d.DeviceID, &d.Firmware, &simInt, &lastSeenStr); err != nil {
			return nil, err
		}
		d.Simulated = simInt != 0
		d.LastSeen, _ = time.Parse(time.RFC3339Nano, lastSeenStr)
		devices = append(devices, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range devices {
		history, err := s.GetVitalsHistory(ctx, devices[i].DeviceID, 1)
		if err == nil && len(history) > 0 {
			latest := history[0]
			devices[i].Latest = &latest
		}
	}
	return devices, nil
}

func (s *Store) GetVitalsHistory(ctx context.Context, deviceID string, limit int) ([]model.VitalsPacket, error) {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, device_id, firmware, simulated, seq, timestamp_ms, received_at,
		       temp_c, temp_valid, hr_bpm, spo2_pct, ir_raw, red_raw, finger_detected,
		       ecg_raw, ecg_samples, sample_rate_hz, leads_off
		FROM vitals
		WHERE device_id = ?
		ORDER BY id DESC
		LIMIT ?
	`, deviceID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]model.VitalsPacket, 0, limit)
	for rows.Next() {
		var p model.VitalsPacket
		var simInt, tempValidInt, fingerInt, leadsOffInt int
		var receivedStr, samplesStr string

		err := rows.Scan(
			&p.ID, &p.DeviceID, &p.Firmware, &simInt, &p.Seq, &p.TimestampMs, &receivedStr,
			&p.Max30205.TempC, &tempValidInt,
			&p.Max30101.HRBpm, &p.Max30101.SpO2Pct, &p.Max30101.IRRaw, &p.Max30101.RedRaw, &fingerInt,
			&p.Ad8232.EcgRaw, &samplesStr, &p.Ad8232.SampleRateHz, &leadsOffInt,
		)
		if err != nil {
			return nil, err
		}
		p.Simulated = simInt != 0
		p.Max30205.Valid = tempValidInt != 0
		p.Max30101.FingerDetected = fingerInt != 0
		p.Ad8232.LeadsOff = leadsOffInt != 0
		p.ReceivedAt, _ = time.Parse(time.RFC3339Nano, receivedStr)
		_ = json.Unmarshal([]byte(samplesStr), &p.Ad8232.EcgSamples)
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) SaveAlert(ctx context.Context, a *model.MedicalAlert) error {
	if a.CreatedAt.IsZero() {
		a.CreatedAt = time.Now().UTC()
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO alerts (device_id, severity, code, message, created_at, acknowledged)
		VALUES (?, ?, ?, ?, ?, ?)
	`, a.DeviceID, a.Severity, a.Code, a.Message, a.CreatedAt.UTC().Format(time.RFC3339Nano), boolToInt(a.Acknowledged))
	if err != nil {
		return err
	}
	a.ID, _ = res.LastInsertId()
	return nil
}

func (s *Store) ListAlerts(ctx context.Context, limit int) ([]model.MedicalAlert, error) {
	return s.ListAlertsForDevice(ctx, "", limit)
}

func (s *Store) ListAlertsForDevice(ctx context.Context, deviceID string, limit int) ([]model.MedicalAlert, error) {
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	query := `
		SELECT id, device_id, severity, code, message, created_at, acknowledged
		FROM alerts`
	args := []any{}
	if deviceID != "" {
		query += ` WHERE device_id = ?`
		args = append(args, deviceID)
	}
	query += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	alerts := make([]model.MedicalAlert, 0, limit)
	for rows.Next() {
		var a model.MedicalAlert
		var createdStr string
		var ackInt int
		if err := rows.Scan(&a.ID, &a.DeviceID, &a.Severity, &a.Code, &a.Message, &createdStr, &ackInt); err != nil {
			return nil, err
		}
		a.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdStr)
		a.Acknowledged = ackInt != 0
		alerts = append(alerts, a)
	}
	return alerts, rows.Err()
}

func (s *Store) AcknowledgeAlert(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE alerts SET acknowledged = 1 WHERE id = ?`, id)
	return err
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
