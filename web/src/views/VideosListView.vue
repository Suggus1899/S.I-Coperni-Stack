<script setup lang="ts">
import { computed, onMounted, ref, shallowRef } from 'vue';
import type { ApiResponse } from '../types/api';
import type { ClassVideo, VideoProgress } from '../types/progress';
import apiClient from '../services/axiosConfig';
import { useSession } from '../composables/useSession';
import YouTubePlayer from '../components/YouTubePlayer.vue';
import VideoProgressTracker from '../components/VideoProgressTracker.vue';
import '../styles/VideosList.css';

const { user } = useSession();
const videos = ref<ClassVideo[]>([]);
const loading = ref(false);
const error = ref('');
const selected = ref<ClassVideo | null>(null);
const search = ref('');
const subject = ref('');
const likedVideos = ref(new Set<string>());
const progressMap = ref(new Map<string, VideoProgress>());
const completionMessage = ref('');
const ytPlayer = shallowRef<YT.Player | null>(null);
const trackerRef = ref<InstanceType<typeof VideoProgressTracker> | null>(null);

const uniqueSubjects = computed(() => Array.from(new Set(videos.value.map((v) => v.subject))).sort());
const filtered = computed(() =>
  videos.value
    .filter((v) => (!subject.value || v.subject.toLowerCase().includes(subject.value.toLowerCase())) &&
      (!search.value || v.title.toLowerCase().includes(search.value.toLowerCase()) ||
        v.description?.toLowerCase().includes(search.value.toLowerCase()) ||
        v.topic?.toLowerCase().includes(search.value.toLowerCase())))
    .sort((a, b) => new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime()),
);

const formatDuration = (min?: number) => (!min ? '' : min >= 60 ? `${Math.floor(min / 60)}h ${min % 60}m` : `${min}m`);
const getVideoTime = () => ytPlayer.value ? { currentTime: ytPlayer.value.getCurrentTime(), totalDuration: ytPlayer.value.getDuration() } : { currentTime: 0, totalDuration: 0 };

const loadContent = async () => {
  loading.value = true;
  error.value = '';
  try {
    const res = await apiClient.get<ApiResponse<ClassVideo[]>>('/videos');
    videos.value = res.data.data || [];
  } catch {
    videos.value = [];
    error.value = 'No se pudieron cargar las clases. Inténtalo de nuevo.';
  } finally {
    loading.value = false;
  }
};

const selectVideo = async (item: ClassVideo) => {
  completionMessage.value = '';
  selected.value = item;
  try {
    const res = await apiClient.get<ApiResponse<ClassVideo>>(`/videos/${item._id}`);
    if (res.data.data.progress) {
      const next = new Map(progressMap.value);
      next.set(item._id, res.data.data.progress);
      progressMap.value = next;
    }
  } catch {
    // Mantiene la selección si falla el incremento de vistas.
  }
};

const toggleLike = async (id: string) => {
  try {
    await apiClient.post(`/videos/${id}/like`);
    const next = new Set(likedVideos.value);
    if (next.has(id)) next.delete(id); else next.add(id);
    likedVideos.value = next;
    await loadContent();
  } catch {
    // Silencioso en caso de vídeo propio.
  }
};

const onProgressUpdate = (progress: VideoProgress, videoId: string) => {
  const next = new Map(progressMap.value);
  next.set(videoId, progress);
  progressMap.value = next;
};
const onCompleted = (_progress: VideoProgress, videoId: string) => {
  const v = videos.value.find((i) => i._id === videoId);
  completionMessage.value = `Has completado el video «${v?.title || ''}».`;
};
onMounted(() => void loadContent());
</script>

