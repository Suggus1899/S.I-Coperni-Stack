package users

import (
	"slices"
	"strings"

	"copernico-api/internal/httpx"
)

// ProfileUpdateDTO lists only fields that a user is allowed to edit on their profile.
type ProfileUpdateDTO struct {
	PersonalInfo *struct {
		FirstName      *string `json:"firstName"`
		LastName       *string `json:"lastName"`
		Username       *string `json:"username"`
		Phone          *string `json:"phone"`
		Address        *string `json:"address"`
		City           *string `json:"city"`
		Country        *string `json:"country"`
		Province       *string `json:"province"`
		PostalCode     *string `json:"postalCode"`
		Specialty      *string `json:"specialty"`
		Degrees        *string `json:"degrees"`
		Experience     *string `json:"experience"`
		Certifications *string `json:"certifications"`
		Bio            *string `json:"bio"`
	} `json:"personalInfo"`
	AcademicProfile *struct {
		Institution     *string   `json:"institution"`
		Department      *string   `json:"department"`
		Title           *string   `json:"title"`
		ExperienceYears *float64  `json:"experienceYears"`
		Skills          *[]string `json:"skills"`
	} `json:"academicProfile"`
	StudentProfile *struct {
		Career   *string `json:"career"`
		Semester *int    `json:"semester"`
	} `json:"studentProfile"`
	TutorProfile *struct {
		Specialties         *[]string `json:"specialties"`
		TeachingMethods     *[]string `json:"teachingMethods"`
		MaxStudents         *int      `json:"maxStudents"`
		Available           *bool     `json:"available"`
		AppointmentDuration *int      `json:"appointmentDuration"`
	} `json:"tutorProfile"`
	CommunicationSettings *struct {
		AllowNotifications      *bool     `json:"allowNotifications"`
		EmailNotifications      *bool     `json:"emailNotifications"`
		NotificationPreferences *[]string `json:"notificationPreferences"`
	} `json:"communicationSettings"`
}

// CreateUserDTO validates admin account creation or public signup.
type CreateUserDTO struct {
	Email        string `json:"email"`
	Password     string `json:"password"`
	Role         string `json:"role"`
	PersonalInfo struct {
		FirstName string `json:"firstName"`
		LastName  string `json:"lastName"`
		Phone     string `json:"phone"`
	} `json:"personalInfo"`
	StudentProfile *struct {
		StudentID string `json:"studentId"`
	} `json:"studentProfile"`
	TutorProfile *struct {
		Specialties []string `json:"specialties"`
	} `json:"tutorProfile"`
}

// UpdateDocumentDTO validates document rename and tag updates.
type UpdateDocumentDTO struct {
	Name *string   `json:"name"`
	Tags *[]string `json:"tags"`
}

// ProfilePatch groups validated partial JSONB merges per user profile section.
type ProfilePatch struct {
	PersonalInfo          map[string]any
	AcademicProfile       map[string]any
	StudentProfile        map[string]any
	TutorProfile          map[string]any
	CommunicationSettings map[string]any
}

