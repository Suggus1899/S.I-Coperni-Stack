package notifications

import (
	"testing"
	"time"

	"copernico-api/internal/httpx"
)

func TestBuildReminderIncrementsCount(t *testing.T) {
	now := time.Now().UTC()
	src := Notification{
		ID:            httpx.NewID(),
		UserID:        httpx.NewID(),
		Title:         "Recordatorio",
		Message:       "Tienes cita",
		Type:          "appointment_reminder",
		ReminderCount: 1,
		MaxReminders:  3,
	}
	rem := BuildReminder(src, now)
	if rem == nil || rem.ReminderCount != 2 || !rem.IsReminder || rem.ReminderFor == nil || *rem.ReminderFor != src.ID {
		t.Fatalf("unexpected reminder: %+v", rem)
	}
	src.ReminderCount = 3
	if BuildReminder(src, now) != nil {
		t.Fatal("expected nil reminder when maxReminders reached")
	}
}