<template>
  <div class="clases-page">
    <header class="clases-page__header">
      <h1 class="clases-page__title">Clases</h1>
      <p class="clases-page__subtitle">Videos educativos de tus tutores</p>
    </header>
    <p v-if="completionMessage" class="clases-page__feedback" role="status">{{ completionMessage }}</p>
    <p v-if="error" class="clases-page__error" role="alert">{{ error }} <button type="button" @click="loadContent">Reintentar</button></p>

    <div class="clases-page__toolbar">
      <div class="clases-page__filters">
        <input v-model="search" type="text" placeholder="Buscar por título, tema..." class="clases-page__search" aria-label="Buscar videos" />
        <select v-model="subject" class="clases-page__select" aria-label="Filtrar por materia">
          <option value="">Todas las materias</option>
          <option v-for="s in uniqueSubjects" :key="s" :value="s">{{ s }}</option>
        </select>
      </div>
      <div class="clases-page__stats">
        <div class="clases-page__stat"><span class="clases-page__stat-num">{{ filtered.length }}</span><span class="clases-page__stat-label">Videos</span></div>
        <div class="clases-page__stat"><span class="clases-page__stat-num">{{ uniqueSubjects.length }}</span><span class="clases-page__stat-label">Materias</span></div>
      </div>
    </div>

    <div class="clases-page__main">
      <aside class="clases-page__sidebar">
        <div v-if="loading" class="clases-page__loading" role="status"><div class="clases-page__spinner" /><p>Cargando clases...</p></div>
        <div v-else-if="!error && !filtered.length" class="clases-page__empty">
          <h3>No hay videos</h3><p>{{ videos.length === 0 ? 'Los tutores aún no han subido videos.' : 'Prueba con otra búsqueda o quita filtros.' }}</p>
        </div>
        <ul v-else-if="!error" class="clases-page__list" role="list">
          <li v-for="item in filtered" :key="item._id">
            <button type="button" class="clases-page__card" :class="{ 'clases-page__card--active': selected?._id === item._id }" @click="selectVideo(item)">
              <div class="clases-page__card-thumb">
                <img v-if="item.thumbnailUrl" :src="item.thumbnailUrl" alt="" />
                <span v-else class="clases-page__card-placeholder">Video</span>
                <span v-if="item.duration" class="clases-page__card-duration">{{ formatDuration(item.duration) }}</span>
              </div>
              <div class="clases-page__card-body">
                <h4 class="clases-page__card-title">{{ item.title }}</h4>
                <span class="clases-page__card-subject">{{ item.subject }}</span>
                <span v-if="item.topic" class="clases-page__card-topic">{{ item.topic }}</span>
                <div class="clases-page__card-meta">
                  <span>{{ item.views || 0 }} vistas</span>
                  <span>{{ item.likes || 0 }} me gusta</span>
                  <span v-if="progressMap.has(item._id)" class="clases-page__card-progress">{{ progressMap.get(item._id)?.progressPercentage }}%</span>
                  <span v-if="progressMap.get(item._id)?.isCompleted" class="clases-page__card-done">Completado</span>
                </div>
              </div>
            </button>
          </li>
        </ul>
      </aside>

      <section class="clases-page__player" aria-label="Reproductor">
        <div v-if="selected && user" class="clases-page__player-inner">
          <div class="clases-page__player-header">
            <h2 class="clases-page__player-title">{{ selected.title }}</h2>
            <button type="button" class="clases-page__btn-like" :class="{ 'clases-page__btn-like--active': likedVideos.has(selected._id) }" :aria-pressed="likedVideos.has(selected._id)" @click="toggleLike(selected._id)">
              Me gusta · {{ selected.likes || 0 }}
            </button>
          </div>
          <div class="clases-page__player-content">
            <div class="clases-page__video-wrap">
              <VideoProgressTracker
                :key="selected._id"
                ref="trackerRef"
                :video-id="selected._id"
                :user-id="user._id"
                :get-video-time="getVideoTime"
                @resume="(pos) => ytPlayer?.seekTo(pos, true)"
                @progress-update="onProgressUpdate"
                @video-completed="onCompleted"
              />
              <div class="clases-page__video-box">
                <YouTubePlayer
                  v-if="selected.youtubeId"
                  :video-id="selected.youtubeId"
                  :title="selected.title"
                  @player-change="(p) => (ytPlayer = p)"
                  @play="() => trackerRef?.handleVideoPlay()"
                  @pause="() => trackerRef?.handleVideoPause()"
                  @ended="() => trackerRef?.handleVideoEnded()"
                />
                <p v-else class="clases-page__video-missing">Este video no tiene un enlace de YouTube válido.</p>
              </div>
            </div>
            <div class="clases-page__details">
              <div class="clases-page__badges">
                <span class="clases-page__badge">{{ selected.subject }}</span>
                <span v-if="selected.topic" class="clases-page__badge clases-page__badge--secondary">{{ selected.topic }}</span>
                <span v-if="selected.duration" class="clases-page__badge">{{ formatDuration(selected.duration) }}</span>
                <span class="clases-page__badge clases-page__badge--muted">{{ selected.views || 0 }} vistas</span>
              </div>
              <div v-if="selected.description" class="clases-page__description"><h4>Descripción</h4><p>{{ selected.description }}</p></div>
            </div>
          </div>
        </div>
        <div v-else class="clases-page__placeholder">
          <h3>Elige una clase</h3>
          <p>Selecciona un video de la lista para comenzar a reproducirlo</p>
        </div>
      </section>
    </div>
  </div>
</template>
