package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"copernico-api/internal/config"
	"copernico-api/internal/httpx"
	"copernico-api/internal/platform/storage"
	"copernico-api/internal/testutil"
)

const testOrigin = "http://localhost:5173"
const testPassword = "Clave-Segura-2025"

type apiActor struct {
	id     string
	cookie *http.Cookie
}

func TestFullAPIContractAndRegressions(t *testing.T) {
	conn := testutil.OpenTestPostgres(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := config.Config{
		NodeEnv:         "test",
		IsProduction:    false,
		Port:            4002,
		JWTSecret:       strings.Repeat("s", 40),
		JWTExpiresIn:    "12h",
		SessionMaxAge:   12 * time.Hour,
		FrontendOrigins: []string{testOrigin},
		TrustProxy:      0,
	}
	fakeStore := storage.NewFake()
	srv := httptest.NewServer(New(ctx, cfg, conn, fakeStore))
	defer srv.Close()

	client := &http.Client{
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
	}
	do := func(method, path string, body any, cookie *http.Cookie) (*http.Response, map[string]any) {
		var r io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			r = bytes.NewReader(b)
		}
		req, _ := http.NewRequest(method, srv.URL+path, r)
		req.Header.Set("Origin", testOrigin)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s failed: %v", method, path, err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp, out
	}
	signup := func(email, role string) apiActor {
		payload := map[string]any{
			"email":        email,
			"password":     testPassword,
			"role":         role,
			"personalInfo": map[string]any{"firstName": "Test", "lastName": "User"},
		}
		if role == "student" {
			payload["studentProfile"] = map[string]any{"studentId": "S-" + email}
		} else {
			payload["tutorProfile"] = map[string]any{"specialties": []string{"Matemáticas"}}
		}
		resp, out := do(http.MethodPost, "/api/auth/signup", payload, nil)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("signup %s got %d: %v", email, resp.StatusCode, out)
		}
		data := out["data"].(map[string]any)
		var sc *http.Cookie
		for _, c := range resp.Cookies() {
			if c.Name == httpx.SessionCookie {
				sc = c
			}
		}
		if sc == nil {
			t.Fatalf("missing session cookie for %s", email)
		}
		return apiActor{id: data["_id"].(string), cookie: sc}
	}

	// Health checks + no-store header.
	resp, _ := do(http.MethodGet, "/api/health/ready", nil, nil)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("health/ready status=%d cache=%q", resp.StatusCode, resp.Header.Get("Cache-Control"))
	}

	tutor := signup("tutor@copernico.test", "tutor")
	ana := signup("ana@copernico.test", "student")
	bruno := signup("bruno@copernico.test", "student")

	// Reject admin self-signup.
	if r, _ := do(http.MethodPost, "/api/auth/signup", map[string]any{
		"email": "evil@copernico.test", "password": testPassword, "role": "admin",
		"personalInfo": map[string]any{"firstName": "E", "lastName": "V"},
	}, nil); r.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("admin self-signup should return 422, got %d", r.StatusCode)
	}

	// Verify profile partial JSONB merge preserves sibling fields.
	if r, out := do(http.MethodPatch, "/api/auth/profile", map[string]any{
		"personalInfo": map[string]any{"bio": "Docente de álgebra"},
	}, tutor.cookie); r.StatusCode != http.StatusOK {
		t.Fatalf("profile patch failed %d: %v", r.StatusCode, out)
	} else if pi := out["data"].(map[string]any)["personalInfo"].(map[string]any); pi["firstName"] != "Test" || pi["bio"] != "Docente de álgebra" {
		t.Fatalf("expected merged personalInfo, got %v", pi)
	}

	// Verify tutor directory excludes private fields (phone/city/country).
	_, dirOut := do(http.MethodGet, "/api/users/available-educators", nil, ana.cookie)
	dirItem := dirOut["data"].([]any)[0].(map[string]any)
	if pi := dirItem["personalInfo"].(map[string]any); pi["phone"] != nil || pi["city"] != nil || pi["country"] != nil {
		t.Fatalf("tutor directory leaked private fields: %v", pi)
	}

	// Publish a course for tutor.
	courseID := httpx.NewID()
	now := time.Now().UTC()
	if _, err := conn.Pool.Exec(ctx, `
		INSERT INTO courses (id, title, instructor_id, is_published, level, enrolled_students, created_at, updated_at)
		VALUES ($1,'Álgebra',$2,TRUE,'beginner','[]'::jsonb,$3,$3)
	`, courseID, tutor.id, now); err != nil {
		t.Fatalf("insert course: %v", err)
	}

	// Concurrent double-booking race: exactly 1 succeeds (201), the other gets 409 SLOT_UNAVAILABLE.
	slot := time.Now().UTC().Add(48 * time.Hour).Format(time.RFC3339)
	statuses := make([]int, 2)
	var wg sync.WaitGroup
	for i, actor := range []apiActor{ana, bruno} {
		wg.Add(1)
		go func(idx int, a apiActor) {
			defer wg.Done()
			r, _ := do(http.MethodPost, "/api/appointments", map[string]any{
				"tutorId": tutor.id, "courseId": courseID, "startsAt": slot, "location": "virtual", "topic": "Matrices",
			}, a.cookie)
			statuses[idx] = r.StatusCode
		}(i, actor)
	}
	wg.Wait()
	createdCount, conflictCount := 0, 0
	for _, st := range statuses {
		if st == http.StatusCreated {
			createdCount++
		}
		if st == http.StatusConflict {
			conflictCount++
		}
	}
	if createdCount != 1 || conflictCount != 1 {
		t.Fatalf("expected 1 created and 1 conflict in concurrent booking race, got %v", statuses)
	}

	// Confirm the winning appointment and verify notification stats aggregation.
	_, apptsOut := do(http.MethodGet, "/api/appointments", nil, tutor.cookie)
	apptList := apptsOut["data"].([]any)
	appt := apptList[0].(map[string]any)
	apptID := appt["_id"].(string)
	winnerID := appt["studentId"].(map[string]any)["_id"].(string)
	winner := ana
	if winnerID == bruno.id {
		winner = bruno
	}
	if r, out := do(http.MethodPost, "/api/appointments/"+apptID+"/confirm", map[string]any{"meetingLink": "https://meet.example.com/1"}, tutor.cookie); r.StatusCode != http.StatusOK {
		t.Fatalf("confirm failed %d: %v", r.StatusCode, out)
	}
	_, statsOut := do(http.MethodGet, "/api/notifications/stats", nil, tutor.cookie)
	byType := statsOut["data"].(map[string]any)["byType"].([]any)
	if len(byType) == 0 {
		t.Fatalf("expected non-empty notification stats, got %v", statsOut)
	}

	// Messages: deterministic lastMessage after sending 2 ordered messages.
	if r, _ := do(http.MethodPost, "/api/messages", map[string]any{"to": tutor.id, "text": "Primero"}, winner.cookie); r.StatusCode != http.StatusCreated {
		t.Fatalf("msg 1 failed: %d", r.StatusCode)
	}
	time.Sleep(15 * time.Millisecond)
	if r, _ := do(http.MethodPost, "/api/messages", map[string]any{"to": tutor.id, "text": "Segundo"}, winner.cookie); r.StatusCode != http.StatusCreated {
		t.Fatalf("msg 2 failed: %d", r.StatusCode)
	}
	_, convOut := do(http.MethodGet, "/api/messages/conversations", nil, tutor.cookie)
	convs := convOut["data"].([]any)
	if len(convs) != 1 || convs[0].(map[string]any)["lastMessage"] != "Segundo" {
		t.Fatalf("expected deterministic lastMessage=Segundo, got %v", convs)
	}

	// Video + startVideoSession returns non-empty sessionId + idempotent progress update.
	rVid, vidOut := do(http.MethodPost, "/api/videos", map[string]any{
		"title": "Derivadas", "subject": "Matemáticas", "youtubeUrl": "https://youtu.be/dQw4w9WgXcQ", "visibility": "students",
	}, tutor.cookie)
	if rVid.StatusCode != http.StatusCreated {
		t.Fatalf("create video failed %d: %v", rVid.StatusCode, vidOut)
	}
	vidID := vidOut["data"].(map[string]any)["_id"].(string)
	rStart, startOut := do(http.MethodPost, "/api/video-progress/videos/"+vidID+"/start", map[string]any{}, winner.cookie)
	if rStart.StatusCode != http.StatusOK || startOut["data"].(map[string]any)["sessionId"] == "" {
		t.Fatalf("expected non-empty sessionId, got %d %v", rStart.StatusCode, startOut)
	}
	reqID := "11111111-1111-4111-8111-111111111111"
	payload := map[string]any{"requestId": reqID, "currentTime": 95, "watchedSeconds": 30, "totalDuration": 100}
	if r, out := do(http.MethodPost, "/api/video-progress/videos/"+vidID+"/progress", payload, winner.cookie); r.StatusCode != http.StatusOK {
		t.Fatalf("progress 1 failed: %d %v", r.StatusCode, out)
	}
	_, prog2 := do(http.MethodPost, "/api/video-progress/videos/"+vidID+"/progress", payload, winner.cookie)
	if wt := prog2["data"].(map[string]any)["watchTime"].(float64); wt != 30 {
		t.Fatalf("expected idempotent watchTime=30, got %v", wt)
	}
	if rConflict, _ := do(http.MethodPost, "/api/video-progress/videos/"+vidID+"/progress", map[string]any{
		"requestId": reqID, "currentTime": 50, "watchedSeconds": 50, "totalDuration": 100,
	}, winner.cookie); rConflict.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 IDEMPOTENCY_KEY_REUSED, got %d", rConflict.StatusCode)
	}

	// Verify student-stats SQL aggregation works for linked tutor.
	if rStats, sOut := do(http.MethodGet, "/api/video-progress/student-stats?studentId="+winner.id, nil, tutor.cookie); rStats.StatusCode != http.StatusOK {
		t.Fatalf("student-stats failed %d: %v", rStats.StatusCode, sOut)
	}

	// Notes: invalid type returns 400 and share normalizes email case.
	if rBad, _ := do(http.MethodPost, "/api/notes", map[string]any{"title": 123, "content": "x"}, winner.cookie); rBad.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 INVALID_JSON on non-string note title, got %d", rBad.StatusCode)
	}
	_, noteOut := do(http.MethodPost, "/api/notes", map[string]any{"title": "Repaso", "content": "Integrales"}, winner.cookie)
	noteID := noteOut["data"].(map[string]any)["_id"].(string)
	if rShare, out := do(http.MethodPost, "/api/notes/"+noteID+"/share", map[string]any{"email": "  TUTOR@COPERNICO.TEST  ", "permission": "read"}, winner.cookie); rShare.StatusCode != http.StatusOK {
		t.Fatalf("expected normalized share success, got %d: %v", rShare.StatusCode, out)
	}

	// Document upload magic bytes validation + signed URL download redirect.
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("documents", "guia.pdf")
	_, _ = fw.Write([]byte("%PDF-1.7\nhello"))
	_ = mw.Close()
	reqDoc, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/users/profile/documents", &buf)
	reqDoc.Header.Set("Origin", testOrigin)
	reqDoc.Header.Set("Content-Type", mw.FormDataContentType())
	reqDoc.AddCookie(ana.cookie)
	rDoc, err := client.Do(reqDoc)
	if err != nil || rDoc.StatusCode != http.StatusCreated {
		t.Fatalf("upload doc failed: status=%v err=%v", rDoc.StatusCode, err)
	}
	var docResp map[string]any
	_ = json.NewDecoder(rDoc.Body).Decode(&docResp)
	_ = rDoc.Body.Close()
	docID := docResp["data"].(map[string]any)["documents"].([]any)[0].(map[string]any)["_id"].(string)
	rDl, _ := do(http.MethodGet, fmt.Sprintf("/api/users/profile/documents/%s/download", docID), nil, ana.cookie)
	if rDl.StatusCode != http.StatusFound || !strings.Contains(rDl.Header.Get("Location"), "download=guia.pdf") {
		t.Fatalf("expected 302 signed download URL, got %d loc=%q", rDl.StatusCode, rDl.Header.Get("Location"))
	}
	if fakeStore.Count() != 1 {
		t.Fatalf("expected 1 stored object, got %d", fakeStore.Count())
	}

	// Signout invalidates sessionVersion.
	if r, _ := do(http.MethodPost, "/api/auth/signout", map[string]any{}, ana.cookie); r.StatusCode != http.StatusOK {
		t.Fatalf("signout failed: %d", r.StatusCode)
	}
	if r, _ := do(http.MethodGet, "/api/auth/profile", nil, ana.cookie); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected revoked session to return 401, got %d", r.StatusCode)
	}
}
