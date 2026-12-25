<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue';
import type { ApiResponse } from '../types/api';
import type { UserSummary } from '../types/auth';
import type { ClassVideo } from '../types/progress';
import apiClient from '../services/axiosConfig';
import { getApiErrorMessage } from '../services/apiError';

const EMPTY = { title: '', description: '', subject: '', topic: '', grade: '', duration: '' as string | number, visibility: 'students', tags: '', videoUrl: '', targetStudentId: '' };

const videos = ref<ClassVideo<string>[]>([]);
const students = ref<UserSummary[]>([]);
const loading = ref(true);
const uploading = ref(false);
const showForm = ref(false);
const editMode = ref(false);
const editingId = ref<string | null>(null);
const loadError = ref<string | null>(null);
const studentsError = ref<string | null>(null);
const deletingId = ref<string | null>(null);
const deletePendingId = ref<string | null>(null);
const feedback = ref<{ text: string; kind: 'success' | 'error' } | null>(null);
const form = reactive({ ...EMPTY });

const formatDuration = (min?: number) => (!min ? '' : min >= 60 ? `${Math.floor(min / 60)}h ${min % 60}m` : `${min}m`);
const loadStudents = async () => {
  studentsError.value = null;
  try {
    const res = await apiClient.get<ApiResponse<UserSummary[]>>('/appointments/my-students');
    students.value = res.data.data || [];
  } catch {
    studentsError.value = 'No se pudo cargar la lista de estudiantes.';
  }
};
const loadVideos = async () => {
  loading.value = true;
  loadError.value = null;
  try {
    const res = await apiClient.get<ApiResponse<ClassVideo<string>[]>>('/videos/my/videos');
    videos.value = res.data.data || [];
  } catch {
    loadError.value = 'No se pudieron cargar tus videos.';
  } finally {
    loading.value = false;
  }
};
const toggleForm = () => {
  showForm.value = !showForm.value;
  editMode.value = false;
  editingId.value = null;
  Object.assign(form, EMPTY);
};
const startEdit = (v: ClassVideo<string>) => {
  showForm.value = true;
  editMode.value = true;
  editingId.value = v._id;
  Object.assign(form, { ...EMPTY, title: v.title, description: v.description || '', subject: v.subject, topic: v.topic || '', grade: v.grade || '', duration: v.duration || '', visibility: v.visibility, tags: (v.tags || []).join(', ') });
};
const submit = async () => {
  if (!editMode.value && !form.videoUrl.trim()) { feedback.value = { text: 'Introduce la URL de YouTube del video.', kind: 'error' }; return; }
  const payload: Record<string, unknown> = {
    title: form.title.trim(), description: form.description.trim(), subject: form.subject.trim(),
    topic: form.topic.trim(), grade: form.grade.trim(), visibility: form.visibility,
    tags: form.tags.split(',').map((t) => t.trim()).filter(Boolean),
  };
  if (form.duration !== '') payload.duration = Number(form.duration);
  if (form.videoUrl.trim()) payload.youtubeUrl = form.videoUrl.trim();
  if (form.targetStudentId) payload.allowedStudents = [form.targetStudentId];
  else if (!editMode.value) payload.allowedStudents = [];

  uploading.value = true;
  feedback.value = null;
  try {
    if (editMode.value && editingId.value) await apiClient.put(`/videos/${editingId.value}`, payload);
    else await apiClient.post('/videos', payload);
    showForm.value = false;
    editMode.value = false;
    editingId.value = null;
    Object.assign(form, EMPTY);
    feedback.value = { text: 'El video se guardó correctamente.', kind: 'success' };
    await loadVideos();
  } catch (err) {
    feedback.value = { text: getApiErrorMessage(err, 'Error al guardar el video.'), kind: 'error' };
  } finally {
    uploading.value = false;
  }
};
const removeVideo = async (id: string) => {
  deletePendingId.value = id;
  feedback.value = null;
  try {
    await apiClient.delete(`/videos/${id}`);
    deletingId.value = null;
    feedback.value = { text: 'El video se eliminó correctamente.', kind: 'success' };
    await loadVideos();
  } catch (err) {
    deletingId.value = null;
    feedback.value = { text: getApiErrorMessage(err, 'No se pudo eliminar el video.'), kind: 'error' };
  } finally {
    deletePendingId.value = null;
  }
};
onMounted(() => { void loadVideos(); void loadStudents(); });
</script>

