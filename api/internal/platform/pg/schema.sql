CREATE TABLE IF NOT EXISTS users (
  id TEXT PRIMARY KEY,
  email TEXT NOT NULL UNIQUE,
  password TEXT NOT NULL,
  role TEXT NOT NULL CHECK (role IN ('student', 'tutor', 'admin')),
  status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'inactive', 'suspended', 'deleted')),
  personal_info JSONB NOT NULL DEFAULT '{}'::jsonb,
  academic_profile JSONB,
  tutor_profile JSONB,
  student_profile JSONB,
  communication_settings JSONB NOT NULL DEFAULT '{}'::jsonb,
  email_verified BOOLEAN NOT NULL DEFAULT FALSE,
  last_login TIMESTAMPTZ,
  login_attempts INTEGER NOT NULL DEFAULT 0,
  locked_until TIMESTAMPTZ,
  session_version INTEGER NOT NULL DEFAULT 0,
  schedule_version INTEGER NOT NULL DEFAULT 0,
  avatar_key TEXT NOT NULL DEFAULT '',
  documents JSONB NOT NULL DEFAULT '[]'::jsonb,
  created_by TEXT,
  updated_by TEXT,
  deleted_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_users_role ON users (role);
CREATE INDEX IF NOT EXISTS idx_users_status ON users (status);

CREATE TABLE IF NOT EXISTS courses (
  id TEXT PRIMARY KEY,
  title TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  category TEXT NOT NULL DEFAULT '',
  level TEXT NOT NULL DEFAULT 'beginner',
  instructor_id TEXT NOT NULL REFERENCES users(id),
  is_published BOOLEAN NOT NULL DEFAULT FALSE,
  enrolled_students JSONB NOT NULL DEFAULT '[]'::jsonb,
  created_at TIMESTAMPTZ NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_courses_instructor ON courses (instructor_id);
CREATE INDEX IF NOT EXISTS idx_courses_category ON courses (category);
CREATE INDEX IF NOT EXISTS idx_courses_published ON courses (is_published);
CREATE INDEX IF NOT EXISTS idx_courses_enrolled_gin ON courses USING gin (enrolled_students);

CREATE TABLE IF NOT EXISTS appointments (
  id TEXT PRIMARY KEY,
  student_id TEXT NOT NULL REFERENCES users(id),
  tutor_id TEXT NOT NULL REFERENCES users(id),
  course_id TEXT NOT NULL REFERENCES courses(id),
  topic TEXT NOT NULL DEFAULT '',
  starts_at TIMESTAMPTZ NOT NULL,
  ends_at TIMESTAMPTZ NOT NULL,
  duration_minutes INTEGER NOT NULL,
  location TEXT NOT NULL DEFAULT 'virtual' CHECK (location IN ('virtual', 'presencial')),
  meeting_link TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'confirmed', 'rejected', 'cancelled', 'completed')),
  cancelled_by TEXT,
  cancellation_reason TEXT,
  completed_at TIMESTAMPTZ,
  internal_notes JSONB NOT NULL DEFAULT '[]'::jsonb,
  student_rating INTEGER,
  student_feedback TEXT,
  tutor_rating INTEGER,
  tutor_feedback TEXT,
  created_at TIMESTAMPTZ NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_appointments_student_starts ON appointments (student_id, starts_at);
CREATE INDEX IF NOT EXISTS idx_appointments_tutor_status_starts ON appointments (tutor_id, status, starts_at);
CREATE INDEX IF NOT EXISTS idx_appointments_tutor_student_status ON appointments (tutor_id, student_id, status);

