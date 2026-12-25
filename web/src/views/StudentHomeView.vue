<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { RouterLink } from 'vue-router';
import type { ApiResponse } from '../types/api';
import type { Appointment } from '../types/appointments';
import apiClient from '../services/axiosConfig';
import { getAppointmentTutor } from '../services/appointments';
import { useSession } from '../composables/useSession';
import '../styles/StudentHome.css';

const quickLinks = [
  { icon: '◫', title: 'Mis tutorías', description: 'Consulta tus sesiones y próximas clases', link: '/dashboard/cursos' },
  { icon: '▷', title: 'Mi aprendizaje', description: 'Continúa con las clases en video', link: '/dashboard/videos' },
  { icon: '⌕', title: 'Encontrar tutor', description: 'Busca apoyo en la materia que necesitas', link: '/dashboard/tutores' },
  { icon: '✎', title: 'Mis notas', description: 'Revisa tus apuntes de estudio', link: '/dashboard/notas' },
];

const { user } = useSession();
const appointments = ref<Appointment[]>([]);
const loading = ref(true);
const error = ref('');

const firstName = computed(() => user.value?.personalInfo?.firstName?.trim() || 'estudiante');
const today = new Intl.DateTimeFormat('es-ES', { weekday: 'long', day: 'numeric', month: 'long' }).format(new Date());
const nextAppointment = computed(() =>
  appointments.value
    .filter((a) => a.status === 'confirmed' && new Date(a.startsAt) > new Date())
    .sort((a, b) => new Date(a.startsAt).getTime() - new Date(b.startsAt).getTime())[0] ?? null,
);
const tutor = computed(() => (nextAppointment.value ? getAppointmentTutor(nextAppointment.value) : null));

const loadAppointments = async () => {
  loading.value = true;
  error.value = '';
  try {
    const res = await apiClient.get<ApiResponse<Appointment[]>>('/appointments');
    appointments.value = res.data.data ?? [];
  } catch {
    error.value = 'No se pudieron cargar tus próximas tutorías. Inténtalo de nuevo.';
  } finally {
    loading.value = false;
  }
};
onMounted(() => void loadAppointments());
</script>

<template>
  <div class="student-home">
    <header class="student-home__header">
      <div>
        <p class="student-home__date">{{ today }}</p>
        <h1 class="student-home__title">Un paso más, {{ firstName }}.</h1>
        <p class="student-home__subtitle">Tu próxima sesión y tus herramientas de aprendizaje.</p>
      </div>
      <RouterLink class="student-home__cta" to="/dashboard/tutores">＋ Encontrar tutor</RouterLink>
    </header>

    <section class="student-home__appointment" aria-label="Próxima tutoría">
      <p v-if="loading" role="status" class="student-home__loading">Cargando tus próximas tutorías…</p>
      <div v-else-if="error" class="student-home__error" role="alert">
        <p>{{ error }}</p><button type="button" @click="loadAppointments">Reintentar</button>
      </div>
      <template v-else-if="nextAppointment && tutor">
        <div class="student-home__appointment-date">
          <span>{{ new Date(nextAppointment.startsAt).toLocaleDateString('es-ES', { weekday: 'short' }) }}</span>
          <strong>{{ new Date(nextAppointment.startsAt).getDate() }}</strong>
          <small>{{ new Date(nextAppointment.startsAt).toLocaleDateString('es-ES', { month: 'long' }) }}</small>
        </div>
        <div class="student-home__appointment-copy">
          <p class="student-home__eyebrow">Tu próxima tutoría</p>
          <h2>{{ nextAppointment.courseId?.title || 'Sesión de tutoría' }}</h2>
          <p>{{ tutor.name }} · {{ new Date(nextAppointment.startsAt).toLocaleTimeString('es-ES', { hour: '2-digit', minute: '2-digit' }) }} · {{ nextAppointment.durationMinutes }} min</p>
        </div>
        <RouterLink class="student-home__appointment-link" to="/dashboard/cursos">Ver tutorías <span aria-hidden="true">→</span></RouterLink>
      </template>
      <div v-else class="student-home__appointment-empty">
        <div>
          <p class="student-home__eyebrow">Tu próxima tutoría</p>
          <h2>Aún no tienes una sesión programada</h2>
          <p>Encuentra un tutor para organizar tu próxima sesión de estudio.</p>
        </div>
        <RouterLink class="student-home__appointment-link" to="/dashboard/tutores">Explorar tutores <span aria-hidden="true">→</span></RouterLink>
      </div>
    </section>

    <section class="student-home__quick-links" aria-labelledby="student-tools-title">
      <div class="student-home__section-heading">
        <div><p class="student-home__eyebrow">Tu espacio de estudio</p><h2 id="student-tools-title">¿Qué quieres hacer hoy?</h2></div>
      </div>
      <div class="student-home__grid">
        <RouterLink v-for="l in quickLinks" :key="l.link" :to="l.link" class="student-home__card">
          <span class="student-home__card-icon" aria-hidden="true">{{ l.icon }}</span>
          <span class="student-home__card-title">{{ l.title }}</span>
          <span class="student-home__card-description">{{ l.description }}</span>
          <span class="student-home__card-arrow" aria-hidden="true">→</span>
        </RouterLink>
      </div>
    </section>
  </div>
</template>
