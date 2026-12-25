<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue';
import type { ApiResponse } from '../types/api';
import type { VideoProgress } from '../types/progress';
import apiClient from '../services/axiosConfig';
import { formatProgressNotice } from '../composables/useSession';
import {
  enqueueVideoProgress,
  syncPendingVideoProgress,
  VIDEO_PROGRESS_CLEAR_EVENT,
  VIDEO_PROGRESS_SYNC_EVENT,
  type VideoProgressSyncResult,
} from '../services/videoProgressQueue';
import '../styles/VideoProgress.css';

const props = withDefaults(defineProps<{
  videoId: string;
  userId: string;
  getVideoTime: () => { currentTime: number; totalDuration: number };
  showProgress?: boolean;
  showCompletionBadge?: boolean;
}>(), { showProgress: true, showCompletionBadge: true });

const emit = defineEmits<{
  progressUpdate: [progress: VideoProgress, videoId: string];
  videoCompleted: [progress: VideoProgress, videoId: string];
  resume: [position: number];
}>();

const progress = ref<VideoProgress>({ progressPercentage: 0, isCompleted: false, watchTime: 0, status: 'not_started' });
const sessionActive = ref(false);
const syncMessage = ref('');

let playing = false;
let mounted = false;
let generation = 0;
let updateInterval: ReturnType<typeof setInterval> | null = null;
let lastUpdateTime: number | null = null;
let pendingSeconds = 0;
let startQueue: Promise<void> = Promise.resolve();
let resumeApplied = false;
let resumePosition: number | null = null;

const formatTime = (seconds: number) => {
  const h = Math.floor(seconds / 3600);
  const m = Math.floor((seconds % 3600) / 60);
  const s = seconds % 60;
  if (h > 0) return `${h}h ${m}m ${s}s`;
  if (m > 0) return `${m}m ${s}s`;
  return `${s}s`;
};

const loadVideoProgress = async () => {
  try {
    const res = await apiClient.get<ApiResponse<VideoProgress>>(`/video-progress/videos/${props.videoId}/progress`);
    if (mounted) progress.value = res.data.data;
  } catch {
    // No bloquear reproducción si falla la lectura inicial.
  }
};

const updateProgress = (isFinal = false) => {
  if (lastUpdateTime === null) return;
  const now = Date.now();
  const elapsed = Math.max(0, Math.floor((now - lastUpdateTime) / 1000));
  lastUpdateTime += elapsed * 1000;
  pendingSeconds += elapsed;
  const { currentTime, totalDuration } = props.getVideoTime();
  if (!pendingSeconds && !isFinal) return;

  try {
    enqueueVideoProgress(props.userId, props.videoId, {
      currentTime,
      watchedSeconds: pendingSeconds,
      totalDuration: totalDuration || undefined,
    });
    pendingSeconds = 0;
    void syncPendingVideoProgress(props.userId);
  } catch {
    if (mounted) syncMessage.value = 'No se pudo guardar el progreso en este dispositivo.';
  }
};

const startSession = async (gen: number) => {
  if (!playing || !mounted || gen !== generation) return;
  lastUpdateTime ??= Date.now();
  try {
    const res = await apiClient.post<ApiResponse<{ lastPosition: number }>>(`/video-progress/videos/${props.videoId}/start`, {}, { timeout: 10000 });
    if (!resumeApplied && resumePosition === null) resumePosition = res.data.data.lastPosition;
  } catch {
    if (mounted) syncMessage.value = 'No se pudo recuperar la posición anterior. El progreso nuevo se guardará en este dispositivo.';
  }
  if (!playing || !mounted || gen !== generation) return;
  if (!resumeApplied && resumePosition !== null) {
    resumeApplied = true;
    if (resumePosition > 0) emit('resume', resumePosition);
  }
  updateInterval = setInterval(() => updateProgress(), 5000);
  sessionActive.value = true;
};

const endSession = () => {
  if (updateInterval) clearInterval(updateInterval);
  updateInterval = null;
  if (lastUpdateTime !== null) updateProgress(true);
  lastUpdateTime = null;
  sessionActive.value = false;
};

const handleVideoPlay = () => {
  if (playing) return;
  playing = true;
  lastUpdateTime = Date.now();
  const gen = ++generation;
  startQueue = startQueue.then(() => startSession(gen));
};
const handleVideoPause = () => { playing = false; generation++; endSession(); };
const handleVideoEnded = () => handleVideoPause();

const onProgressSync = (event: Event) => {
  const { userId, result } = (event as CustomEvent<{ userId: string; result: VideoProgressSyncResult }>).detail;
  if (userId !== props.userId) return;
  const latest = result.confirmed.filter((entry) => entry.videoId === props.videoId).at(-1);
  if (latest) {
    const wasCompleted = progress.value.isCompleted;
    progress.value = latest.progress;
    emit('progressUpdate', latest.progress, props.videoId);
    if (latest.progress.isCompleted && !wasCompleted) emit('videoCompleted', latest.progress, props.videoId);
  }
  syncMessage.value = formatProgressNotice(result);
};

const onProgressClear = (event: Event) => {
  if ((event as CustomEvent<{ userId: string }>).detail.userId !== props.userId) return;
  playing = false;
  generation++;
  if (updateInterval) clearInterval(updateInterval);
  updateInterval = null;
  lastUpdateTime = null;
  pendingSeconds = 0;
};

const onPageHide = () => handleVideoPause();
const onVisibilityChange = () => { if (document.visibilityState === 'hidden') updateProgress(true); };

onMounted(() => {
  mounted = true;
  window.addEventListener(VIDEO_PROGRESS_SYNC_EVENT, onProgressSync);
  window.addEventListener(VIDEO_PROGRESS_CLEAR_EVENT, onProgressClear);
  window.addEventListener('pagehide', onPageHide);
  document.addEventListener('visibilitychange', onVisibilityChange);
  void loadVideoProgress();
});

onBeforeUnmount(() => {
  playing = false;
  generation++;
  endSession();
  mounted = false;
  window.removeEventListener(VIDEO_PROGRESS_SYNC_EVENT, onProgressSync);
  window.removeEventListener(VIDEO_PROGRESS_CLEAR_EVENT, onProgressClear);
  window.removeEventListener('pagehide', onPageHide);
  document.removeEventListener('visibilitychange', onVisibilityChange);
});

defineExpose({ handleVideoPlay, handleVideoPause, handleVideoEnded });
</script>

<template>
  <div v-if="showProgress" class="video-progress-tracker">
    <p v-if="syncMessage" role="status">{{ syncMessage }}</p>
    <div class="progress-info">
      <div class="progress-bar-container">
        <div class="progress-bar"><div class="progress-fill" :style="{ width: `${progress.progressPercentage}%` }" /></div>
        <span class="progress-text">{{ progress.progressPercentage }}% completado</span>
      </div>
      <div v-if="progress.watchTime > 0" class="watch-time">
        <span>Tiempo visto: {{ formatTime(progress.watchTime) }}</span>
      </div>
    </div>
    <div v-if="showCompletionBadge && progress.isCompleted" class="completion-badge">
      <span class="badge-text">Video Completado</span>
    </div>
    <div v-if="sessionActive" class="session-indicator">
      <span class="session-dot"></span>
      <span>Registrando progreso...</span>
    </div>
  </div>
</template>
