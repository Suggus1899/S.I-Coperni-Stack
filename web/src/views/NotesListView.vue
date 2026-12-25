<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue';
import type { ApiResponse } from '../types/api';
import type { Note } from '../types/communication';
import apiClient from '../services/axiosConfig';
import { getApiErrorMessage } from '../services/apiError';
import '../styles/Notes.css';

const notes = ref<Note[]>([]);
const loading = ref(true);
const error = ref('');
const feedback = ref('');
const searchTerm = ref('');
const filterBy = ref<'all' | 'recent' | 'favorites'>('all');
const showCreateForm = ref(false);
const form = reactive({ title: '', content: '', subject: '', tags: '' });

const getNotes = async () => {
  loading.value = true;
  error.value = '';
  try {
    const res = await apiClient.get<ApiResponse<Note[]>>('/notes');
    notes.value = res.data.data || [];
  } catch {
    error.value = 'Error al cargar los apuntes';
  } finally {
    loading.value = false;
  }
};

const createNote = async () => {
  error.value = '';
  try {
    const res = await apiClient.post<ApiResponse<Note>>('/notes', {
      ...form,
      tags: form.tags.split(',').map((t) => t.trim()).filter(Boolean),
    });
    notes.value = [res.data.data, ...notes.value];
    Object.assign(form, { title: '', content: '', subject: '', tags: '' });
    showCreateForm.value = false;
    feedback.value = 'Apunte creado exitosamente.';
  } catch (err) {
    error.value = getApiErrorMessage(err, 'Error al crear el apunte');
  }
};

const deleteNote = async (id: string) => {
  if (!window.confirm('¿Estás seguro de que deseas eliminar este apunte?')) return;
  try {
    await apiClient.delete(`/notes/${id}`);
    notes.value = notes.value.filter((n) => n._id !== id);
    feedback.value = 'Apunte eliminado.';
  } catch {
    error.value = 'No se pudo eliminar el apunte. Inténtalo de nuevo.';
  }
};

const subjects = computed(() => Array.from(new Set(notes.value.map((n) => n.subject).filter(Boolean))).sort());
const filtered = computed(() => {
  let list = [...notes.value];
  const q = searchTerm.value.toLowerCase();
  if (q) {
    list = list.filter((n) => n.title.toLowerCase().includes(q) || n.content.toLowerCase().includes(q) || n.subject?.toLowerCase().includes(q) || n.author?.toLowerCase().includes(q));
  }
  if (filterBy.value === 'recent') list = list.sort((a, b) => new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime()).slice(0, 10);
  if (filterBy.value === 'favorites') list = list.filter((n) => n.isFavorite);
  return list;
});
const formatDate = (d?: string) => (d ? new Date(d).toLocaleDateString('es-ES', { year: 'numeric', month: 'long', day: 'numeric', hour: '2-digit', minute: '2-digit' }) : 'Fecha no disponible');
onMounted(() => void getNotes());
</script>

