import type { UserSummary } from './auth';

export type AppointmentStatus = 'pending' | 'confirmed' | 'completed' | 'cancelled' | 'rejected';

export interface CourseSummary {
  _id: string;
  title: string;
  category?: string;
  level?: string;
}

export interface AppointmentNote {
  authorId: string;
  note: string;
  createdAt: string;
}

export interface Appointment {
  _id: string;
  studentId: UserSummary | null;
  tutorId: UserSummary | null;
  courseId: CourseSummary | null;
  startsAt: string;
  endsAt: string;
  durationMinutes: number;
  location?: 'presencial' | 'virtual';
  meetingLink?: string;
  status: AppointmentStatus;
  topic?: string;
  internalNotes?: AppointmentNote[];
  cancelledBy?: string;
  cancellationReason?: string | null;
  completedAt?: string;
  studentRating?: number;
  studentFeedback?: string;
  tutorRating?: number;
  tutorFeedback?: string;
  createdAt: string;
  updatedAt: string;
}
