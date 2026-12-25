<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import type { ApiResponse } from '../types/api';
import type { Appointment } from '../types/appointments';
import type { UserSummary } from '../types/auth';
import type { Conversation, Message } from '../types/communication';
import apiClient from '../services/axiosConfig';
import { getApiErrorMessage } from '../services/apiError';
import '../styles/Messages.css';

const route = useRoute();
const router = useRouter();
const conversations = ref<Conversation[]>([]);
const search = ref('');
const active = ref<Conversation | null>(null);
const messages = ref<Message[]>([]);
const newMessage = ref('');
const loadingConversations = ref(true);
const loadingMessages = ref(false);
const sending = ref(false);
const markingAsRead = ref(false);
const conversationsError = ref('');
const messagesError = ref('');
const sendError = ref('');
const readFeedback = ref('');

const userName = (u: UserSummary | null) => {
  if (!u) return 'Usuario';
  const full = `${u.personalInfo?.firstName || ''} ${u.personalInfo?.lastName || ''}`.trim();
  return full || u.email || 'Usuario';
};
const initials = (u: UserSummary | null) => {
  if (!u) return '?';
  const v = `${u.personalInfo?.firstName?.[0] || ''}${u.personalInfo?.lastName?.[0] || ''}`.trim();
  return v || u.email?.[0]?.toUpperCase() || '?';
};
const formatTime = (d?: string | null) => (d ? new Date(d).toLocaleTimeString('es-ES', { hour: '2-digit', minute: '2-digit' }) : '');
const roleLabel = (r?: string) => (r === 'tutor' ? 'Tutor' : r === 'student' ? 'Estudiante' : r || '');
const filtered = computed(() => {
  const q = search.value.toLowerCase();
  return q ? conversations.value.filter((c) => userName(c.otherUser).toLowerCase().includes(q)) : conversations.value;
});

const loadConversations = async () => {
  loadingConversations.value = true;
  conversationsError.value = '';
  try {
    const res = await apiClient.get<ApiResponse<Conversation[]>>('/messages/conversations');
    conversations.value = res.data.data || [];
  } catch (err) {
    conversationsError.value = getApiErrorMessage(err, 'No se pudieron cargar las conversaciones.');
  } finally {
    loadingConversations.value = false;
  }
};

const markAllNotifsRead = async (showFeedback = true) => {
  markingAsRead.value = true;
  try {
    const res = await apiClient.patch<{ success: boolean; updated: number }>('/notifications/read-all?type=message_received');
    if (res.data?.updated > 0) window.dispatchEvent(new CustomEvent('messagesRead'));
    if (showFeedback) readFeedback.value = res.data?.updated ? 'Notificaciones de mensajes marcadas como leídas.' : 'No hay notificaciones de mensajes pendientes.';
  } catch (err) {
    if (showFeedback) readFeedback.value = getApiErrorMessage(err, 'No se pudieron actualizar las notificaciones.');
  } finally {
    markingAsRead.value = false;
  }
};

const openMessages = async (otherUserId: string, meta: Conversation) => {
  loadingMessages.value = true;
  messagesError.value = '';
  messages.value = [];
  active.value = meta;
  try {
    const res = await apiClient.get<ApiResponse<Message[]>>(`/messages/${otherUserId}`);
    messages.value = res.data.data || [];
    try {
      await apiClient.patch(`/messages/${otherUserId}/read`);
      await loadConversations();
    } catch {
      // No interrumpir lectura.
    }
  } catch (err) {
    messagesError.value = getApiErrorMessage(err, 'No se pudieron cargar los mensajes.');
  } finally {
    loadingMessages.value = false;
  }
};

const send = async () => {
  if (!active.value?.otherUser || !newMessage.value.trim()) return;
  sending.value = true;
  sendError.value = '';
  try {
    const res = await apiClient.post<ApiResponse<Message>>('/messages', { to: active.value.otherUser._id, text: newMessage.value.trim() });
    if (res.data.data) {
      messages.value.push(res.data.data);
      newMessage.value = '';
      await loadConversations();
    }
  } catch (err) {
    sendError.value = getApiErrorMessage(err, 'No se pudo enviar el mensaje.');
  } finally {
    sending.value = false;
  }
};

const back = () => {
  active.value = null;
  messages.value = [];
  if (route.query.userId) void router.replace(route.path);
};

onMounted(async () => {
  await loadConversations();
  void markAllNotifsRead(false);
  const targetId = typeof route.query.userId === 'string' ? route.query.userId : '';
  if (!targetId || conversationsError.value) return;
  const existing = conversations.value.find((c) => c.otherUser?._id === targetId);
  if (existing) { await openMessages(targetId, existing); return; }
  try {
    const res = await apiClient.get<ApiResponse<Appointment[]>>('/appointments');
    const match = (res.data.data || []).find((a) => a.tutorId?._id === targetId || a.studentId?._id === targetId);
    const other = match?.tutorId?._id === targetId ? match.tutorId : match?.studentId;
    if (other?._id) await openMessages(other._id, { otherUser: other, lastMessageAt: null, lastMessage: '', lastSender: null, unreadCount: 0 });
    else conversationsError.value = 'No se encontró una conversación con este usuario.';
  } catch (err) {
    conversationsError.value = getApiErrorMessage(err, 'No se pudo abrir esta conversación.');
  }
});
</script>

