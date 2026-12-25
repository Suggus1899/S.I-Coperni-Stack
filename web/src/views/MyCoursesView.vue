<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { RouterLink } from 'vue-router';
import type { ApiResponse } from '../types/api';
import type { Appointment } from '../types/appointments';
import apiClient from '../services/axiosConfig';
import { getAppointmentTutor } from '../services/appointments';
import '../styles/MyCourses.css';

interface CourseView {
  id: string; subject: string; tutorId?: string; tutorName: string;
  appointments: Appointment[]; totalSessions: number; completedSessions: number; upcomingSessions: number;
  topics: string[]; progress: number; nextAppointment?: Appointment; lastAppointment?: Appointment; status: 'active' | 'completed';
}

const courses = ref<CourseView[]>([]);
const loading = ref(true);
const error = ref('');
const searchTerm = ref('');
const filterStatus = ref<'all' | 'active' | 'completed'>('all');

const load = async () => {
  loading.value = true;
  error.value = '';
  try {
    const res = await apiClient.get<ApiResponse<Appointment[]>>('/appointments');
    const confirmed = (res.data.data || []).filter((a) => ['confirmed', 'completed'].includes(a.status));
    const map = new Map<string, Omit<CourseView, 'topics' | 'progress' | 'status'> & { topics: Set<string> }>();
    confirmed.forEach((a) => {
      const tutor = getAppointmentTutor(a);
      const subject = a.courseId?.title || 'Sin curso';
      const key = `${tutor.id}-${subject}`;
      let g = map.get(key);
      if (!g) {
        g = { id: key, subject, tutorId: tutor.id, tutorName: tutor.name, appointments: [], totalSessions: 0, completedSessions: 0, upcomingSessions: 0, topics: new Set() };
        map.set(key, g);
      }
      g.appointments.push(a);
      g.totalSessions++;
      if (a.status === 'completed') g.completedSessions++;
      else g.upcomingSessions++;
      if (a.topic) g.topics.add(a.topic);
    });
    courses.value = Array.from(map.values()).map((c) => ({
      ...c,
      topics: Array.from(c.topics),
      progress: c.totalSessions > 0 ? Math.round((c.completedSessions / c.totalSessions) * 100) : 0,
      nextAppointment: c.appointments.filter((a) => a.status === 'confirmed' && new Date(a.startsAt) > new Date()).sort((a, b) => new Date(a.startsAt).getTime() - new Date(b.startsAt).getTime())[0],
      lastAppointment: c.appointments.filter((a) => a.status === 'completed').sort((a, b) => new Date(b.startsAt).getTime() - new Date(a.startsAt).getTime())[0],
      status: c.upcomingSessions > 0 ? 'active' : 'completed',
    }));
  } catch {
    error.value = 'No se pudieron cargar tus cursos';
  } finally {
    loading.value = false;
  }
};

const filtered = computed(() => courses.value.filter((c) => {
  if (filterStatus.value !== 'all' && c.status !== filterStatus.value) return false;
  const q = searchTerm.value.toLowerCase();
  if (!q) return true;
  return c.subject.toLowerCase().includes(q) || c.tutorName.toLowerCase().includes(q) || c.topics.some((t) => t.toLowerCase().includes(q));
}));