CREATE TABLE IF NOT EXISTS class_videos (
  id TEXT PRIMARY KEY,
  title TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  subject TEXT NOT NULL,
  topic TEXT NOT NULL DEFAULT '',
  grade TEXT NOT NULL DEFAULT '',
  duration INTEGER,
  youtube_id TEXT NOT NULL,
  uploaded_by TEXT NOT NULL REFERENCES users(id),
  visibility TEXT NOT NULL DEFAULT 'students' CHECK (visibility IN ('private', 'students', 'public')),
  allowed_students TEXT[] NOT NULL DEFAULT '{}'::text[],
  views INTEGER NOT NULL DEFAULT 0,
  likes INTEGER NOT NULL DEFAULT 0,
  liked_by TEXT[] NOT NULL DEFAULT '{}'::text[],
  status TEXT NOT NULL DEFAULT 'published' CHECK (status IN ('published', 'archived')),
  tags TEXT[] NOT NULL DEFAULT '{}'::text[],
  updated_by TEXT,
  created_at TIMESTAMPTZ NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_class_videos_subject_status ON class_videos (subject, status);
CREATE INDEX IF NOT EXISTS idx_class_videos_uploaded_status ON class_videos (uploaded_by, status);
CREATE INDEX IF NOT EXISTS idx_class_videos_created_at ON class_videos (created_at DESC);
CREATE INDEX IF NOT EXISTS idx_class_videos_tags_gin ON class_videos USING gin (tags);
CREATE INDEX IF NOT EXISTS idx_class_videos_allowed_gin ON class_videos USING gin (allowed_students);

CREATE TABLE IF NOT EXISTS video_progresses (
  id TEXT PRIMARY KEY,
  student_id TEXT NOT NULL REFERENCES users(id),
  video_id TEXT NOT NULL REFERENCES class_videos(id) ON DELETE CASCADE,
  watch_time DOUBLE PRECISION NOT NULL DEFAULT 0,
  total_duration DOUBLE PRECISION NOT NULL DEFAULT 0,
  progress_percentage INTEGER NOT NULL DEFAULT 0,
  status TEXT NOT NULL DEFAULT 'not_started',
  is_completed BOOLEAN NOT NULL DEFAULT FALSE,
  completed_at TIMESTAMPTZ,
  viewing_sessions JSONB NOT NULL DEFAULT '[]'::jsonb,
  total_sessions INTEGER NOT NULL DEFAULT 0,
  average_session_duration INTEGER NOT NULL DEFAULT 0,
  last_watched_at TIMESTAMPTZ NOT NULL,
  video_title TEXT NOT NULL DEFAULT '',
  video_subject TEXT NOT NULL DEFAULT '',
  video_topic TEXT NOT NULL DEFAULT '',
  uploaded_by TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL,
  UNIQUE (student_id, video_id)
);
CREATE INDEX IF NOT EXISTS idx_video_progresses_student_subject ON video_progresses (student_id, video_subject);
CREATE INDEX IF NOT EXISTS idx_video_progresses_student_completed ON video_progresses (student_id, is_completed);
CREATE INDEX IF NOT EXISTS idx_video_progresses_video_completed ON video_progresses (video_id, is_completed);

CREATE TABLE IF NOT EXISTS video_progress_requests (
  request_id TEXT PRIMARY KEY,
  student_id TEXT NOT NULL,
  video_id TEXT NOT NULL,
  payload_hash TEXT NOT NULL,
  result JSONB NOT NULL,
  expires_at TIMESTAMPTZ NOT NULL,
  created_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_video_progress_requests_expires ON video_progress_requests (expires_at);

CREATE TABLE IF NOT EXISTS progress_trackings (
  id TEXT PRIMARY KEY,
  student_id TEXT NOT NULL REFERENCES users(id),
  tracked_by TEXT NOT NULL,
  subject TEXT NOT NULL,
  metrics JSONB NOT NULL DEFAULT '{}'::jsonb,
  observations TEXT NOT NULL DEFAULT '',
  competency_level TEXT NOT NULL,
  tracking_period JSONB NOT NULL DEFAULT '{}'::jsonb,
  progress_history JSONB NOT NULL DEFAULT '[]'::jsonb,
  created_by TEXT,
  updated_by TEXT,
  created_at TIMESTAMPTZ NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_progress_trackings_student_subject ON progress_trackings (student_id, subject);
CREATE INDEX IF NOT EXISTS idx_progress_trackings_tracked_created ON progress_trackings (tracked_by, created_at DESC);

CREATE TABLE IF NOT EXISTS messages (
  id TEXT PRIMARY KEY,
  sender_id TEXT NOT NULL REFERENCES users(id),
  receiver_id TEXT NOT NULL REFERENCES users(id),
  text TEXT NOT NULL,
  read BOOLEAN NOT NULL DEFAULT FALSE,
  read_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_messages_pair_created ON messages (sender_id, receiver_id, created_at);
CREATE INDEX IF NOT EXISTS idx_messages_receiver_read ON messages (receiver_id, read);

CREATE TABLE IF NOT EXISTS notifications (
  id TEXT PRIMARY KEY,
  user_id TEXT NOT NULL REFERENCES users(id),
  title TEXT NOT NULL,
  message TEXT NOT NULL,
  type TEXT NOT NULL,
  priority TEXT NOT NULL DEFAULT 'medium',
  category TEXT NOT NULL DEFAULT 'system',
  action_url TEXT NOT NULL DEFAULT '',
  action_label TEXT NOT NULL DEFAULT '',
  related_appointment_id TEXT,
  related_user_id TEXT,
  allow_response BOOLEAN NOT NULL DEFAULT FALSE,
  response_options TEXT[],
  user_response TEXT NOT NULL DEFAULT '',
  responded_at TIMESTAMPTZ,
  response_data JSONB,
  read BOOLEAN NOT NULL DEFAULT FALSE,
  sent BOOLEAN NOT NULL DEFAULT FALSE,
  delivered BOOLEAN NOT NULL DEFAULT FALSE,
  delivery_method TEXT[] NOT NULL DEFAULT ARRAY['in_app']::text[],
  delivery_log JSONB NOT NULL DEFAULT '[]'::jsonb,
  scheduled_for TIMESTAMPTZ,
  expires_at TIMESTAMPTZ NOT NULL,
  sent_at TIMESTAMPTZ,
  batch_id TEXT NOT NULL DEFAULT '',
  is_reminder BOOLEAN NOT NULL DEFAULT FALSE,
  reminder_for TEXT,
  reminder_count INTEGER NOT NULL DEFAULT 0,
  max_reminders INTEGER NOT NULL DEFAULT 3,
  interaction_log JSONB NOT NULL DEFAULT '[]'::jsonb,
  created_by TEXT,
  updated_by TEXT,
  created_at TIMESTAMPTZ NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_notifications_user_read ON notifications (user_id, read);
CREATE INDEX IF NOT EXISTS idx_notifications_user_type ON notifications (user_id, type);
CREATE INDEX IF NOT EXISTS idx_notifications_user_created ON notifications (user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS notes (
  id TEXT PRIMARY KEY,
  title TEXT NOT NULL,
  content TEXT NOT NULL,
  subject TEXT NOT NULL DEFAULT '',
  tags TEXT[] NOT NULL DEFAULT '{}'::text[],
  author TEXT NOT NULL,
  user_id TEXT NOT NULL REFERENCES users(id),
  shared_with JSONB NOT NULL DEFAULT '[]'::jsonb,
  is_favorite BOOLEAN NOT NULL DEFAULT FALSE,
  date TIMESTAMPTZ NOT NULL,
  created_at TIMESTAMPTZ NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_notes_user_created ON notes (user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_notes_tags_gin ON notes USING gin (tags);
CREATE INDEX IF NOT EXISTS idx_notes_shared_gin ON notes USING gin (shared_with);

CREATE TABLE IF NOT EXISTS rate_limit_buckets (
  bucket_key TEXT NOT NULL,
  ip TEXT NOT NULL,
  hits INTEGER NOT NULL,
  reset_at TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (bucket_key, ip)
);
CREATE INDEX IF NOT EXISTS idx_rate_limit_buckets_reset_at ON rate_limit_buckets (reset_at);
