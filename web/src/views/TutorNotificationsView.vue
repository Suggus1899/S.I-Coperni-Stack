<script setup lang="ts">
import { ref } from 'vue';
import { RouterLink } from 'vue-router';
import type { ApiResponse, Pagination } from '../types/api';
import type { Notification } from '../types/communication';
import apiClient from '../services/axiosConfig';
import { getApiErrorMessage } from '../services/apiError';
import { usePolling } from '../composables/usePolling';
import '../styles/TutorNotifications.css';

const notifications = ref<Notification[]>([]);
const loading = ref(true);
const error = ref<string | null>(null);
const filter = ref('all');
const feedback = ref<string | null>(null);
const decliningId = ref<string | null>(null);
const declineReason = ref('');
const actionPending = ref(false);
const page = ref(1);
const pages = ref(1);
const unreadCount = ref(0);

const statusLabels: Record<string, string> = { confirmed: 'Confirmada', rejected: 'Rechazada', cancelled: 'Cancelada', completed: 'Completada' };
const priorityLabels: Record<string, string> = { high: 'Alta', medium: 'Media', low: 'Baja', urgent: 'Urgente' };

const fetchNotifications = async (showLoading = true) => {
  if (showLoading) loading.value = true;
  error.value = null;
  try {
    const res = await apiClient.get<ApiResponse<Notification[]> & { pagination: Pagination; unreadCount: number }>('/notifications', {
      params: { page: page.value, limit: 20, ...(filter.value === 'unread' ? { read: false } : filter.value !== 'all' ? { type: filter.value } : {}) },
    });
    notifications.value = res.data.data || [];
    pages.value = res.data.pagination.pages;
    unreadCount.value = res.data.unreadCount;
  } catch (err) {
    error.value = getApiErrorMessage(err, 'Error al cargar las notificaciones.');
  } finally {
    loading.value = false;
  }
};

usePolling(() => fetchNotifications(false), 30000);

const markAsRead = async (id: string) => {
  try {
    await apiClient.patch(`/notifications/${id}/read`);
    const target = notifications.value.find((n) => n._id === id);
    if (target && !target.read) unreadCount.value = Math.max(0, unreadCount.value - 1);
    notifications.value = notifications.value.map((n) => (n._id === id ? { ...n, read: true } : n));
    feedback.value = 'Notificación marcada como leída.';
  } catch (err) {
    feedback.value = getApiErrorMessage(err, 'No se pudo actualizar la notificación.');
  }
};

const markAllAsRead = async () => {
  try {
    await apiClient.patch('/notifications/read-all');
    notifications.value = notifications.value.map((n) => ({ ...n, read: true }));
    unreadCount.value = 0;
    feedback.value = 'Todas las notificaciones están marcadas como leídas.';
  } catch (err) {
    feedback.value = getApiErrorMessage(err, 'No se pudieron actualizar las notificaciones.');
  }
};

const recordChoice = async (notificationId: string, choice: string) => {
  try {
    const n = notifications.value.find((item) => item._id === notificationId);
    if (n?.allowResponse) await apiClient.post(`/notifications/${notificationId}/respond`, { response: choice });
    else await apiClient.patch(`/notifications/${notificationId}/read`);
  } catch {
    // La cita ya cambió en /appointments.
  }
};

const confirmAppointment = async (appointment: Notification['relatedAppointment'], notificationId: string) => {
  const apptId = typeof appointment === 'string' ? appointment : appointment?._id;
  if (!apptId) return;
  actionPending.value = true;
  feedback.value = null;
  try {
    await apiClient.post(`/appointments/${apptId}/confirm`, {});
    await recordChoice(notificationId, 'confirm');
    feedback.value = 'Solicitud de asesoría aceptada.';
    await fetchNotifications(false);
  } catch (err) {
    feedback.value = getApiErrorMessage(err, 'Error al confirmar la cita. Inténtalo nuevamente.');
  } finally {
    actionPending.value = false;
  }
};

const declineAppointment = async (appointment: Notification['relatedAppointment'], notificationId: string) => {
  const apptId = typeof appointment === 'string' ? appointment : appointment?._id;
  if (!apptId) return;
  const reason = declineReason.value.trim();
  actionPending.value = true;
  feedback.value = null;
  try {
    await apiClient.post(`/appointments/${apptId}/reject`, reason ? { reason } : {});
    await recordChoice(notificationId, 'decline');
    decliningId.value = null;
    declineReason.value = '';
    feedback.value = 'Solicitud rechazada.';
    await fetchNotifications(false);
  } catch (err) {
    feedback.value = getApiErrorMessage(err, 'Error al rechazar la cita. Inténtalo nuevamente.');
  } finally {
    actionPending.value = false;
  }
};