// ValidateAndBuildProfilePatch validates editable fields and returns partial section maps.
func ValidateAndBuildProfilePatch(dto ProfileUpdateDTO) (ProfilePatch, error) {
	patch := ProfilePatch{}
	var details []httpx.Detail

	checkText := func(target *map[string]any, prefix, field string, v *string, minLen, maxLen int, msg string) {
		if v == nil {
			return
		}
		trimmed := strings.TrimSpace(*v)
		n := len([]rune(trimmed))
		if n < minLen || n > maxLen {
			details = append(details, httpx.Detail{Path: prefix + "." + field, Message: msg})
			return
		}
		if *target == nil {
			*target = map[string]any{}
		}
		(*target)[field] = trimmed
	}
	checkList := func(target *map[string]any, prefix, field string, v *[]string, maxItems, maxLen int) {
		if v == nil {
			return
		}
		if len(*v) > maxItems {
			details = append(details, httpx.Detail{Path: prefix + "." + field, Message: "Demasiados elementos"})
			return
		}
		cleaned := make([]string, 0, len(*v))
		for _, item := range *v {
			s := strings.TrimSpace(item)
			if s == "" || len([]rune(s)) > maxLen {
				details = append(details, httpx.Detail{Path: prefix + "." + field, Message: "Elemento no válido"})
				return
			}
			cleaned = append(cleaned, s)
		}
		if *target == nil {
			*target = map[string]any{}
		}
		(*target)[field] = cleaned
	}
	setVal := func(target *map[string]any, field string, val any) {
		if *target == nil {
			*target = map[string]any{}
		}
		(*target)[field] = val
	}

	if p := dto.PersonalInfo; p != nil {
		checkText(&patch.PersonalInfo, "personalInfo", "firstName", p.FirstName, 2, 60, "El nombre debe tener entre 2 y 60 caracteres")
		checkText(&patch.PersonalInfo, "personalInfo", "lastName", p.LastName, 2, 60, "El apellido debe tener entre 2 y 60 caracteres")
		checkText(&patch.PersonalInfo, "personalInfo", "username", p.Username, 0, 60, "Usuario demasiado largo")
		checkText(&patch.PersonalInfo, "personalInfo", "phone", p.Phone, 0, 30, "Teléfono demasiado largo")
		checkText(&patch.PersonalInfo, "personalInfo", "address", p.Address, 0, 200, "Dirección demasiado larga")
		checkText(&patch.PersonalInfo, "personalInfo", "city", p.City, 0, 100, "Ciudad demasiado larga")
		checkText(&patch.PersonalInfo, "personalInfo", "country", p.Country, 0, 100, "País demasiado largo")
		checkText(&patch.PersonalInfo, "personalInfo", "province", p.Province, 0, 100, "Provincia demasiado larga")
		checkText(&patch.PersonalInfo, "personalInfo", "postalCode", p.PostalCode, 0, 20, "Código postal demasiado largo")
		checkText(&patch.PersonalInfo, "personalInfo", "specialty", p.Specialty, 0, 200, "Especialidad demasiado larga")
		checkText(&patch.PersonalInfo, "personalInfo", "degrees", p.Degrees, 0, 500, "Títulos demasiado largos")
		checkText(&patch.PersonalInfo, "personalInfo", "experience", p.Experience, 0, 500, "Experiencia demasiado larga")
		checkText(&patch.PersonalInfo, "personalInfo", "certifications", p.Certifications, 0, 500, "Certificaciones demasiado largas")
		checkText(&patch.PersonalInfo, "personalInfo", "bio", p.Bio, 0, 1000, "Biografía demasiado larga")
	}
	if a := dto.AcademicProfile; a != nil {
		checkText(&patch.AcademicProfile, "academicProfile", "institution", a.Institution, 0, 200, "Institución demasiado larga")
		checkText(&patch.AcademicProfile, "academicProfile", "department", a.Department, 0, 200, "Departamento demasiado largo")
		checkText(&patch.AcademicProfile, "academicProfile", "title", a.Title, 0, 200, "Título demasiado largo")
		if a.ExperienceYears != nil {
			if *a.ExperienceYears < 0 || *a.ExperienceYears > 80 {
				details = append(details, httpx.Detail{Path: "academicProfile.experienceYears", Message: "Años de experiencia inválidos"})
			} else {
				setVal(&patch.AcademicProfile, "experienceYears", *a.ExperienceYears)
			}
		}
		checkList(&patch.AcademicProfile, "academicProfile", "skills", a.Skills, 50, 60)
	}
	if s := dto.StudentProfile; s != nil {
		checkText(&patch.StudentProfile, "studentProfile", "career", s.Career, 0, 200, "Carrera demasiado larga")
		if s.Semester != nil {
			if *s.Semester < 0 || *s.Semester > 30 {
				details = append(details, httpx.Detail{Path: "studentProfile.semester", Message: "Semestre inválido"})
			} else {
				setVal(&patch.StudentProfile, "semester", *s.Semester)
			}
		}
	}
	if t := dto.TutorProfile; t != nil {
		checkList(&patch.TutorProfile, "tutorProfile", "specialties", t.Specialties, 20, 80)
		checkList(&patch.TutorProfile, "tutorProfile", "teachingMethods", t.TeachingMethods, 20, 80)
		if t.MaxStudents != nil {
			if *t.MaxStudents < 0 || *t.MaxStudents > 500 {
				details = append(details, httpx.Detail{Path: "tutorProfile.maxStudents", Message: "Máximo de estudiantes inválido"})
			} else {
				setVal(&patch.TutorProfile, "maxStudents", *t.MaxStudents)
			}
		}
		if t.Available != nil {
			setVal(&patch.TutorProfile, "available", *t.Available)
		}
		if t.AppointmentDuration != nil {
			if *t.AppointmentDuration < 15 || *t.AppointmentDuration > 240 {
				details = append(details, httpx.Detail{Path: "tutorProfile.appointmentDuration", Message: "La duración debe estar entre 15 y 240 minutos"})
			} else {
				setVal(&patch.TutorProfile, "appointmentDuration", *t.AppointmentDuration)
			}
		}
	}
	if c := dto.CommunicationSettings; c != nil {
		if c.AllowNotifications != nil {
			setVal(&patch.CommunicationSettings, "allowNotifications", *c.AllowNotifications)
		}
		if c.EmailNotifications != nil {
			setVal(&patch.CommunicationSettings, "emailNotifications", *c.EmailNotifications)
		}
		checkList(&patch.CommunicationSettings, "communicationSettings", "notificationPreferences", c.NotificationPreferences, 20, 60)
	}

	if len(details) > 0 {
		return ProfilePatch{}, httpx.ValidationError(details...)
	}
	return patch, nil
}