<template>
  <div class="tutor-videos">
    <header class="videos-header">
      <div><h1 class="videos-title">Videos de clases</h1><p class="videos-subtitle">Gestiona los videos de tus clases y compártelos con tus estudiantes</p></div>
      <button type="button" class="btn-primary" :aria-expanded="showForm" aria-controls="tutor-video-form" @click="toggleForm">{{ showForm ? 'Cancelar' : 'Añadir video' }}</button>
    </header>
    <p v-if="feedback" :class="`tutor-videos__feedback tutor-videos__feedback--${feedback.kind}`" :role="feedback.kind === 'error' ? 'alert' : 'status'">{{ feedback.text }}</p>

    <div v-if="showForm" class="video-form-container">
      <form id="tutor-video-form" class="video-form" aria-labelledby="tutor-video-form-title" @submit.prevent="submit">
        <h2 id="tutor-video-form-title">{{ editMode ? 'Editar video' : 'Añadir nuevo video' }}</h2>
        <div class="form-row">
          <div class="form-group"><label for="video-title">Título *</label><input id="video-title" v-model="form.title" required /></div>
          <div class="form-group"><label for="video-subject">Materia *</label><input id="video-subject" v-model="form.subject" required /></div>
        </div>
        <div class="form-row">
          <div class="form-group">
            <label for="video-student">Estudiante destinatario{{ editMode ? '' : ' *' }}</label>
            <select id="video-student" v-model="form.targetStudentId" :required="!editMode">
              <option value="">{{ editMode ? 'Mantener destinatarios actuales' : 'Seleccionar estudiante' }}</option>
              <option v-for="s in students" :key="s._id" :value="s._id">{{ `${s.personalInfo?.firstName || ''} ${s.personalInfo?.lastName || ''}`.trim() || s.email }}</option>
            </select>
            <p v-if="studentsError" class="tutor-videos__form-error" role="alert">{{ studentsError }} <button type="button" @click="loadStudents">Reintentar</button></p>
          </div>
          <div class="form-group">
            <label for="video-visibility">Visibilidad</label>
            <select id="video-visibility" v-model="form.visibility">
              <option value="private">Solo el estudiante seleccionado</option><option value="students">Todos mis estudiantes</option><option value="public">Público</option>
            </select>
          </div>
        </div>
        <div class="form-group"><label for="video-description">Descripción</label><textarea id="video-description" v-model="form.description" rows="3" /></div>
        <div class="form-row">
          <div class="form-group"><label for="video-topic">Tema</label><input id="video-topic" v-model="form.topic" /></div>
          <div class="form-group"><label for="video-grade">Grado o nivel</label><input id="video-grade" v-model="form.grade" /></div>
          <div class="form-group"><label for="video-duration">Duración (minutos)</label><input id="video-duration" v-model="form.duration" type="number" min="0" max="1440" /></div>
        </div>
        <div class="form-group"><label for="video-url">URL del video de YouTube{{ editMode ? '' : ' *' }}</label><input id="video-url" v-model="form.videoUrl" :required="!editMode" placeholder="https://www.youtube.com/watch?v=..." /></div>
        <div class="form-group"><label for="video-tags">Etiquetas</label><input id="video-tags" v-model="form.tags" placeholder="matemáticas, álgebra" /></div>
        <div class="form-actions"><button type="submit" class="btn-primary" :disabled="uploading">{{ uploading ? 'Guardando…' : (editMode ? 'Guardar cambios' : 'Añadir video') }}</button></div>
      </form>
    </div>

    <section class="videos-list-section" aria-label="Videos de clase">
      <div v-if="loading" class="loading" role="status">Cargando videos…</div>
      <div v-else-if="loadError" class="tutor-videos__load-error" role="alert">{{ loadError }} <button type="button" @click="loadVideos">Reintentar</button></div>
      <div v-else-if="!videos.length" class="empty-state"><h2>Aún no has añadido videos</h2><p>Haz clic en «Añadir video» para comenzar.</p></div>
      <div v-else class="videos-grid">
        <div v-for="v in videos" :key="v._id" class="video-card">
          <div class="video-thumbnail">
            <img v-if="v.thumbnailUrl" :src="v.thumbnailUrl" :alt="v.title" />
            <div v-else class="thumbnail-placeholder">Video</div>
            <div v-if="v.duration" class="video-duration">{{ formatDuration(v.duration) }}</div>
          </div>
          <div class="video-info">
            <h4>{{ v.title }}</h4><p class="video-subject">{{ v.subject }}</p><p v-if="v.topic" class="video-topic">{{ v.topic }}</p>
            <div class="video-stats"><span>{{ v.views }} vistas</span><span>{{ v.likes }} me gusta</span></div>
            <div class="video-actions">
              <div v-if="deletingId === v._id" class="tutor-videos__delete-confirm" role="group" :aria-label="`Confirmar eliminación de ${v.title}`">
                <span>¿Eliminar este video?</span>
                <button type="button" class="btn-danger" :disabled="deletePendingId === v._id" @click="removeVideo(v._id)">{{ deletePendingId === v._id ? 'Eliminando…' : 'Eliminar' }}</button>
                <button type="button" class="btn-secondary" :disabled="deletePendingId === v._id" @click="deletingId = null">Cancelar</button>
              </div>
              <template v-else>
                <button type="button" class="btn-secondary" @click="startEdit(v)">Editar</button>
                <button type="button" class="btn-danger" @click="deletingId = v._id">Eliminar</button>
              </template>
            </div>
          </div>
        </div>
      </div>
    </section>
  </div>
</template>
