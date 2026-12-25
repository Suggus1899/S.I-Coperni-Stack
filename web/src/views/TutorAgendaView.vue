<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { RouterLink } from 'vue-router';
import type { ApiResponse } from '../types/api';
import type { Appointment } from '../types/appointments';
import type { UserSummary } from '../types/auth';
import apiClient from '../services/axiosConfig';
import '../styles/TutorAgenda.css';

const toLocalDateInputValue = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;

const appointments = ref<Appointment[]>([]);
const pending = ref<Appointment[]>([]);
const loading = ref(true);
const error = ref('');
const selectedDate = ref(toLocalDateInputValue(new Date()));

const load = async () => {
  loading.value = true;
  error.value = '';
  try {
    const res = await apiClient.get<ApiResponse<Appointment[]>>('/appointments');
    const all = res.data.data || [];
    pending.value = all.filter((a) => a.status === 'pending');
    appointments.value = all.filter((a) => a.status === 'confirmed');
  } catch {
    error.value = 'No se pudieron cargar las citas';
  } finally {
    loading.value = false;
  }
};

const todayAppointments = computed(() =>
  appointments.value
    .filter((a) => toLocalDateInputValue(new Date(a.startsAt)) === selectedDate.value)
    .sort((a, b) => new Date(a.startsAt).getTime() - new Date(b.startsAt).getTime()),
);
const studentName = (s: UserSummary | null) => (s?.personalInfo ? `${s.personalInfo.firstName || ''} ${s.personalInfo.lastName || ''}`.trim() : '') || s?.email || 'Estudiante';
const formatTime = (d: string) => new Date(d).toLocaleTimeString('es-ES', { hour: '2-digit', minute: '2-digit' });
const formatDate = (d: string) => {
  if (/^\d{4}-\d{2}-\d{2}$/.test(d)) {
    const [y, m, day] = d.split('-').map(Number);
    return new Date(y, m - 1, day).toLocaleDateString('es-ES', { weekday: 'long', year: 'numeric', month: 'long', day: 'numeric' });
  }
  return new Date(d).toLocaleDateString('es-ES', { weekday: 'long', year: 'numeric', month: 'long', day: 'numeric' });
};
onMounted(() => void load());
</script>

<template>
  <div v-if="loading" class="agenda-page agenda-page--loading" role="status"><div class="agenda-page__spinner" /><p>Cargando agenda...</p></div>
  <div v-else class="agenda-page">
    <header class="agenda-page__header">
      <h1 class="agenda-page__title">Agenda de Clases</h1>
      <p class="agenda-page__subtitle">Gestiona tus clases y asesorías programadas</p>
    </header>
    <div v-if="error" class="agenda-page__alert" role="alert">{{ error }} <button type="button" @click="load">Reintentar</button></div>

    <section v-if="!error && pending.length" class="agenda-page__schedule" aria-labelledby="pending-title">
      <h2 id="pending-title">Solicitudes pendientes ({{ pending.length }})</h2>
      <ul class="agenda-page__list">
        <li v-for="a in pending" :key="a._id" class="agenda-page__item">
          <div class="agenda-page__item-body"><h3>{{ a.courseId?.title || 'Tutoría' }}</h3><p>{{ studentName(a.studentId) }} · {{ formatDate(a.startsAt) }} · {{ formatTime(a.startsAt) }}</p></div>
        </li>
      </ul>
      <RouterLink class="btn btn-primary" to="/dashboard/notificaciones">Gestionar solicitudes</RouterLink>
    </section>

    <div class="agenda-page__toolbar">
      <label class="agenda-page__date-wrap"><span class="agenda-page__date-label">Fecha</span><input v-model="selectedDate" type="date" class="agenda-page__date-input" aria-label="Seleccionar fecha" /></label>
      <div class="agenda-page__stats">
        <div class="agenda-page__stat"><span class="agenda-page__stat-num">{{ appointments.length }}</span><span class="agenda-page__stat-label">Total citas</span></div>
        <div class="agenda-page__stat"><span class="agenda-page__stat-num">{{ todayAppointments.length }}</span><span class="agenda-page__stat-label">Este día</span></div>
      </div>
    </div>

    <section v-if="!error" class="agenda-page__schedule">
      <h2 class="agenda-page__schedule-title">Citas del {{ formatDate(selectedDate) }}</h2>
      <ul v-if="todayAppointments.length" class="agenda-page__list" role="list">
        <li v-for="a in todayAppointments" :key="a._id" class="agenda-page__item">
          <div class="agenda-page__item-time"><span class="agenda-page__item-hour">{{ formatTime(a.startsAt) }}</span><span class="agenda-page__item-duration">{{ a.durationMinutes || 60 }} min</span></div>
          <div class="agenda-page__item-body">
            <h4 class="agenda-page__item-subject">{{ a.courseId?.title || 'Sin curso' }}</h4>
            <p v-if="a.topic" class="agenda-page__item-topic">Tema: {{ a.topic }}</p>
            <p class="agenda-page__item-student">{{ studentName(a.studentId) }}</p>
            <div class="agenda-page__item-badges"><span class="agenda-page__item-status agenda-page__item-status--confirmed">Confirmada</span></div>
          </div>
        </li>
      </ul>
      <div v-else class="agenda-page__empty">
        <h3>No hay citas para esta fecha</h3>
        <p>Las citas aparecerán aquí cuando aceptes solicitudes de asesoría de los estudiantes.</p>
      </div>
    </section>
  </div>
</template>
