package access

import (
	"context"
	"net/http"

	"copernico-api/internal/httpx"
	pgplatform "copernico-api/internal/platform/pg"
)

var MessagingStatuses = []string{"confirmed", "completed"}

// AssertStudentAccess ensures admins, the student themselves, or a tutor linked by
// course enrollment or confirmed/completed appointment can access student progress.
func AssertStudentAccess(ctx context.Context, db pgplatform.DBTX, actor *httpx.Principal, studentID string) error {
	if actor.Role == "admin" || (actor.Role == "student" && actor.ID == studentID) {
		return nil
	}
	if actor.Role == "tutor" {
		var found bool
		err := db.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM courses
				WHERE instructor_id = $1
				  AND enrolled_students @> jsonb_build_array(jsonb_build_object('student', $2::text))
			) OR EXISTS (
				SELECT 1 FROM appointments
				WHERE tutor_id = $1 AND student_id = $2 AND status = ANY($3)
			)
		`, actor.ID, studentID, MessagingStatuses).Scan(&found)
		if err != nil {
			return err
		}
		if found {
			return nil
		}
	}
	return httpx.NewError(http.StatusForbidden, "FORBIDDEN", "No tienes acceso al progreso de este estudiante")
}

// CanUsersChat permits messaging strictly between students and tutors.
func CanUsersChat(roleA, roleB string) bool {
	return (roleA == "student" && roleB == "tutor") || (roleA == "tutor" && roleB == "student")
}

// HasMessagingRelationship checks symmetrically whether a shared course or confirmed/completed appointment exists.
func HasMessagingRelationship(ctx context.Context, db pgplatform.DBTX, userA, userB string) (bool, error) {
	var found bool
	err := db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM courses
			WHERE (instructor_id = $1 AND enrolled_students @> jsonb_build_array(jsonb_build_object('student', $2::text)))
			   OR (instructor_id = $2 AND enrolled_students @> jsonb_build_array(jsonb_build_object('student', $1::text)))
		) OR EXISTS (
			SELECT 1 FROM appointments
			WHERE status = ANY($3)
			  AND ((student_id = $1 AND tutor_id = $2) OR (tutor_id = $1 AND student_id = $2))
		)
	`, userA, userB, MessagingStatuses).Scan(&found)
	return found, err
}
