package users

import (
	"context"
	"encoding/json"
	"time"

	pgplatform "copernico-api/internal/platform/pg"
)

// Document stores metadata for a private user file. Key is never exposed in JSON.
type Document struct {
	ID         string    `json:"_id"`
	Name       string    `json:"name"`
	Key        string    `json:"-"`
	MimeType   string    `json:"mimeType"`
	Size       int64     `json:"size"`
	Tags       []string  `json:"tags"`
	UploadedAt time.Time `json:"uploadedAt"`
}

type PersonalInfo struct {
	FirstName      string  `json:"firstName,omitempty"`
	LastName       string  `json:"lastName,omitempty"`
	Username       string  `json:"username,omitempty"`
	Email          string  `json:"email,omitempty"`
	Address        string  `json:"address,omitempty"`
	City           string  `json:"city,omitempty"`
	Country        string  `json:"country,omitempty"`
	Province       string  `json:"province,omitempty"`
	PostalCode     string  `json:"postalCode,omitempty"`
	Avatar         *string `json:"avatar,omitempty"`
	Phone          string  `json:"phone,omitempty"`
	Bio            string  `json:"bio,omitempty"`
	Specialty      string  `json:"specialty,omitempty"`
	Degrees        string  `json:"degrees,omitempty"`
	Experience     string  `json:"experience,omitempty"`
	Certifications string  `json:"certifications,omitempty"`
}

type AcademicProfile struct {
	Institution     string   `json:"institution,omitempty"`
	Department      string   `json:"department,omitempty"`
	Title           string   `json:"title,omitempty"`
	ExperienceYears *float64 `json:"experienceYears,omitempty"`
	Skills          []string `json:"skills,omitempty"`
}

type TutorProfile struct {
	Specialties         []string `json:"specialties,omitempty"`
	TeachingMethods     []string `json:"teachingMethods,omitempty"`
	MaxStudents         *int     `json:"maxStudents,omitempty"`
	Available           *bool    `json:"available,omitempty"`
	HourlyRate          *float64 `json:"hourlyRate,omitempty"`
	Rating              *float64 `json:"rating,omitempty"`
	TotalSessions       *int     `json:"totalSessions,omitempty"`
	AppointmentDuration *int     `json:"appointmentDuration,omitempty"`
	SpecializationAreas []string `json:"specializationAreas,omitempty"`
}

type StudentProfile struct {
	StudentID       string   `json:"studentId,omitempty"`
	Career          string   `json:"career,omitempty"`
	Semester        *int     `json:"semester,omitempty"`
	AverageGrade    *float64 `json:"averageGrade,omitempty"`
	EnrolledCourses []string `json:"enrolledCourses,omitempty"`
}

type CommunicationSettings struct {
	AllowNotifications      *bool    `json:"allowNotifications,omitempty"`
	EmailNotifications      *bool    `json:"emailNotifications,omitempty"`
	NotificationPreferences []string `json:"notificationPreferences,omitempty"`
}

// User matches the PostgreSQL "users" table while hiding internal secrets in JSON.
type User struct {
	ID                    string                 `json:"_id"`
	Email                 string                 `json:"email"`
	Password              string                 `json:"-"`
	Role                  string                 `json:"role"`
	Status                string                 `json:"status"`
	PersonalInfo          *PersonalInfo          `json:"personalInfo,omitempty"`
	AcademicProfile       *AcademicProfile       `json:"academicProfile,omitempty"`
	TutorProfile          *TutorProfile          `json:"tutorProfile,omitempty"`
	StudentProfile        *StudentProfile        `json:"studentProfile,omitempty"`
	CommunicationSettings *CommunicationSettings `json:"communicationSettings,omitempty"`
	EmailVerified         bool                   `json:"emailVerified"`
	LastLogin             *time.Time             `json:"lastLogin,omitempty"`
	LoginAttempts         int                    `json:"-"`
	LockedUntil           *time.Time             `json:"-"`
	SessionVersion        int                    `json:"-"`
	AvatarKey             string                 `json:"-"`
	Documents             []Document             `json:"-"`
	CreatedBy             *string                `json:"createdBy,omitempty"`
	UpdatedBy             *string                `json:"updatedBy,omitempty"`
	DeletedAt             *time.Time             `json:"deletedAt,omitempty"`
	CreatedAt             time.Time              `json:"createdAt"`
	UpdatedAt             time.Time              `json:"updatedAt"`
}

// DirectoryEntry exposes only public tutor profile fields (no phone/address/internal fields).
type DirectoryEntry struct {
	ID              string           `json:"_id"`
	Email           string           `json:"email"`
	Role            string           `json:"role"`
	PersonalInfo    *DirectoryPerson `json:"personalInfo,omitempty"`
	AcademicProfile *AcademicProfile `json:"academicProfile,omitempty"`
	TutorProfile    *TutorProfile    `json:"tutorProfile,omitempty"`
	CreatedAt       time.Time        `json:"createdAt"`
	UpdatedAt       time.Time        `json:"updatedAt"`
}

type DirectoryPerson struct {
	FirstName      string  `json:"firstName,omitempty"`
	LastName       string  `json:"lastName,omitempty"`
	Specialty      string  `json:"specialty,omitempty"`
	Bio            string  `json:"bio,omitempty"`
	Degrees        string  `json:"degrees,omitempty"`
	Experience     string  `json:"experience,omitempty"`
	Certifications string  `json:"certifications,omitempty"`
	Avatar         *string `json:"avatar,omitempty"`
}

// PublicRef is a minimal user projection for messages, videos, notes, and appointments.
type PublicRef struct {
	ID           string `json:"_id"`
	Role         string `json:"role,omitempty"`
	Email        string `json:"email,omitempty"`
	PersonalInfo *struct {
		FirstName string  `json:"firstName,omitempty"`
		LastName  string  `json:"lastName,omitempty"`
		Avatar    *string `json:"avatar,omitempty"`
	} `json:"personalInfo,omitempty"`
	StudentProfile *struct {
		StudentID string `json:"studentId,omitempty"`
		Career    string `json:"career,omitempty"`
	} `json:"studentProfile,omitempty"`
}

// LoadPublicRefs fetches minimal projections for the given user IDs.
func LoadPublicRefs(ctx context.Context, db pgplatform.DBTX, ids []string) map[string]PublicRef {
	out := make(map[string]PublicRef, len(ids))
	if len(ids) == 0 {
		return out
	}
	rows, err := db.Query(ctx, `
		SELECT id, role, email, personal_info, student_profile
		FROM users WHERE id = ANY($1)
	`, ids)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var u PublicRef
		var piRaw, spRaw []byte
		if err := rows.Scan(&u.ID, &u.Role, &u.Email, &piRaw, &spRaw); err != nil {
			continue
		}
		if len(piRaw) > 0 {
			var pi struct {
				FirstName string  `json:"firstName,omitempty"`
				LastName  string  `json:"lastName,omitempty"`
				Avatar    *string `json:"avatar,omitempty"`
			}
			if json.Unmarshal(piRaw, &pi) == nil {
				u.PersonalInfo = &pi
			}
		}
		if len(spRaw) > 0 {
			var sp struct {
				StudentID string `json:"studentId,omitempty"`
				Career    string `json:"career,omitempty"`
			}
			if json.Unmarshal(spRaw, &sp) == nil {
				u.StudentProfile = &sp
			}
		}
		out[u.ID] = u
	}
	return out
}
