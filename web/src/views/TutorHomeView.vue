<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { RouterLink } from 'vue-router';
import type { ApiResponse } from '../types/api';
import type { Appointment } from '../types/appointments';
import apiClient from '../services/axiosConfig';

const loading = ref(true);
const error = ref<string | null>(null);
const stats = ref({ todayClasses: 0, upcomingClasses: 0, totalStudents: 0 });
const upcomingClasses = ref<{ id: string; subject: string; student: string; time: string; date: string; scheduledDate: string }[]>([]);
const recentActivities = ref<{ id: string; message: string; time: string }[]>([]);

const timeAgo = (dateString: string) => {
  const hours = Math.floor((Date.now() - new Date(dateString).getTime()) / 3600000);
  if (hours < 1) return 'Hace menos de 1 hora';
  if (hours < 24) return `Hace ${hours} hora${hours > 1 ? 's' : ''}`;
  const days = Math.floor(hours / 24);
  return `Hace ${days} día${days > 1 ? 's' : ''}`;
};

const load = async () => {
  loading.value = true;
  error.value = null;
  try {
    const res = await apiClient.get<ApiResponse<Appointment[]>>('/appointments');
    const appts = res.data.data || [];
    const confirmed = appts.filter((a) => a.status === 'confirmed');
    const today = new Date().toLocaleDateString('sv-SE');
    const tomorrow = new Date();
    tomorrow.setDate(tomorrow.getDate() + 1);
    const uniqueStudents = new Set(confirmed.map((a) => a.studentId?._id).filter(Boolean));
    const future = confirmed.filter((a) => new Date(a.startsAt) > new Date()).sort((a, b) => new Date(a.startsAt).getTime() - new Date(b.startsAt).getTime());

    stats.value = {
      todayClasses: confirmed.filter((a) => new Date(a.startsAt).toLocaleDateString('sv-SE') === today).length,
      upcomingClasses: future.length,
      totalStudents: uniqueStudents.size,
    };
    upcomingClasses.value = future.slice(0, 3).map((a) => {
      const d = new Date(a.startsAt);
      const label = d.toDateString() === new Date().toDateString() ? 'Hoy' : d.toDateString() === tomorrow.toDateString() ? 'Mañana' : d.toLocaleDateString('es-ES');
      const name = a.studentId?.personalInfo ? `${a.studentId.personalInfo.firstName || ''} ${a.studentId.personalInfo.lastName || ''}`.trim() : a.studentId?.email || 'Estudiante';
      return { id: a._id, subject: a.courseId?.title || 'Sin curso', student: name, time: d.toLocaleTimeString('es-ES', { hour: '2-digit', minute: '2-digit' }), date: label, scheduledDate: a.startsAt };
    });
    recentActivities.value = appts
      .filter((a) => a.status === 'completed')
      .sort((a, b) => new Date(b.startsAt).getTime() - new Date(a.startsAt).getTime())
      .slice(0, 3)
      .map((a) => {
        const name = a.studentId?.personalInfo ? `${a.studentId.personalInfo.firstName || ''} ${a.studentId.personalInfo.lastName || ''}`.trim() : a.studentId?.email || 'Estudiante';
        return { id: a._id, message: `Tutoría de ${a.courseId?.title || 'Sin curso'} completada con ${name}`, time: timeAgo(a.startsAt) };
      });
  } catch {
    error.value = 'Error al cargar los datos del dashboard';
  } finally {
    loading.value = false;
  }
};
onMounted(() => void load());
</script>

<template>
  <div v-if="loading" class="tutor-home__state" role="status">Cargando tu espacio...</div>
  <div v-else-if="error" class="tutor-home__state" role="alert">{{ error }} <button type="button" @click="load">Reintentar</button></div>
  <div v-else class="tutor-home">
    <header class="tutor-home__header"><h1>Inicio</h1><p>Un resumen de tus sesiones y actividad reciente.</p></header>
    <section class="tutor-home__stats" aria-label="Resumen de actividad">
      <article class="tutor-home__stat"><span class="tutor-home__stat-value">{{ stats.todayClasses }}</span><span class="tutor-home__stat-label">Clases hoy</span></article>
      <article class="tutor-home__stat"><span class="tutor-home__stat-value">{{ stats.upcomingClasses }}</span><span class="tutor-home__stat-label">Próximas clases</span></article>
      <article class="tutor-home__stat"><span class="tutor-home__stat-value">{{ stats.totalStudents }}</span><span class="tutor-home__stat-label">Estudiantes</span></article>
    </section>
    <div class="tutor-home__grid">
      <section class="tutor-home__panel">
        <div class="tutor-home__panel-header">
          <div><h2>Próximas clases</h2><p>Las siguientes sesiones confirmadas.</p></div>
          <RouterLink to="/dashboard/agenda">Ver agenda</RouterLink>
        </div>
        <ul v-if="upcomingClasses.length" class="tutor-home__list">
          <li v-for="c in upcomingClasses" :key="c.id" class="tutor-home__session">
            <time :datetime="c.scheduledDate"><strong>{{ c.date }}</strong><span>{{ c.time }}</span></time>
            <div><h3>{{ c.subject }}</h3><p>{{ c.student }}</p></div>
          </li>
        </ul>
        <p v-else class="tutor-home__empty">No hay clases programadas próximamente.</p>
      </section>
      <section class="tutor-home__panel">
        <div class="tutor-home__panel-header"><div><h2>Actividad reciente</h2><p>Sesiones completadas más recientes.</p></div></div>
        <ul v-if="recentActivities.length" class="tutor-home__list">
          <li v-for="a in recentActivities" :key="a.id" class="tutor-home__activity"><p>{{ a.message }}</p><time>{{ a.time }}</time></li>
        </ul>
        <p v-else class="tutor-home__empty">Aún no hay sesiones completadas recientes.</p>
      </section>
    </div>
  </div>
</template>