<template>
  <div class="notes-page">
    <div v-if="loading" class="loading-container" role="status"><div class="loading-spinner" /><p>Cargando tus apuntes...</p></div>
    <template v-else>
      <header class="notes-page__header">
        <div><h1 class="notes-page__title">Mis apuntes</h1><p class="notes-page__subtitle">Organiza y gestiona tus apuntes de estudio</p></div>
        <button type="button" :class="`btn ${showCreateForm ? 'btn-secondary' : 'btn-primary'} notes-page__primary-btn`" @click="showCreateForm = !showCreateForm">
          {{ showCreateForm ? '✕ Cancelar' : '+ Nuevo Apunte' }}
        </button>
      </header>
      <div v-if="error" class="notes-page__alert" role="alert">{{ error }} <button type="button" @click="getNotes">Volver a cargar</button></div>
      <p v-if="feedback" class="notes-page__feedback" role="status">{{ feedback }}</p>

      <section v-if="showCreateForm" class="notes-page__form-section">
        <h3>Crear nuevo apunte</h3>
        <form @submit.prevent="createNote">
          <div class="form-row">
            <div class="form-group"><label for="note-title">Título *</label><input id="note-title" v-model="form.title" required /></div>
            <div class="form-group"><label for="note-subject">Materia</label><input id="note-subject" v-model="form.subject" placeholder="Ej: Matemáticas, Física" /></div>
          </div>
          <div class="form-group"><label for="note-content">Contenido *</label><textarea id="note-content" v-model="form.content" rows="8" required /></div>
          <div class="form-group"><label for="note-tags">Etiquetas</label><input id="note-tags" v-model="form.tags" placeholder="examen, importante, repaso" /></div>
          <div class="form-actions">
            <button type="submit" class="btn btn-primary">Guardar apunte</button>
            <button type="button" class="btn btn-secondary" @click="showCreateForm = false">Cancelar</button>
          </div>
        </form>
      </section>

      <section class="notes-page__toolbar">
        <div class="notes-page__filters"><input v-model="searchTerm" type="text" placeholder="Buscar en tus apuntes..." class="notes-page__search" aria-label="Buscar en tus apuntes" /></div>
        <div class="notes-page__filter-btns">
          <button type="button" class="notes-page__filter-btn" :class="{ 'notes-page__filter-btn--active': filterBy === 'all' }" :aria-pressed="filterBy === 'all'" @click="filterBy = 'all'">Todas ({{ notes.length }})</button>
          <button type="button" class="notes-page__filter-btn" :class="{ 'notes-page__filter-btn--active': filterBy === 'recent' }" :aria-pressed="filterBy === 'recent'" @click="filterBy = 'recent'">Recientes</button>
          <button type="button" class="notes-page__filter-btn" :class="{ 'notes-page__filter-btn--active': filterBy === 'favorites' }" :aria-pressed="filterBy === 'favorites'" @click="filterBy = 'favorites'">Favoritas</button>
        </div>
        <div class="notes-page__stats">
          <div class="notes-page__stat"><span class="notes-page__stat-num">{{ notes.length }}</span><span class="notes-page__stat-label">Total</span></div>
          <div class="notes-page__stat"><span class="notes-page__stat-num">{{ subjects.length }}</span><span class="notes-page__stat-label">Materias</span></div>
          <div class="notes-page__stat"><span class="notes-page__stat-num">{{ notes.filter(n => n.isFavorite).length }}</span><span class="notes-page__stat-label">Favoritas</span></div>
          <div class="notes-page__stat"><span class="notes-page__stat-num">{{ filtered.length }}</span><span class="notes-page__stat-label">Mostrando</span></div>
        </div>
      </section>

      <section v-if="!filtered.length" class="notes-page__empty">
        <h3>{{ notes.length === 0 ? 'No tienes apuntes aún' : 'No se encontraron apuntes con los filtros aplicados' }}</h3>
        <button v-if="!notes.length" type="button" class="btn btn-primary" @click="showCreateForm = true">Crear mi primer apunte</button>
      </section>
      <section v-else class="notes-grid">
        <div v-for="n in filtered" :key="n._id" class="note-card">
          <div class="note-header">
            <h3 class="note-title">{{ n.title }}</h3>
            <button type="button" class="btn btn-danger btn-small" :aria-label="`Eliminar apunte: ${n.title}`" @click="deleteNote(n._id)">Eliminar</button>
          </div>
          <div class="note-content"><p class="note-text">{{ n.content.length > 150 ? `${n.content.slice(0, 150)}...` : n.content }}</p></div>
          <div class="note-meta">
            <span v-if="n.subject" class="subject-badge">{{ n.subject }}</span>
            <div v-if="n.tags?.length" class="note-tags">
              <span v-for="(t, i) in n.tags.slice(0, 3)" :key="i" class="tag">{{ t }}</span>
              <span v-if="n.tags.length > 3" class="tag-more">+{{ n.tags.length - 3 }}</span>
            </div>
          </div>
          <div class="note-footer">
            <div class="note-info"><span class="note-author">{{ n.author || 'Tú' }}</span><span class="note-date">{{ formatDate(n.createdAt) }}</span></div>
          </div>
        </div>
      </section>
    </template>
  </div>
</template>