const avgProgress = computed(() => (courses.value.length ? Math.round(courses.value.reduce((a, c) => a + c.progress, 0) / courses.value.length) : 0));
const formatDate = (dateString?: string) => {
  if (!dateString) return 'No programada';
  const d = new Date(dateString);
  const now = new Date();
  if (d.toDateString() === now.toDateString()) return `Hoy a las ${d.toLocaleTimeString('es-ES', { hour: '2-digit', minute: '2-digit' })}`;
  if (d.toDateString() === new Date(now.getTime() + 86400000).toDateString()) return `Mañana a las ${d.toLocaleTimeString('es-ES', { hour: '2-digit', minute: '2-digit' })}`;
  return d.toLocaleDateString('es-ES', { weekday: 'long', month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' });
};
onMounted(() => void load());
</script>

<template>
  <div v-if="loading" class="cursos-page cursos-page--loading" role="status"><div class="cursos-page__spinner" /><p>Cargando tus tutorías...</p></div>
  <div v-else class="cursos-page">
    <header class="cursos-page__header">
      <h1 class="cursos-page__title">Mis tutorías</h1>
      <p class="cursos-page__subtitle">Sesiones coordinadas con tus tutores</p>
    </header>
    <div v-if="error" class="cursos-page__alert" role="alert">{{ error }} <button type="button" @click="load">Reintentar</button></div>

    <div v-if="courses.length" class="cursos-page__toolbar">
      <div class="cursos-page__filters">
        <input v-model="searchTerm" type="text" placeholder="Buscar por materia, tutor o tema..." class="cursos-page__search" aria-label="Buscar tutorías" />
        <div class="cursos-page__filter-btns">
          <button type="button" class="cursos-page__filter-btn" :class="{ 'cursos-page__filter-btn--active': filterStatus === 'all' }" :aria-pressed="filterStatus === 'all'" @click="filterStatus = 'all'">Todos ({{ courses.length }})</button>
          <button type="button" class="cursos-page__filter-btn" :class="{ 'cursos-page__filter-btn--active': filterStatus === 'active' }" :aria-pressed="filterStatus === 'active'" @click="filterStatus = 'active'">Activos ({{ courses.filter(c => c.status === 'active').length }})</button>
          <button type="button" class="cursos-page__filter-btn" :class="{ 'cursos-page__filter-btn--active': filterStatus === 'completed' }" :aria-pressed="filterStatus === 'completed'" @click="filterStatus = 'completed'">Completados ({{ courses.filter(c => c.status === 'completed').length }})</button>
        </div>
      </div>
      <div class="cursos-page__stats">
        <div class="cursos-page__stat"><span class="cursos-page__stat-num">{{ courses.filter(c => c.status === 'active').length }}</span><span class="cursos-page__stat-label">Activos</span></div>
        <div class="cursos-page__stat"><span class="cursos-page__stat-num">{{ courses.reduce((a, c) => a + c.completedSessions, 0) }}</span><span class="cursos-page__stat-label">Sesiones completadas</span></div>
        <div class="cursos-page__stat"><span class="cursos-page__stat-num">{{ courses.reduce((a, c) => a + c.upcomingSessions, 0) }}</span><span class="cursos-page__stat-label">Programadas</span></div>
        <div class="cursos-page__stat"><span class="cursos-page__stat-num">{{ avgProgress }}%</span><span class="cursos-page__stat-label">Progreso promedio</span></div>
      </div>
    </div>

    <div v-if="!error && !filtered.length" class="cursos-page__empty">
      <h3>{{ courses.length === 0 ? 'Aún no tienes tutorías confirmadas' : 'No hay resultados con los filtros aplicados' }}</h3>
      <p>{{ courses.length === 0 ? 'Aquí se agrupan tus sesiones confirmadas por tutor y materia.' : 'Prueba con otra búsqueda o quita filtros.' }}</p>
      <RouterLink v-if="!courses.length" class="cursos-page__btn-primary" to="/dashboard/tutores">Ir a Tutores</RouterLink>
    </div>

    <div v-else-if="!error" class="cursos-page__grid">
      <article v-for="c in filtered" :key="c.id" class="cursos-page__card">
        <div class="cursos-page__card-header">
          <h3 class="cursos-page__card-title">{{ c.subject }}</h3>
          <span :class="`cursos-page__card-status cursos-page__card-status--${c.status}`">{{ c.status === 'active' ? 'Activo' : 'Completado' }}</span>
        </div>
        <div class="cursos-page__card-tutor"><span>Tutoría con {{ c.tutorName }}</span></div>
        <div v-if="c.topics.length" class="cursos-page__card-topics">
          <span v-for="(t, i) in c.topics.slice(0, 3)" :key="i" class="cursos-page__card-tag">{{ t }}</span>
          <span v-if="c.topics.length > 3" class="cursos-page__card-tag cursos-page__card-tag--more">+{{ c.topics.length - 3 }}</span>
        </div>
        <div class="cursos-page__card-progress">
          <div class="cursos-page__card-progress-head"><span>{{ c.progress }}%</span><span>{{ c.completedSessions }}/{{ c.totalSessions }} sesiones</span></div>
          <div class="cursos-page__card-progress-bar" role="progressbar" :aria-label="`Progreso de ${c.subject}`" aria-valuemin="0" aria-valuemax="100" :aria-valuenow="c.progress">
            <div class="cursos-page__card-progress-fill" :style="{ width: `${c.progress}%` }" />
          </div>
        </div>
        <dl class="cursos-page__card-details">
          <div class="cursos-page__card-detail"><dt>Total sesiones</dt><dd>{{ c.totalSessions }}</dd></div>
          <div class="cursos-page__card-detail"><dt>Completadas</dt><dd>{{ c.completedSessions }}</dd></div>
          <div class="cursos-page__card-detail"><dt>Programadas</dt><dd>{{ c.upcomingSessions }}</dd></div>
          <div v-if="c.nextAppointment" class="cursos-page__card-detail cursos-page__card-detail--next"><dt>Próxima sesión</dt><dd>{{ formatDate(c.nextAppointment.startsAt) }}</dd></div>
          <div v-else-if="c.lastAppointment" class="cursos-page__card-detail"><dt>Última sesión</dt><dd>{{ formatDate(c.lastAppointment.startsAt) }}</dd></div>
        </dl>
        <div class="cursos-page__card-actions">
          <RouterLink v-if="c.status !== 'active'" class="cursos-page__btn-outline" to="/dashboard/tutores">Solicitar más sesiones</RouterLink>
          <RouterLink v-else class="cursos-page__btn-outline" :to="`/dashboard/mensajes?userId=${encodeURIComponent(c.tutorId ?? '')}`">Enviar mensaje</RouterLink>
        </div>
      </article>
    </div>
  </div>
</template>