// ValidateCreateUser validates signup or admin user creation input and normalizes values.
func ValidateCreateUser(dto *CreateUserDTO, allowAdmin bool) error {
	var details []httpx.Detail
	dto.Email = httpx.NormalizeEmail(dto.Email)
	if !httpx.ValidEmail(dto.Email) {
		details = append(details, httpx.Detail{Path: "email", Message: "El correo no es válido"})
	}
	if !httpx.IsStrongPassword(dto.Password) {
		details = append(details, httpx.Detail{Path: "password", Message: httpx.PasswordPolicyMessage})
	}
	allowedRoles := []string{"student", "tutor"}
	if allowAdmin {
		allowedRoles = append(allowedRoles, "admin")
	}
	if !slices.Contains(allowedRoles, dto.Role) {
		details = append(details, httpx.Detail{Path: "role", Message: "Rol no permitido"})
	}
	dto.PersonalInfo.FirstName = strings.TrimSpace(dto.PersonalInfo.FirstName)
	dto.PersonalInfo.LastName = strings.TrimSpace(dto.PersonalInfo.LastName)
	dto.PersonalInfo.Phone = strings.TrimSpace(dto.PersonalInfo.Phone)
	if n := len([]rune(dto.PersonalInfo.FirstName)); n < 2 || n > 60 {
		details = append(details, httpx.Detail{Path: "personalInfo.firstName", Message: "El nombre debe tener entre 2 y 60 caracteres"})
	}
	if n := len([]rune(dto.PersonalInfo.LastName)); n < 2 || n > 60 {
		details = append(details, httpx.Detail{Path: "personalInfo.lastName", Message: "El apellido debe tener entre 2 y 60 caracteres"})
	}
	if len([]rune(dto.PersonalInfo.Phone)) > 30 {
		details = append(details, httpx.Detail{Path: "personalInfo.phone", Message: "Teléfono demasiado largo"})
	}
	if dto.Role == "student" {
		sid := ""
		if dto.StudentProfile != nil {
			sid = strings.TrimSpace(dto.StudentProfile.StudentID)
			dto.StudentProfile.StudentID = sid
		}
		if sid == "" || len([]rune(sid)) > 30 {
			details = append(details, httpx.Detail{Path: "studentProfile.studentId", Message: "El ID estudiantil es obligatorio"})
		}
	}
	if dto.Role == "tutor" {
		var cleaned []string
		if dto.TutorProfile != nil {
			if len(dto.TutorProfile.Specialties) > 20 {
				details = append(details, httpx.Detail{Path: "tutorProfile.specialties", Message: "Demasiadas especialidades"})
			}
			for _, sp := range dto.TutorProfile.Specialties {
				if s := strings.TrimSpace(sp); s != "" && len([]rune(s)) <= 80 {
					cleaned = append(cleaned, s)
				}
			}
			dto.TutorProfile.Specialties = cleaned
		}
		if len(cleaned) == 0 {
			details = append(details, httpx.Detail{Path: "tutorProfile.specialties", Message: "Indica al menos una especialidad"})
		}
	}
	if len(details) > 0 {
		return httpx.ValidationError(details...)
	}
	return nil
}

// ValidateDocumentUpdate validates name and tags fields for PATCH /profile/documents/{docId}.
func ValidateDocumentUpdate(dto UpdateDocumentDTO) (*string, *[]string, error) {
	if dto.Name == nil && dto.Tags == nil {
		return nil, nil, httpx.ValidationError(httpx.Detail{Message: "Indica un nombre o etiquetas para actualizar"})
	}
	var cleanName *string
	var cleanTags *[]string
	if dto.Name != nil {
		name := strings.TrimSpace(*dto.Name)
		if name == "" || len([]rune(name)) > 120 {
			return nil, nil, httpx.ValidationError(httpx.Detail{Path: "name", Message: "El nombre debe tener entre 1 y 120 caracteres"})
		}
		cleanName = &name
	}
	if dto.Tags != nil {
		if len(*dto.Tags) > 10 {
			return nil, nil, httpx.ValidationError(httpx.Detail{Path: "tags", Message: "Máximo 10 etiquetas"})
		}
		tags := make([]string, 0, len(*dto.Tags))
		for _, tag := range *dto.Tags {
			t := strings.TrimSpace(tag)
			if t == "" || len([]rune(t)) > 30 {
				return nil, nil, httpx.ValidationError(httpx.Detail{Path: "tags", Message: "Etiqueta no válida"})
			}
			tags = append(tags, t)
		}
		cleanTags = &tags
	}
	return cleanName, cleanTags, nil
}
