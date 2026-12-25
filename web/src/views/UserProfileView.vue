<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { useRouter } from 'vue-router';
import type { ApiResponse } from '../types/api';
import type { PersonalInfo, User } from '../types/auth';
import apiClient from '../services/axiosConfig';
import { getApiErrorMessage } from '../services/apiError';
import { setSessionUser } from '../composables/useSession';
import AvatarUploader from '../components/AvatarUploader.vue';
import DocumentManager from '../components/DocumentManager.vue';
import DeactivateAccount from '../components/DeactivateAccount.vue';
import '../styles/UserProfile.css';
import '../styles/ProfileRefresh.css';

const router = useRouter();
const user = ref<User | null>(null);
const loading = ref(true);
const error = ref<string | null>(null);
const editMode = ref(false);
const saving = ref(false);
const feedback = ref<{ kind: 'success' | 'error'; text: string } | null>(null);
const showAvatarModal = ref(false);
const editForm = ref<PersonalInfo>({});

const roleLabels: Record<string, string> = { student: 'Estudiante', tutor: 'Tutor', admin: 'Administrador' };
const fillForm = (u: User) => {
  editForm.value = {
    firstName: u.personalInfo?.firstName || '', lastName: u.personalInfo?.lastName || '',
    username: u.personalInfo?.username || '', phone: u.personalInfo?.phone || '',
    address: u.personalInfo?.address || '', city: u.personalInfo?.city || '',
    province: u.personalInfo?.province || '', country: u.personalInfo?.country || '',
    postalCode: u.personalInfo?.postalCode || '',
  };
};
const load = async () => {
  loading.value = true;
  error.value = null;
  try {
    const res = await apiClient.get<ApiResponse<User>>('/auth/profile');
    user.value = res.data.data;
    setSessionUser(res.data.data);
    fillForm(res.data.data);
  } catch (err) {
    error.value = getApiErrorMessage(err, 'Error al cargar el perfil');
  } finally {
    loading.value = false;
  }
};
const save = async () => {
  saving.value = true;
  feedback.value = null;
  try {
    const res = await apiClient.patch<ApiResponse<User>>('/auth/profile', { personalInfo: editForm.value });
    user.value = res.data.data;
    setSessionUser(res.data.data);
    editMode.value = false;
    feedback.value = { kind: 'success', text: 'Perfil actualizado correctamente.' };
  } catch (err) {
    feedback.value = { kind: 'error', text: getApiErrorMessage(err, 'No se pudo actualizar el perfil.') };
  } finally {
    saving.value = false;
  }
};
const onAvatarUpdate = (url: string | null) => {
  if (user.value) user.value = { ...user.value, personalInfo: { ...user.value.personalInfo, avatar: url } };
  showAvatarModal.value = false;
};
const initials = (u: User) => {
  const fn = u.personalInfo?.firstName || '';
  const ln = u.personalInfo?.lastName || '';
  return (fn && ln ? fn[0] + ln[0] : (fn || u.email).slice(0, 2)).toUpperCase();
};
onMounted(() => void load());
</script>

