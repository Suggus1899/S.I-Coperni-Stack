package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"time"

	"golang.org/x/crypto/bcrypt"

	"copernico-api/internal/config"
	"copernico-api/internal/httpx"
	pgplatform "copernico-api/internal/platform/pg"
	"copernico-api/internal/users"
)

var demoDBRe = regexp.MustCompile(`^(?:test|.+_(?:demo|test))$`)

// AssertDemoDatabase refuses production env or databases without _demo/_test suffix.
func AssertDemoDatabase(nodeEnv, dbName string) error {
	if nodeEnv == "production" || !demoDBRe.MatchString(dbName) {
		return errors.New("Demo: usa una base con sufijo _demo o _test y NODE_ENV distinto de production")
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	_ = config.LoadDotEnv(".env")
	uri := os.Getenv("DATABASE_URL")
	password := os.Getenv("DEMO_PASSWORD")
	if err := AssertDemoDatabase(os.Getenv("NODE_ENV"), pgplatform.ExtractDBName(uri)); err != nil {
		return err
	}
	if !httpx.IsStrongPassword(password) {
		return errors.New("Demo: configura DEMO_PASSWORD con una contraseña fuerte")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := pgplatform.Connect(ctx, uri, "")
	if err != nil {
		return fmt.Errorf("No se pudieron crear los datos demo: %w", err)
	}
	defer conn.Close()

	type acct struct {
		email, role, firstName, studentID, specialty string
	}
	accounts := []acct{
		{"ana@copernico.example", "student", "Ana", "DEMO-001", ""},
		{"bruno@copernico.example", "student", "Bruno", "DEMO-002", ""},
		{"luis@copernico.example", "tutor", "Luis", "", "Matemáticas"},
		{"marta@copernico.example", "tutor", "Marta", "", "Física"},
		{"admin@copernico.example", "admin", "Administración", "", ""},
	}
	now := time.Now().UTC()
	for _, a := range accounts {
		var existingID, existingRole string
		err := conn.Pool.QueryRow(ctx, "SELECT id, role FROM users WHERE email = $1", a.email).Scan(&existingID, &existingRole)
		if pgplatform.IsNoRows(err) {
			hash, err := bcrypt.GenerateFromPassword([]byte(password), users.BcryptCost)
			if err != nil {
				return err
			}
			allow := true
			existingID = httpx.NewID()
			u := users.User{
				ID:                    existingID,
				Email:                 a.email,
				Password:              string(hash),
				Role:                  a.role,
				Status:                "active",
				PersonalInfo:          &users.PersonalInfo{FirstName: a.firstName, LastName: "Demo"},
				CommunicationSettings: &users.CommunicationSettings{AllowNotifications: &allow, EmailNotifications: &allow},
				CreatedAt:             now,
				UpdatedAt:             now,
			}
			if a.role == "student" {
				u.StudentProfile = &users.StudentProfile{StudentID: a.studentID}
			}
			if a.role == "tutor" {
				u.TutorProfile = &users.TutorProfile{Specialties: []string{a.specialty}}
			}
			if err := users.InsertUser(ctx, conn.Pool, u); err != nil {
				return err
			}
			existingRole = a.role
		} else if err != nil {
			return err
		}
		if existingRole != a.role {
			return errors.New("Demo: una cuenta de ejemplo existente tiene otro rol")
		}
		if a.role == "tutor" {
			var courseExists bool
			if err := conn.Pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM courses WHERE title = $1 AND instructor_id = $2)", a.specialty, existingID).Scan(&courseExists); err != nil {
				return err
			}
			if !courseExists {
				if _, err := conn.Pool.Exec(ctx, `
					INSERT INTO courses (id, title, instructor_id, is_published, level, enrolled_students, created_at, updated_at)
					VALUES ($1,$2,$3,TRUE,'beginner','[]'::jsonb,$4,$4)
				`, httpx.NewID(), a.specialty, existingID, now); err != nil {
					return err
				}
			}
		}
	}
	fmt.Println("Datos demo disponibles: ana, bruno, luis, marta y admin (@copernico.example). Las cuentas existentes conservan su contraseña.")
	return nil
}
