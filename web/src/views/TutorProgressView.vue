<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { RouterLink } from 'vue-router';
import type { ApiResponse } from '../types/api';
import type { Appointment } from '../types/appointments';
import type { StudentVideoStats } from '../types/progress';
import apiClient from '../services/axiosConfig';
import '../styles/VideoProgress.css';
import '../styles/TutorProgress.css';

interface SubjectView {
  subject: string; totalSessions: number; completedSessions: number; topics: string[];
  progress: number; videoProgress: StudentVideoStats['bySubject'][number] | null;
}
interface StudentProgressView {
  id: string; name: string; totalAppointments: number; completedAppointments: number;
  subjects: SubjectView[]; overallProgress: number; attendance: number; lastActivityFormatted: string;
}

const students = ref<StudentProgressView[]>([]);
const loading = ref(true);
const error = ref('');
const selectedSubject = ref('all');

const timeAgo = (d: string) => {
  const h = Math.floor((Date.now() - new Date(d).getTime()) / 3600000);
  if (h < 1) return 'Hace menos de 1 hora';
  if (h < 24) return `Hace ${h} hora${h > 1 ? 's' : ''}`;
  const days = Math.floor(h / 24);
  return `Hace ${days} día${days > 1 ? 's' : ''}`;
};

const load = async () => {
  loading.value = true;
  error.value = '';
  try {
    const res = await apiClient.get<ApiResponse<Appointment[]>>('/appointments');
    const relevant = (res.data.data || []).filter((a) => ['confirmed', 'completed'].includes(a.status));
    const map = new Map<string, { id: string; name: string; total: number; completed: number; last: string | null; subjects: Map<string, { subject: string; totalSessions: number; completedSessions: number; topics: Set<string> }> }>();
    relevant.forEach((a) => {
      const id = a.studentId?._id;
      if (!id) return;
      const name = a.studentId?.personalInfo ? `${a.studentId.personalInfo.firstName || ''} ${a.studentId.personalInfo.lastName || ''}`.trim() : a.studentId?.email || 'Estudiante';
      let g = map.get(id);
      if (!g) { g = { id, name, total: 0, completed: 0, last: null, subjects: new Map() }; map.set(id, g); }
      const subj = a.courseId?.title || 'Sin curso';
      let sg = g.subjects.get(subj);
      if (!sg) { sg = { subject: subj, totalSessions: 0, completedSessions: 0, topics: new Set() }; g.subjects.set(subj, sg); }
      sg.totalSessions++;
      g.total++;
      if (a.status === 'completed') {
        sg.completedSessions++;
        g.completed++;
        if (!g.last || new Date(a.startsAt) > new Date(g.last)) g.last = a.startsAt;
      }
      if (a.topic) sg.topics.add(a.topic);
    });

    students.value = await Promise.all(Array.from(map.values()).map(async (g) => {
      let vp: StudentVideoStats = { bySubject: [], overall: { totalVideosWatched: 0, totalCompletedVideos: 0 } };
      try {
        const vr = await apiClient.get<ApiResponse<StudentVideoStats>>(`/video-progress/student-stats?studentId=${g.id}`);
        vp = vr.data.data;
      } catch {
        // Progreso de vídeo opcional si aún no hay datos.
      }
      const subjects = Array.from(g.subjects.values()).map((s) => ({
        subject: s.subject,
        totalSessions: s.totalSessions,
        completedSessions: s.completedSessions,
        topics: Array.from(s.topics),
        progress: s.totalSessions > 0 ? Math.round((s.completedSessions / s.totalSessions) * 100) : 0,
        videoProgress: vp.bySubject.find((vs) => vs.subject === s.subject) || null,
      }));
      const pct = g.total > 0 ? Math.round((g.completed / g.total) * 100) : 0;
      return { id: g.id, name: g.name, totalAppointments: g.total, completedAppointments: g.completed, subjects, overallProgress: pct, attendance: pct, lastActivityFormatted: g.last ? timeAgo(g.last) : 'Sin actividad' };
    }));
  } catch {
    error.value = 'No se pudo cargar el progreso de los estudiantes';
  } finally {
    loading.value = false;
  }
};

const allSubjects = computed(() => Array.from(new Set(students.value.flatMap((s) => s.subjects.map((sub) => sub.subject)))));
const filtered = computed(() => (selectedSubject.value === 'all' ? students.value : students.value.filter((s) => s.subjects.some((sub) => sub.subject === selectedSubject.value))));
onMounted(() => void load());
</script>

