<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { RouterLink } from 'vue-router';
import type { ApiResponse } from '../types/api';
import type { UserSummary } from '../types/auth';
import apiClient from '../services/axiosConfig';
import { getStudentStatus } from '../services/appointments';
import '../styles/TutorStudents.css';

interface StudentView extends UserSummary {
  stats?: { totalAppointments: number; completedAppointments: number; lastAppointmentDate: string | null; subjects: string[] };
}

const students = ref<StudentView[]>([]);
const loading = ref(true);
const error = ref<string | null>(null);

const activeCount = computed(() => students.value.filter((s) => getStudentStatus(s) === 'active').length);
const totalCitas = computed(() => students.value.reduce((acc, s) => acc + (s.stats?.totalAppointments || 0), 0));

const formatLastActivity = (d?: string | null) => {
  if (!d) return 'Sin actividad';
  const hours = (Date.now() - new Date(d).getTime()) / 3600000;
  if (hours < 1) return 'Hace unos minutos';
  if (hours < 24) return `Hace ${Math.floor(hours)} horas`;
  if (hours < 168) return `Hace ${Math.floor(hours / 24)} días`;
  return new Date(d).toLocaleDateString('es-ES');
};

const load = async () => {
  loading.value = true;
  error.value = null;
  try {
    const res = await apiClient.get<ApiResponse<StudentView[]>>('/appointments/my-students');
    students.value = res.data.data || [];
  } catch {
    error.value = 'Error al cargar los estudiantes';
  } finally {
    loading.value = false;
  }
};
onMounted(() => void load());
</script>

<template>
  <div class="estudiantes-page">
    <header class="estudiantes-page__header">
      <h1 class="estudiantes-page__title">Mis Estudiantes</h1>
      <p class="estudiantes-page__subtitle">Estudiantes con citas confirmadas o completadas</p>
    </header>
    <div v-if="error" class="estudiantes-page__alert" role="alert">{{ error }} <button type="button" @click="load">Reintentar</button></div>
    <div v-if="loading" class="estudiantes-page estudiantes-page--loading" role="status"><div class="estudiantes-page__spinner" /><p>Cargando estudiantes...</p></div>
    <template v-else>
      <div v-if="students.length" class="estudiantes-page__stats">
        <div class="estudiantes-page__stat-card"><span class="estudiantes-page__stat-num">{{ students.length }}</span><span class="estudiantes-page__stat-label">Total estudiantes</span></div>
        <div class="estudiantes-page__stat-card"><span class="estudiantes-page__stat-num estudiantes-page__stat-num--active">{{ activeCount }}</span><span class="estudiantes-page__stat-label">Activos</span></div>
        <div class="estudiantes-page__stat-card"><span class="estudiantes-page__stat-num estudiantes-page__stat-num--citas">{{ totalCitas }}</span><span class="estudiantes-page__stat-label">Total citas</span></div>
      </div>
      <div v-if="students.length" class="estudiantes-page__grid">
        <article v-for="s in students" :key="s._id" class="estudiantes-page__card">
          <div class="estudiantes-page__card-header">
            <div class="estudiantes-page__card-info">
              <h3 class="estudiantes-page__card-name">{{ `${s.personalInfo?.firstName || ''} ${s.personalInfo?.lastName || ''}`.trim() || 'Sin nombre' }}</h3>
              <p class="estudiantes-page__card-email">{{ s.studentProfile?.career || s.studentProfile?.studentId || '' }}</p>
            </div>
            <span :class="`estudiantes-page__card-status estudiantes-page__card-status--${getStudentStatus(s)}`">
              {{ getStudentStatus(s) === 'active' ? 'Activo' : 'Inactivo' }}
            </span>
          </div>
          <div class="estudiantes-page__card-body">
            <div class="estudiantes-page__card-metrics">
              <div class="estudiantes-page__card-metric"><span class="estudiantes-page__card-metric-value">{{ s.stats?.totalAppointments || 0 }}</span><span class="estudiantes-page__card-metric-label">Citas totales</span></div>
              <div class="estudiantes-page__card-metric"><span class="estudiantes-page__card-metric-value estudiantes-page__card-metric-value--text">{{ formatLastActivity(s.stats?.lastAppointmentDate) }}</span><span class="estudiantes-page__card-metric-label">Última actividad</span></div>
            </div>
            <div class="estudiantes-page__card-actions">
              <RouterLink class="estudiantes-page__btn-outline" :to="`/dashboard/mensajes?userId=${encodeURIComponent(s._id)}`">Enviar mensaje</RouterLink>
            </div>
          </div>
        </article>
      </div>
      <div v-else-if="!error" class="estudiantes-page__empty">
        <h3>No tienes estudiantes aún</h3>
        <p>Cuando aceptes solicitudes de asesoría, los estudiantes aparecerán aquí.</p>
      </div>
    </template>
  </div>
</template>
