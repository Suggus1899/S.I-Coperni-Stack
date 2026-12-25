<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue';
import type { ApiResponse } from '../types/api';
import type { DocumentsData, UserDocument } from '../types/files';
import apiClient from '../services/axiosConfig';
import { getApiErrorMessage } from '../services/apiError';

const MAX_FILES_PER_UPLOAD = 5;
const MAX_FILE_BYTES = 10 * 1024 * 1024;
const ACCEPTED_EXTENSIONS = '.pdf,.txt,.docx,.xlsx,.pptx,.jpg,.jpeg,.png,.webp';

const docs = ref<UserDocument[]>([]);
const files = ref<File[]>([]);
const inputKey = ref(0);
const loading = ref(false);
const loadingDocuments = ref(true);
const loadError = ref('');
const error = ref('');
const success = ref('');
const preview = ref<UserDocument | null>(null);
const deleteCandidate = ref<UserDocument | null>(null);

const formatSize = (bytes: number) => (bytes >= 1024 * 1024 ? `${(bytes / (1024 * 1024)).toFixed(1)} MB` : `${Math.max(1, Math.round(bytes / 1024))} KB`);
const canPreview = (mimeType: string | undefined) => mimeType === 'application/pdf' || Boolean(mimeType?.startsWith('image/'));
const fileUrl = (docId: string) => `${apiClient.defaults.baseURL}/users/profile/documents/${docId}/download`;

const loadDocuments = async () => {
  loadingDocuments.value = true;
  loadError.value = '';
  try {
    const res = await apiClient.get<ApiResponse<DocumentsData>>('/users/profile/documents');
    docs.value = res.data.data.documents;
  } catch (err) {
    loadError.value = getApiErrorMessage(err, 'No se pudieron cargar los documentos');
  } finally {
    loadingDocuments.value = false;
  }
};

const onEscape = (event: KeyboardEvent) => { if (preview.value && event.key === 'Escape') preview.value = null; };
onMounted(() => { void loadDocuments(); window.addEventListener('keydown', onEscape); });
onBeforeUnmount(() => window.removeEventListener('keydown', onEscape));

const resetInput = () => { files.value = []; inputKey.value++; };

const onFileChange = (event: Event) => {
  const selected = Array.from((event.target as HTMLInputElement).files || []);
  const oversized = selected.find((f) => f.size > MAX_FILE_BYTES);
  error.value = '';
  success.value = '';
  if (selected.length > MAX_FILES_PER_UPLOAD) {
    resetInput();
    error.value = `Puedes subir hasta ${MAX_FILES_PER_UPLOAD} archivos a la vez.`;
  } else if (oversized) {
    resetInput();
    error.value = `"${oversized.name}" supera el máximo de 10 MB.`;
  } else {
    files.value = selected;
  }
};

const onUpload = async () => {
  loading.value = true;
  error.value = '';
  success.value = '';
  try {
    const form = new FormData();
    files.value.forEach((f) => form.append('documents', f));
    const res = await apiClient.post<ApiResponse<DocumentsData>>('/users/profile/documents', form);
    docs.value = res.data.data.documents;
    resetInput();
    success.value = 'Documentos subidos correctamente';
  } catch (err) {
    error.value = getApiErrorMessage(err, 'No se pudieron subir los documentos');
  } finally {
    loading.value = false;
  }
};

const confirmDelete = async () => {
  if (!deleteCandidate.value) return;
  loading.value = true;
  error.value = '';
  success.value = '';
  try {
    const res = await apiClient.delete<ApiResponse<DocumentsData>>(`/users/profile/documents/${deleteCandidate.value._id}`);
    docs.value = res.data.data.documents;
    deleteCandidate.value = null;
    success.value = 'Documento eliminado';
  } catch (err) {
    error.value = getApiErrorMessage(err, 'No se pudo eliminar el documento');
  } finally {
    loading.value = false;
  }
};

const updateDocument = async (doc: UserDocument, changes: { name?: string; tags?: string[] }, message: string) => {
  error.value = '';
  success.value = '';
  try {
    const res = await apiClient.patch<ApiResponse<DocumentsData>>(`/users/profile/documents/${doc._id}`, changes);
    docs.value = res.data.data.documents;
    success.value = message;
  } catch (err) {
    error.value = getApiErrorMessage(err, 'No se pudo actualizar el documento');
  }
};