<template>
  <div class="profile-page">
    <div v-if="loading" class="loading-container" role="status"><div class="loading-spinner" /><p>Cargando perfil...</p></div>
    <div v-else-if="error" class="error-container" role="alert"><h3>Error al cargar el perfil</h3><p>{{ error }}</p><button class="profile-btn profile-btn-primary" @click="load">Reintentar</button></div>
    <template v-else-if="user">
      <div class="profile-header-card">
        <div class="profile-header-content">
          <div class="profile-avatar-section">
            <div class="profile-avatar-wrapper">
              <img v-if="user.personalInfo?.avatar" :src="user.personalInfo.avatar" alt="Avatar" class="profile-avatar-img" />
              <div v-else class="profile-avatar-placeholder">{{ initials(user) }}</div>
              <button type="button" class="profile-avatar-edit-btn" aria-label="Cambiar foto de perfil" @click="showAvatarModal = true">+</button>
            </div>
          </div>
          <div class="profile-header-info">
            <h1 class="profile-name">{{ [user.personalInfo?.firstName, user.personalInfo?.lastName].filter(Boolean).join(' ') || user.email }}</h1>
            <p class="profile-email">{{ user.email }}</p>
            <div class="profile-badges">
              <span :class="`profile-role-badge profile-role-${user.role}`">{{ roleLabels[user.role] || user.role }}</span>
              <span class="profile-member-badge">Miembro desde {{ new Date(user.createdAt).toLocaleDateString('es-ES', { year: 'numeric', month: 'long' }) }}</span>
            </div>
          </div>
          <div class="profile-header-actions">
            <template v-if="!editMode">
              <button class="profile-btn profile-btn-primary" @click="editMode = true">Editar perfil</button>
              <button class="profile-btn profile-btn-outline" @click="router.push('/account/change-email')">Cambiar correo</button>
              <button class="profile-btn profile-btn-outline" @click="router.push('/account/change-password')">Cambiar contraseña</button>
            </template>
            <template v-else>
              <button class="profile-btn profile-btn-success" :disabled="saving" @click="save">{{ saving ? 'Guardando…' : 'Guardar cambios' }}</button>
              <button class="profile-btn profile-btn-secondary" @click="editMode = false; fillForm(user)">Cancelar</button>
            </template>
          </div>
        </div>
      </div>

      <p v-if="feedback" :class="`profile-feedback profile-feedback--${feedback.kind}`" :role="feedback.kind === 'error' ? 'alert' : 'status'">{{ feedback.text }}</p>

      <div class="profile-content-grid">
        <form v-if="editMode" class="profile-edit-form" @submit.prevent="save">
          <div class="profile-card">
            <div class="profile-card-header"><h3>Información personal</h3></div>
            <div class="profile-card-body">
              <div class="profile-form-row">
                <div class="profile-form-group"><label for="p-fn">Nombre</label><input id="p-fn" v-model="editForm.firstName" class="profile-input" /></div>
                <div class="profile-form-group"><label for="p-ln">Apellido</label><input id="p-ln" v-model="editForm.lastName" class="profile-input" /></div>
              </div>
              <div class="profile-form-row">
                <div class="profile-form-group"><label for="p-un">Nombre de usuario</label><input id="p-un" v-model="editForm.username" class="profile-input" /></div>
                <div class="profile-form-group"><label for="p-ph">Teléfono</label><input id="p-ph" v-model="editForm.phone" type="tel" class="profile-input" /></div>
              </div>
            </div>
          </div>
          <div class="profile-card">
            <div class="profile-card-header"><h3>Información de ubicación</h3></div>
            <div class="profile-card-body">
              <div class="profile-form-group"><label for="p-ad">Dirección</label><input id="p-ad" v-model="editForm.address" class="profile-input" /></div>
              <div class="profile-form-row">
                <div class="profile-form-group"><label for="p-ci">Ciudad</label><input id="p-ci" v-model="editForm.city" class="profile-input" /></div>
                <div class="profile-form-group"><label for="p-pr">Provincia o estado</label><input id="p-pr" v-model="editForm.province" class="profile-input" /></div>
              </div>
              <div class="profile-form-row">
                <div class="profile-form-group"><label for="p-co">País</label><input id="p-co" v-model="editForm.country" class="profile-input" /></div>
                <div class="profile-form-group"><label for="p-pc">Código postal</label><input id="p-pc" v-model="editForm.postalCode" class="profile-input" /></div>
              </div>
            </div>
          </div>
        </form>
        <template v-else>
          <div class="profile-card">
            <div class="profile-card-header"><h3>Información personal</h3></div>
            <div class="profile-card-body">
              <div class="profile-detail-item"><span class="profile-detail-label">Nombre:</span><span class="profile-detail-value">{{ user.personalInfo?.firstName || 'No especificado' }}</span></div>
              <div class="profile-detail-item"><span class="profile-detail-label">Apellido:</span><span class="profile-detail-value">{{ user.personalInfo?.lastName || 'No especificado' }}</span></div>
              <div class="profile-detail-item"><span class="profile-detail-label">Usuario:</span><span class="profile-detail-value">{{ user.personalInfo?.username || 'No especificado' }}</span></div>
              <div class="profile-detail-item"><span class="profile-detail-label">Teléfono:</span><span class="profile-detail-value">{{ user.personalInfo?.phone || 'No especificado' }}</span></div>
            </div>
          </div>
          <div class="profile-card">
            <div class="profile-card-header"><h3>Información de ubicación</h3></div>
            <div class="profile-card-body">
              <div class="profile-detail-item"><span class="profile-detail-label">Dirección:</span><span class="profile-detail-value">{{ user.personalInfo?.address || 'No especificada' }}</span></div>
              <div class="profile-detail-item"><span class="profile-detail-label">Ciudad:</span><span class="profile-detail-value">{{ user.personalInfo?.city || 'No especificada' }}</span></div>
              <div class="profile-detail-item"><span class="profile-detail-label">Provincia:</span><span class="profile-detail-value">{{ user.personalInfo?.province || 'No especificada' }}</span></div>
              <div class="profile-detail-item"><span class="profile-detail-label">País:</span><span class="profile-detail-value">{{ user.personalInfo?.country || 'No especificado' }}</span></div>
              <div class="profile-detail-item"><span class="profile-detail-label">Código Postal:</span><span class="profile-detail-value">{{ user.personalInfo?.postalCode || 'No especificado' }}</span></div>
            </div>
          </div>
          <div class="profile-card">
            <div class="profile-card-header"><h3>Información de cuenta</h3></div>
            <div class="profile-card-body">
              <div class="profile-detail-item"><span class="profile-detail-label">Correo electrónico:</span><span class="profile-detail-value">{{ user.email }}</span></div>
              <div class="profile-detail-item"><span class="profile-detail-label">Rol:</span><span class="profile-detail-value"><span :class="`profile-role-badge profile-role-${user.role}`">{{ roleLabels[user.role] }}</span></span></div>
              <div class="profile-detail-item"><span class="profile-detail-label">Estado:</span><span class="profile-detail-value"><span class="profile-status-badge profile-status-active">Activa</span></span></div>
            </div>
          </div>
        </template>
      </div>

      <div class="profile-content-grid">
        <div class="profile-card"><div class="profile-card-body"><DocumentManager /></div></div>
        <div class="profile-card"><div class="profile-card-body"><DeactivateAccount /></div></div>
      </div>

      <dialog v-if="showAvatarModal" open class="profile-modal-content" aria-labelledby="avatar-dialog-title" @click.self="showAvatarModal = false" @keydown.esc="showAvatarModal = false">
        <div class="profile-modal-header">
          <h3 id="avatar-dialog-title">Cambiar foto de perfil</h3>
          <button type="button" class="profile-modal-close-btn" aria-label="Cerrar" @click="showAvatarModal = false">✕</button>
        </div>
        <div class="profile-modal-body"><AvatarUploader :current-avatar="user.personalInfo?.avatar" @update="onAvatarUpdate" /></div>
      </dialog>
    </template>
  </div>
</template>
