<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { RouterLink } from 'vue-router';
import type { ApiResponse } from '../types/api';
import type { VideoDashboard } from '../types/progress';
import apiClient from '../services/axiosConfig';
import { getApiErrorMessage } from '../services/apiError';
import '../styles/VideoProgress.css';

const loading = ref(true);
const error = ref<string | null>(null);
const dashboard = ref<VideoDashboard>({ subjectStats: [], mostWatched: [], recentProgress: [], recentlyCompleted: [] });

const overall = computed(() => {
  const stats = dashboard.value.subjectStats;
  if (!stats.length) return { totalVideos: 0, completedVideos: 0, totalWatchTime: 0, averageCompletion: 0 };
  const totals = stats.reduce((acc, s) => {
    acc.totalVideos += s.totalVideos || 0;
    acc.completedVideos += s.completedVideos || 0;
    acc.totalWatchTime += s.totalWatchTimeHours || 0;
    return acc;
  }, { totalVideos: 0, completedVideos: 0, totalWatchTime: 0 });
  const weighted = stats.reduce((sum, s) => sum + (s.averageProgress || 0) * (s.totalVideos || 0), 0);
  return { ...totals, averageCompletion: totals.totalVideos > 0 ? Math.round((weighted / totals.totalVideos) * 10) / 10 : 0 };
});

const formatDate = (d?: string | null) => new Date(d || 0).toLocaleDateString('es-ES', { day: 'numeric', month: 'short', year: 'numeric' });
const formatTime = (sec: number) => {
  const h = Math.floor(sec / 3600);
  const m = Math.floor((sec % 3600) / 60);
  return h > 0 ? `${h}h ${m}m` : `${m}m`;
};

const load = async () => {
  loading.value = true;
  error.value = null;
  try {
    const res = await apiClient.get<ApiResponse<VideoDashboard>>('/video-progress/my-dashboard');
    dashboard.value = res.data.data;
  } catch (err) {
    error.value = getApiErrorMessage(err, 'No se pudo cargar el dashboard de progreso de videos.');
  } finally {
    loading.value = false;
  }
};
onMounted(() => void load());
</script>

<template>
  <div class="video-progress-dashboard">
    <div v-if="loading" class="loading-container" role="status"><div class="loading-spinner" /><p>Cargando progreso de videos...</p></div>
    <div v-else-if="error" class="error-container" role="alert"><h3>Error al cargar datos</h3><p>{{ error }}</p><button class="btn btn-primary" @click="load">Reintentar</button></div>
    <template v-else>
      <header class="progress-dashboard-header">
        <div><h2>Mi progreso</h2><p>Seguimiento de tu progreso en videos educativos</p></div>
        <button type="button" class="btn btn-primary" style="margin-left: auto" @click="load">Actualizar</button>
      </header>
      <section class="progress-stats-overview">
        <div class="stat-card"><div class="stat-content"><h3>{{ overall.totalVideos }}</h3><p>Videos vistos</p></div></div>
        <div class="stat-card"><div class="stat-content"><h3>{{ overall.completedVideos }}</h3><p>Videos completados</p></div></div>
        <div class="stat-card"><div class="stat-content"><h3>{{ overall.totalWatchTime.toFixed(1) }}h</h3><p>Tiempo total</p></div></div>
        <div class="stat-card"><div class="stat-content"><h3>{{ overall.averageCompletion }}%</h3><p>Progreso promedio</p></div></div>
      </section>

      <section v-if="!dashboard.subjectStats.length" class="progress-empty-state">
        <h3>¡Comienza a ver videos!</h3>
        <p>Tu progreso aparecerá aquí cuando empieces a ver videos de clases.</p>
        <div class="progress-empty-actions">
          <RouterLink class="btn btn-primary progress-empty-action-btn" to="/dashboard/videos">Ver videos de clases</RouterLink>
          <button type="button" class="btn btn-secondary progress-empty-action-btn" @click="load">Actualizar datos</button>
        </div>
      </section>

      <div v-else class="progress-dashboard-content">
        <div class="progress-dashboard-row">
          <section class="progress-dashboard-section">
            <h3>Videos más vistos</h3>
            <p v-if="!dashboard.mostWatched.length">Aún no has visto ningún video</p>
            <div v-else class="video-list">
              <div v-for="p in dashboard.mostWatched" :key="p._id" class="video-item-small">
                <div class="video-thumbnail-small">
                  <img v-if="p.videoId?.thumbnailUrl" :src="p.videoId.thumbnailUrl" :alt="p.videoTitle" />
                  <div v-else class="thumbnail-placeholder-small">Video</div>
                  <div class="progress-overlay">{{ p.progressPercentage }}%</div>
                </div>
                <div class="video-info-small">
                  <h5>{{ p.videoTitle }}</h5><p class="video-subject">{{ p.videoSubject }}</p>
                  <div class="video-stats-small"><span>{{ formatTime(p.watchTime) }} vistos</span><span v-if="p.isCompleted" class="completed-badge">Completado</span></div>
                </div>
              </div>
            </div>
          </section>
          <section class="progress-dashboard-section">
            <h3>Actividad reciente</h3>
            <p v-if="!dashboard.recentProgress.length">No hay actividad reciente</p>
            <div v-else class="recent-activity">
              <div v-for="p in dashboard.recentProgress.slice(0, 5)" :key="p._id" class="activity-item">
                <div class="activity-icon">{{ p.isCompleted ? 'Completado' : 'En progreso' }}</div>
                <div class="activity-content">
                  <p class="activity-title">{{ p.isCompleted ? 'Completaste' : 'Viste' }} «{{ p.videoTitle }}»</p>
                  <p class="activity-details">{{ p.videoSubject }} · {{ p.progressPercentage }}% · {{ formatDate(p.lastWatchedAt) }}</p>
                </div>
              </div>
            </div>
          </section>
        </div>
        <section v-if="dashboard.recentlyCompleted.length" class="progress-dashboard-section">
          <h3>Completados recientemente</h3>
          <div class="completed-videos">
            <div v-for="p in dashboard.recentlyCompleted" :key="p._id" class="completed-video-card">
              <div class="completed-info"><h5>{{ p.videoTitle }}</h5><p>{{ p.videoSubject }}</p><span class="completion-date">Completado el {{ formatDate(p.completedAt) }}</span></div>
            </div>
          </div>
        </section>
      </div>
    </template>
  </div>
</template>