const formatDate = (d: string) => {
  const h = (Date.now() - new Date(d).getTime()) / 3600000;
  if (h < 1) return 'Hace unos minutos';
  if (h < 24) return `Hace ${Math.floor(h)} horas`;
  return new Date(d).toLocaleDateString('es-ES', { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' });
};
</script>

<template>
  <div class="notificaciones-page" :class="{ 'notificaciones-page--loading': loading }">
    <header class="notificaciones-page__header">
      <h1 class="notificaciones-page__title">Notificaciones</h1>
      <p class="notificaciones-page__subtitle">Mantente al día con todas tus actividades y actualizaciones</p>
    </header>
    <div v-if="error" class="notificaciones-page__alert" role="alert">{{ error }} <button type="button" @click="fetchNotifications()">Reintentar</button></div>
    <p v-if="feedback" class="notificaciones-page__feedback" role="status">{{ feedback }}</p>

    <template v-if="loading"><div class="notificaciones-page__spinner" /><p>Cargando notificaciones...</p></template>
    <template v-else>
      <div class="notificaciones-page__toolbar">
        <div class="notificaciones-page__stats">
          <span class="notificaciones-page__unread">{{ unreadCount }} sin leer</span>
          <button v-if="unreadCount > 0" type="button" class="notificaciones-page__btn notificaciones-page__btn--secondary" @click="markAllAsRead">Marcar todas como leídas</button>
        </div>
        <label class="notificaciones-page__filter-wrap">
          <span class="notificaciones-page__filter-label">Filtrar</span>
          <select v-model="filter" class="notificaciones-page__select" aria-label="Filtrar notificaciones" @change="page = 1; fetchNotifications()">
            <option value="all">Todas las notificaciones</option>
            <option value="unread">Solo sin leer</option>
            <option value="appointment_requested">Solicitudes de tutoría</option>
            <option value="appointment_reminder">Recordatorios de citas</option>
            <option value="system_alert">Alertas del sistema</option>
          </select>
        </label>
      </div>
      <nav v-if="!error && pages > 1" aria-label="Páginas de notificaciones" class="notificaciones-page__toolbar">
        <button type="button" class="notificaciones-page__btn notificaciones-page__btn--outline" :disabled="page <= 1" @click="page--; fetchNotifications()">Anterior</button>
        <span>Página {{ page }} de {{ pages }}</span>
        <button type="button" class="notificaciones-page__btn notificaciones-page__btn--outline" :disabled="page >= pages" @click="page++; fetchNotifications()">Siguiente</button>
      </nav>

      <div class="notificaciones-page__list">
        <article v-for="n in notifications" :key="n._id" class="notificaciones-page__card" :class="{ 'notificaciones-page__card--unread': !n.read }">
          <div class="notificaciones-page__card-content">
            <div class="notificaciones-page__card-header">
              <h3 class="notificaciones-page__card-title">{{ n.title }}</h3>
              <span v-if="priorityLabels[n.priority]" :class="`notificaciones-page__card-badge notificaciones-page__card-badge--${n.priority}`">{{ priorityLabels[n.priority] }}</span>
            </div>
            <p class="notificaciones-page__card-message">{{ n.message }}</p>
            <p v-if="typeof n.relatedAppointment === 'object' && n.relatedAppointment" class="notificaciones-page__card-message">
              {{ [n.relatedAppointment.studentId?.personalInfo?.firstName, n.relatedAppointment.studentId?.personalInfo?.lastName].filter(Boolean).join(' ') }}
              · {{ new Date(n.relatedAppointment.startsAt).toLocaleString('es-ES') }}
              <template v-if="n.relatedAppointment.topic"> · {{ n.relatedAppointment.topic }}</template>
            </p>
            <span class="notificaciones-page__card-time">{{ formatDate(n.createdAt) }}</span>
          </div>
          <div class="notificaciones-page__card-actions">
            <button v-if="!n.read" type="button" class="notificaciones-page__btn notificaciones-page__btn--outline" @click="markAsRead(n._id)">Marcar como leída</button>

            <div
              v-if="['appointment_requested', 'appointment_reminder'].includes(n.type) && typeof n.relatedAppointment === 'object' && n.relatedAppointment?.status === 'pending' && !n.userResponse"
              class="notificaciones-page__appointment-actions"
            >
              <form v-if="decliningId === n._id" class="notificaciones-page__decline-form" @submit.prevent="declineAppointment(n.relatedAppointment, n._id)">
                <label :for="`decline-reason-${n._id}`">Motivo del rechazo (opcional)</label>
                <textarea :id="`decline-reason-${n._id}`" v-model="declineReason" rows="3" />
                <button type="submit" class="notificaciones-page__btn notificaciones-page__btn--danger" :disabled="actionPending">{{ actionPending ? 'Enviando…' : 'Confirmar rechazo' }}</button>
                <button type="button" class="notificaciones-page__btn notificaciones-page__btn--outline" :disabled="actionPending" @click="decliningId = null; declineReason = ''">Cancelar</button>
              </form>
              <template v-else>
                <button type="button" class="notificaciones-page__btn notificaciones-page__btn--success" :disabled="actionPending" @click="confirmAppointment(n.relatedAppointment, n._id)">Aceptar solicitud</button>
                <button type="button" class="notificaciones-page__btn notificaciones-page__btn--danger" :disabled="actionPending" @click="decliningId = n._id; declineReason = ''">Rechazar</button>
              </template>
            </div>
            <div v-if="n.userResponse" :class="`notificaciones-page__response-status notificaciones-page__response-status--${n.userResponse}`">
              {{ n.userResponse === 'confirm' ? 'Solicitud aceptada' : n.userResponse === 'decline' ? 'Solicitud rechazada' : n.userResponse }}
            </div>
            <p v-else-if="typeof n.relatedAppointment === 'object' && n.relatedAppointment && n.relatedAppointment.status !== 'pending'" role="status">
              Estado de la cita: {{ statusLabels[n.relatedAppointment.status] || n.relatedAppointment.status }}
            </p>
            <RouterLink v-if="n.actionUrl && !n.userResponse && n.actionUrl.startsWith('/') && !n.actionUrl.startsWith('//')" class="notificaciones-page__btn notificaciones-page__btn--outline" :to="n.actionUrl" @click="markAsRead(n._id)">
              {{ n.type === 'message_received' ? 'Responder' : n.actionLabel || 'Ver detalles' }}
            </RouterLink>
          </div>
        </article>
        <div v-if="!error && !notifications.length" class="notificaciones-page__empty"><h3>No hay notificaciones</h3><p>No tienes notificaciones con los filtros seleccionados</p></div>
      </div>
    </template>
  </div>
</template>