<template>
  <div class="messages-page" :class="{ 'messages-page--conversation-open': Boolean(active) }">
    <header class="messages-header">
      <div class="messages-header-text"><h1>Mensajes</h1><p>Conversa con tus tutores o estudiantes sobre tus clases y tutorías.</p></div>
      <button type="button" class="messages-mark-read-btn" :disabled="markingAsRead" @click="markAllNotifsRead()">
        {{ markingAsRead ? 'Actualizando…' : 'Marcar mensajes como leídos' }}
      </button>
    </header>
    <p v-if="readFeedback" class="messages-feedback" role="status">{{ readFeedback }}</p>
    <div v-if="conversationsError" class="messages-error" role="alert">{{ conversationsError }} <button type="button" @click="loadConversations">Reintentar</button></div>

    <div class="messages-layout">
      <aside class="messages-sidebar" aria-label="Conversaciones">
        <div class="messages-sidebar-header"><input v-model="search" type="text" placeholder="Buscar conversación..." aria-label="Buscar conversación" class="messages-search" /></div>
        <div class="conversations-list">
          <div v-if="loadingConversations" class="messages-chat-empty" role="status">Cargando conversaciones...</div>
          <div v-else-if="!conversationsError && !filtered.length" class="messages-chat-empty">Aún no tienes conversaciones.</div>
          <button
            v-for="c in filtered"
            v-else-if="!conversationsError"
            :key="c.otherUser?._id"
            type="button"
            class="conversation-item"
            :class="{ 'conversation-item--active': active?.otherUser?._id === c.otherUser?._id }"
            :aria-pressed="active?.otherUser?._id === c.otherUser?._id"
            @click="c.otherUser && openMessages(c.otherUser._id, c)"
          >
            <div class="conversation-avatar">{{ initials(c.otherUser) }}</div>
            <div class="conversation-main"><p class="conversation-name">{{ userName(c.otherUser) }}</p><p class="conversation-last">{{ c.lastMessage || 'Sin mensajes todavía' }}</p></div>
            <div class="conversation-meta">
              <span v-if="c.lastMessageAt">{{ formatTime(c.lastMessageAt) }}</span>
              <span v-if="c.unreadCount > 0" class="conversation-unread">{{ c.unreadCount > 9 ? '9+' : c.unreadCount }}</span>
            </div>
          </button>
        </div>
      </aside>

      <section class="messages-chat" aria-label="Conversación">
        <div v-if="!active" class="messages-chat-empty"><p>Selecciona una conversación para empezar a chatear.</p></div>
        <template v-else>
          <div class="messages-chat-header">
            <button type="button" class="messages-back-btn" aria-label="Volver a las conversaciones" @click="back">Volver</button>
            <div class="conversation-avatar">{{ initials(active.otherUser) }}</div>
            <div class="chat-header-info"><span class="chat-header-name">{{ userName(active.otherUser) }}</span><span class="chat-header-role">{{ roleLabel(active.otherUser?.role) }}</span></div>
          </div>
          <div class="messages-chat-body" role="log" aria-label="Mensajes" aria-live="polite" aria-relevant="additions">
            <div v-if="loadingMessages" class="messages-chat-empty" role="status">Cargando mensajes...</div>
            <div v-else-if="messagesError" class="messages-chat-empty messages-error-inline" role="alert">
              {{ messagesError }} <button type="button" @click="active?.otherUser && openMessages(active.otherUser._id, active)">Reintentar</button>
            </div>
            <div v-else-if="!messages.length" class="messages-chat-empty"><p>No hay mensajes en esta conversación.</p><p>Escribe el primero para iniciar el chat.</p></div>
            <div v-for="m in messages" v-else :key="m._id" class="message-bubble" :class="m.sender?._id !== active.otherUser?._id ? 'me' : 'them'">
              <span>{{ m.text }}</span><span class="message-meta">{{ formatTime(m.createdAt) }}</span>
            </div>
          </div>
          <p v-if="sendError" class="messages-send-error" role="alert">{{ sendError }}</p>
          <form class="messages-chat-footer" @submit.prevent="send">
            <label class="visually-hidden" for="message-composer">Escribe tu mensaje</label>
            <input id="message-composer" v-model="newMessage" type="text" class="messages-input" placeholder="Escribe tu mensaje..." :disabled="sending" @input="sendError = ''" />
            <button type="submit" class="messages-send-btn" :disabled="!newMessage.trim() || sending">{{ sending ? 'Enviando...' : 'Enviar' }}</button>
          </form>
        </template>
      </section>
    </div>
  </div>
</template>