<template>
  <div v-if="loading" class="progreso-page progreso-page--loading" role="status"><div class="progreso-page__spinner" /><p>Cargando progreso...</p></div>
  <div v-else class="progreso-page">
    <header class="progreso-page__header"><h1 class="progreso-page__title">Progreso</h1><p class="progreso-page__subtitle">Rendimiento y progreso de tus estudiantes</p></header>
    <div v-if="error" class="progreso-page__alert" role="alert">{{ error }} <button type="button" @click="load">Reintentar</button></div>
    <div v-if="students.length" class="progreso-page__toolbar">
      <label class="progreso-page__filter-wrap">
        <span class="progreso-page__filter-label">Materia</span>
        <select v-model="selectedSubject" class="progreso-page__select" aria-label="Filtrar por materia">
          <option value="all">Todas las materias ({{ students.length }} estudiantes)</option>
          <option v-for="s in allSubjects" :key="s" :value="s">
            {{ s }} ({{ students.filter((st) => st.subjects.some((sub) => sub.subject === s)).length }} estudiante{{ students.filter((st) => st.subjects.some((sub) => sub.subject === s)).length !== 1 ? 's' : '' }})
          </option>
        </select>
      </label>
    </div>
    <div v-if="!error && !filtered.length" class="progreso-page__empty">
      <h3>{{ students.length === 0 ? 'No hay progreso registrado' : 'No hay estudiantes para esta materia' }}</h3>
      <p>{{ students.length === 0 ? 'El progreso aparecerá cuando tengas sesiones completadas con estudiantes.' : 'Selecciona otra materia o "Todas las materias".' }}</p>
      <div v-if="students.length === 0" class="progreso-page__help">
        <h4>¿Cómo funciona el progreso?</h4>
        <ul>
          <li>Se calcula con las sesiones completadas</li>
          <li>Se agrupa por materia para seguimiento detallado</li>
          <li>La asistencia es sesiones completadas vs programadas</li>
        </ul>
      </div>
    </div>
    <div v-else-if="!error" class="progreso-page__grid">
      <article v-for="s in filtered" :key="s.id" class="progreso-page__card">
        <div class="progreso-page__card-header">
          <h3 class="progreso-page__card-name">{{ s.name }}</h3>
          <div class="progreso-page__card-badges">
            <span v-for="sub in s.subjects" :key="sub.subject" class="progreso-page__card-badge">{{ sub.subject }}</span>
          </div>
        </div>
        <div class="progreso-page__card-metrics">
          <div class="progreso-page__card-metric">
            <span class="progreso-page__card-metric-label">Progreso general</span>
            <div class="progreso-page__card-metric-value progreso-page__card-metric-value--circle">{{ s.overallProgress }}%</div>
            <span class="progreso-page__card-metric-detail">{{ s.completedAppointments }}/{{ s.totalAppointments }} sesiones</span>
          </div>
          <div class="progreso-page__card-metric">
            <span class="progreso-page__card-metric-label">Asistencia</span>
            <div class="progreso-page__card-progress-bar">
              <div
                class="progreso-page__card-progress-fill"
                :style="{ width: `${s.attendance}%` }"
                role="progressbar"
                :aria-label="`Asistencia de ${s.name}`"
                aria-valuemin="0"
                aria-valuemax="100"
                :aria-valuenow="s.attendance"
              />
            </div>
            <span class="progreso-page__card-metric-detail">{{ s.attendance }}%</span>
          </div>
        </div>
        <div class="progreso-page__card-subjects">
          <h4>Progreso por materia</h4>
          <div v-for="sub in s.subjects" :key="sub.subject" class="progreso-page__subject">
            <div class="progreso-page__subject-head"><span class="progreso-page__subject-name">{{ sub.subject }}</span><span class="progreso-page__subject-pct">{{ sub.progress }}%</span></div>
            <div class="progreso-page__subject-bar">
              <div
                class="progreso-page__subject-fill"
                :style="{ width: `${sub.progress}%` }"
                role="progressbar"
                :aria-label="`Progreso de ${sub.subject} para ${s.name}`"
                aria-valuemin="0"
                aria-valuemax="100"
                :aria-valuenow="sub.progress"
              />
            </div>
            <div class="progreso-page__subject-meta">
              <span>{{ sub.completedSessions }}/{{ sub.totalSessions }} sesiones</span>
              <span v-if="sub.topics.length">{{ sub.topics.length }} tema{{ sub.topics.length !== 1 ? 's' : '' }}</span>
            </div>
            <div v-if="sub.videoProgress" class="progreso-page__subject-videos">
              <span>Videos: {{ sub.videoProgress.completedVideos }}/{{ sub.videoProgress.totalVideos }} ({{ sub.videoProgress.completionRate }}%)</span>
              <div class="progreso-page__subject-bar progreso-page__subject-bar--thin">
                <div
                  class="progreso-page__subject-fill progreso-page__subject-fill--alt"
                  :style="{ width: `${sub.videoProgress.completionRate}%` }"
                  role="progressbar"
                  :aria-label="`Videos completados de ${sub.subject} para ${s.name}`"
                  aria-valuemin="0"
                  aria-valuemax="100"
                  :aria-valuenow="sub.videoProgress.completionRate"
                />
              </div>
            </div>
            <div v-if="sub.topics.length" class="progreso-page__subject-tags">
              <span v-for="(topic, i) in sub.topics.slice(0, 3)" :key="i" class="progreso-page__subject-tag">{{ topic }}</span>
              <span v-if="sub.topics.length > 3" class="progreso-page__subject-tag progreso-page__subject-tag--more">+{{ sub.topics.length - 3 }}</span>
            </div>
          </div>
        </div>
        <div class="progreso-page__card-footer">
          <span class="progreso-page__card-activity">Última actividad: {{ s.lastActivityFormatted }}</span>
          <div class="progreso-page__card-actions">
            <RouterLink class="progreso-page__btn" to="/dashboard/estudiantes">Ver estudiantes</RouterLink>
            <RouterLink class="progreso-page__btn progreso-page__btn--outline" to="/dashboard/videos-tutor">Gestionar videos</RouterLink>
          </div>
        </div>
      </article>
    </div>
  </div>
</template>
