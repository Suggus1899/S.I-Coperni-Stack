import axios from 'axios';
import { ref } from 'vue';
import type { ApiResponse } from '../types/api';
import type { User } from '../types/auth';
import apiClient from '../services/axiosConfig';
import {
  clearPendingVideoProgress,
  syncPendingVideoProgress,
  VIDEO_PROGRESS_SYNC_EVENT,
  type VideoProgressSyncResult,
} from '../services/videoProgressQueue';

export type SessionStatus = 'idle' | 'checking' | 'authenticated' | 'anonymous' | 'error';

const user = ref<User | null>(null);
const status = ref<SessionStatus>('idle');
const progressNotice = ref('');
let retryTimer: number | undefined;
let listenersAttached = false;

export function formatProgressNotice(result: VideoProgressSyncResult): string {
  if (result.storageError) return 'No se pudo leer la cola local de progreso.';
  if (result.expiredCount > 0) {
    return `${result.expiredCount} intervalo(s) de reproducción no se pudo/pudieron recuperar porque venció el plazo de 24 horas.`;
  }
  if (result.failedCount > 0) return 'Un envío de progreso no se pudo sincronizar y se descartó.';
  if (result.hasPending) return 'Progreso guardado en este dispositivo; pendiente de sincronizar.';
  return '';
}

function handleSyncResult(result: VideoProgressSyncResult) {
  progressNotice.value = formatProgressNotice(result);
  if (retryTimer !== undefined) window.clearTimeout(retryTimer);
  if (result.hasPending && navigator.onLine) {
    retryTimer = window.setTimeout(() => void syncVideoQueue(), 30000);
  }
}

async function syncVideoQueue() {
  if (!user.value) return;
  handleSyncResult(await syncPendingVideoProgress(user.value._id));
}

function attachListeners() {
  if (listenersAttached || typeof window === 'undefined') return;
  listenersAttached = true;
  window.addEventListener('online', () => void syncVideoQueue());
  window.addEventListener(VIDEO_PROGRESS_SYNC_EVENT, (event: Event) => {
    const detail = (event as CustomEvent<{ userId: string; result: VideoProgressSyncResult }>).detail;
    if (user.value && detail.userId === user.value._id) handleSyncResult(detail.result);
  });
}

export async function checkSession(force = false): Promise<SessionStatus> {
  attachListeners();
  if (!force && status.value === 'authenticated' && user.value) return status.value;
  status.value = 'checking';
  try {
    const res = await apiClient.get<ApiResponse<User>>('/auth/profile');
    user.value = res.data.data;
    status.value = 'authenticated';
    void syncVideoQueue();
    return status.value;
  } catch (err) {
    user.value = null;
    status.value = axios.isAxiosError(err) && err.response?.status === 401 ? 'anonymous' : 'error';
    return status.value;
  }
}

export function setSessionUser(next: User | null) {
  user.value = next;
  status.value = next ? 'authenticated' : 'anonymous';
}

export async function signOutSession() {
  const currentId = user.value?._id;
  try {
    await apiClient.post('/auth/signout');
  } catch {
    // Igual limpiamos la sesión local si el servidor ya la invalidó.
  }
  if (currentId) {
    try {
      clearPendingVideoProgress(currentId);
    } catch {
      // No bloquear el cierre de sesión si localStorage no está disponible.
    }
  }
  if (retryTimer !== undefined) window.clearTimeout(retryTimer);
  progressNotice.value = '';
  user.value = null;
  status.value = 'anonymous';
}

export function useSession() {
  return { user, status, progressNotice, checkSession, setSessionUser, signOutSession };
}
