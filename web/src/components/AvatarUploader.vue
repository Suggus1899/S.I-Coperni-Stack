<script setup lang="ts">
import { ref, watch } from 'vue';
import type { ApiResponse } from '../types/api';
import type { AvatarData } from '../types/files';
import apiClient from '../services/axiosConfig';
import { getApiErrorMessage } from '../services/apiError';

const MAX_AVATAR_BYTES = 2 * 1024 * 1024;
const props = defineProps<{ currentAvatar?: string | null }>();
const emit = defineEmits<{ update: [avatar: string | null] }>();

const avatarUrl = ref(props.currentAvatar || '');
const file = ref<File | null>(null);
const preview = ref<string | null>(null);
const loading = ref(false);
const error = ref('');
const success = ref('');
const confirmRemove = ref(false);
const inputRef = ref<HTMLInputElement | null>(null);

watch(() => props.currentAvatar, (val) => { avatarUrl.value = val || ''; });

const onFileChange = (event: Event) => {
  const input = event.target as HTMLInputElement;
  const selected = input.files?.[0] || null;
  if (selected && selected.size > MAX_AVATAR_BYTES) {
    input.value = '';
    file.value = null;
    preview.value = null;
    error.value = 'La imagen supera el máximo de 2 MB.';
    return;
  }
  file.value = selected;
  error.value = '';
  success.value = '';
  if (selected) {
    const reader = new FileReader();
    reader.onload = (e) => { preview.value = typeof e.target?.result === 'string' ? e.target.result : null; };
    reader.readAsDataURL(selected);
  } else {
    preview.value = null;
  }
};

const onUpload = async () => {
  if (!file.value) {
    error.value = 'Por favor selecciona una imagen';
    return;
  }
  loading.value = true;
  error.value = '';
  success.value = '';
  try {
    const formData = new FormData();
    formData.append('avatar', file.value);
    const res = await apiClient.post<ApiResponse<AvatarData>>('/users/profile/avatar', formData);
    const newUrl = res.data?.data?.avatar;
    if (newUrl) {
      avatarUrl.value = newUrl;
      file.value = null;
      preview.value = null;
      success.value = 'Avatar actualizado exitosamente';
      if (inputRef.value) inputRef.value.value = '';
      emit('update', newUrl);
    }
  } catch (err) {
    error.value = getApiErrorMessage(err, 'Error al subir la imagen');
  } finally {
    loading.value = false;
  }
};

const onRemove = async () => {
  if (!avatarUrl.value) return;
  loading.value = true;
  error.value = '';
  success.value = '';
  try {
    await apiClient.delete('/users/profile/avatar');
    avatarUrl.value = '';
    confirmRemove.value = false;
    success.value = 'Avatar eliminado exitosamente';
    emit('update', null);
  } catch (err) {
    error.value = getApiErrorMessage(err, 'Error al eliminar la imagen');
  } finally {
    loading.value = false;
  }
};
</script>

<template>
  <div class="avatar-uploader">
    <div class="avatar-preview-section">
      <div class="avatar-preview">
        <img v-if="preview || avatarUrl" :src="preview || avatarUrl" alt="Vista previa de la foto de perfil" class="avatar-preview-image" />
        <div v-else class="avatar-preview-placeholder">Sin foto</div>
      </div>
      <div class="avatar-info">
        <h4>Foto de perfil</h4>
        <p class="help-text">Formatos permitidos: JPG, PNG, WEBP<br />Tamaño máximo: 2 MB<br />Recomendado: 256x256 píxeles</p>
      </div>
    </div>

    <div class="avatar-controls">
      <div class="file-input-wrapper">
        <input id="avatar-file-input" ref="inputRef" type="file" accept=".jpg,.jpeg,.png,.webp" class="file-input" @change="onFileChange" />
        <label for="avatar-file-input" class="file-input-label">Seleccionar imagen</label>
      </div>
      <div class="avatar-actions">
        <button type="button" class="btn btn-primary" :disabled="!file || loading" @click="onUpload">{{ loading ? 'Subiendo…' : 'Subir imagen' }}</button>
        <button v-if="avatarUrl && !confirmRemove" type="button" class="btn btn-danger" :disabled="loading" @click="confirmRemove = true">Eliminar foto</button>
      </div>
    </div>

    <div v-if="confirmRemove" class="avatar-remove-confirm" role="group" aria-label="Confirmar eliminación de foto">
      <span>¿Eliminar tu foto de perfil?</span>
      <button type="button" class="btn btn-danger" :disabled="loading" @click="onRemove">{{ loading ? 'Eliminando…' : 'Confirmar' }}</button>
      <button type="button" class="btn btn-outline-secondary" :disabled="loading" @click="confirmRemove = false">Cancelar</button>
    </div>

    <div v-if="error" class="alert alert-danger" role="alert">{{ error }}</div>
    <div v-if="success" class="alert alert-success" role="status">{{ success }}</div>
  </div>
</template>
