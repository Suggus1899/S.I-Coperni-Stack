package videos

import (
	"testing"

	"copernico-api/internal/httpx"
)

func TestCanAccess(t *testing.T) {
	ownerID := httpx.NewID()
	allowedID := httpx.NewID()
	otherID := httpx.NewID()

	v := &ClassVideo{
		UploadedBy:      ownerID,
		Status:          "published",
		Visibility:      "private",
		AllowedStudents: []string{allowedID},
	}
	if !v.CanAccess(&httpx.Principal{ID: ownerID, Role: "tutor"}) {
		t.Error("owner must access own video")
	}
	if !v.CanAccess(&httpx.Principal{ID: otherID, Role: "admin"}) {
		t.Error("admin must access any video")
	}
	if !v.CanAccess(&httpx.Principal{ID: allowedID, Role: "student"}) {
		t.Error("allowed student must access private published video")
	}
	if v.CanAccess(&httpx.Principal{ID: otherID, Role: "student"}) {
		t.Error("other student must not access private video")
	}
	v.Status = "archived"
	if v.CanAccess(&httpx.Principal{ID: allowedID, Role: "student"}) {
		t.Error("archived video must be hidden from non-owner")
	}
	if !v.CanAccess(&httpx.Principal{ID: ownerID, Role: "tutor"}) {
		t.Error("owner must still access archived video")
	}
}
