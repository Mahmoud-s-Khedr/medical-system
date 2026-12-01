package alerts

import (
	"fmt"
	"sync"
	"time"

	"medical-system/backend/internal/model"
)

type Evaluator struct {
	mu       sync.Mutex
	cooldown time.Duration
	lastSent map[string]time.Time
}

func NewEvaluator(cooldown time.Duration) *Evaluator {
	return &Evaluator{
		cooldown: cooldown,
		lastSent: make(map[string]time.Time),
	}
}

func (e *Evaluator) Evaluate(p model.VitalsPacket) []model.MedicalAlert {
	now := time.Now().UTC()
	var triggered []model.MedicalAlert

	add := func(severity, code, msg string) {
		key := p.DeviceID + ":" + code
		e.mu.Lock()
		last, ok := e.lastSent[key]
		if ok && now.Sub(last) < e.cooldown {
			e.mu.Unlock()
			return
		}
		e.lastSent[key] = now
		e.mu.Unlock()

		triggered = append(triggered, model.MedicalAlert{
			DeviceID:  p.DeviceID,
			Severity:  severity,
			Code:      code,
			Message:   msg,
			CreatedAt: now,
		})
	}

	if p.Max30205.Valid {
		if p.Max30205.TempC >= 38.0 {
			add("warning", "HIGH_TEMP", fmt.Sprintf("Elevated body temperature: %.2f °C", p.Max30205.TempC))
		} else if p.Max30205.TempC <= 35.0 {
			add("warning", "LOW_TEMP", fmt.Sprintf("Low body temperature: %.2f °C", p.Max30205.TempC))
		}
	}

	if p.Max30101.FingerDetected {
		if p.Max30101.SpO2Pct > 0 && p.Max30101.SpO2Pct < 92.0 {
			add("critical", "LOW_SPO2", fmt.Sprintf("Low oxygen saturation (SpO2): %.1f%%", p.Max30101.SpO2Pct))
		}
		if p.Max30101.HRBpm >= 120.0 {
			add("warning", "HIGH_HR", fmt.Sprintf("Tachycardia detected: %.0f BPM", p.Max30101.HRBpm))
		} else if p.Max30101.HRBpm > 0 && p.Max30101.HRBpm <= 50.0 {
			add("warning", "LOW_HR", fmt.Sprintf("Bradycardia detected: %.0f BPM", p.Max30101.HRBpm))
		}
	}

	if p.Ad8232.LeadsOff {
		add("info", "ECG_LEADS_OFF", "ECG electrodes disconnected (LO+/LO- high)")
	}

	return triggered
}