const onNameBlur = (doc: UserDocument, event: FocusEvent) => {
  const input = event.target as HTMLInputElement;
  const name = input.value.trim();
  if (name && name !== doc.name) void updateDocument(doc, { name }, 'Nombre actualizado');
  else input.value = doc.name;
};

const onTagsBlur = (doc: UserDocument, event: FocusEvent) => {
  const input = event.target as HTMLInputElement;
  const tags = input.value.split(',').map((t) => t.trim()).filter(Boolean);
  if (JSON.stringify(tags) !== JSON.stringify(doc.tags)) void updateDocument(doc, { tags }, 'Etiquetas actualizadas');
};
</script>

<template>
  <section class="document-manager" aria-labelledby="document-manager-title">
    <h3 id="document-manager-title">Mis documentos</h3>
    <p class="help-text">Formatos: PDF, TXT, DOCX, XLSX, PPTX, JPG, PNG, WEBP. Máximo 10 MB por archivo y 20 documentos en total.</p>
    <div class="documents-toolbar">
      <input :key="inputKey" type="file" multiple :accept="ACCEPTED_EXTENSIONS" aria-label="Seleccionar documentos" @change="onFileChange" />
      <button type="button" class="btn btn-primary" :disabled="!files.length || loading || loadingDocuments || Boolean(loadError)" @click="onUpload">
        {{ loading ? 'Procesando...' : 'Subir' }}
      </button>
    </div>
    <p v-if="files.length" class="documents-selection" role="status">{{ files.length }} {{ files.length === 1 ? 'archivo seleccionado' : 'archivos seleccionados' }}</p>
    <div v-if="error" role="alert" class="alert alert-danger">{{ error }}</div>
    <div v-if="success" role="status" class="alert alert-success">{{ success }}</div>

    <div class="docs-list">
      <p v-if="loadingDocuments" role="status">Cargando documentos…</p>
      <div v-else-if="loadError" class="alert alert-danger" role="alert">
        {{ loadError }} <button type="button" @click="loadDocuments">Reintentar</button>
      </div>
      <p v-else-if="!docs.length">No tienes documentos cargados.</p>
      <article v-for="doc in docs" v-else :key="doc._id" class="doc-item">
        <div class="doc-item__top">
          <div class="doc-item__main">
            <h4>{{ doc.name }}</h4>
            <span>{{ formatSize(doc.size) }}</span>
          </div>
          <div class="doc-item__actions">
            <button v-if="canPreview(doc.mimeType)" type="button" class="btn btn-secondary" @click="preview = doc">Ver</button>
            <a class="btn btn-outline" :href="fileUrl(doc._id)">Descargar</a>
            <div v-if="deleteCandidate?._id === doc._id" class="doc-delete-confirm" role="group" :aria-label="`Confirmar eliminación de ${doc.name}`">
              <span>¿Eliminar este documento?</span>
              <button type="button" class="btn btn-danger" :disabled="loading" @click="confirmDelete">{{ loading ? 'Eliminando…' : 'Confirmar' }}</button>
              <button type="button" class="btn btn-outline-secondary" :disabled="loading" @click="deleteCandidate = null">Cancelar</button>
            </div>
            <button v-else type="button" class="btn btn-danger" :disabled="loading" @click="deleteCandidate = doc">Eliminar</button>
          </div>
        </div>
        <div class="doc-item__fields">
          <label class="doc-item__field">
            <span>Nombre</span>
            <input :value="doc.name" maxlength="120" :aria-label="`Nombre de ${doc.name}`" @blur="onNameBlur(doc, $event)" />
          </label>
          <label class="doc-item__field">
            <span>Etiquetas</span>
            <input :value="doc.tags.join(', ')" placeholder="ej: CV, Título" :aria-label="`Etiquetas de ${doc.name}`" @blur="onTagsBlur(doc, $event)" />
          </label>
        </div>
      </article>
    </div>

    <div v-if="preview" class="document-preview-overlay" @click="preview = null">
      <div role="dialog" aria-modal="true" :aria-label="`Vista previa de ${preview.name}`" class="document-preview" @click.stop>
        <div class="document-preview__header">
          <strong>{{ preview.name }}</strong>
          <button type="button" class="btn btn-outline" @click="preview = null">Cerrar</button>
        </div>
        <iframe v-if="preview.mimeType === 'application/pdf'" :title="preview.name" :src="fileUrl(preview._id)" class="document-preview__frame" />
        <img v-else :src="fileUrl(preview._id)" :alt="preview.name" class="document-preview__image" />
      </div>
    </div>
  </section>
</template>
