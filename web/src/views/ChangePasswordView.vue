<script setup lang="ts">
import { ref } from 'vue';
import { RouterLink } from 'vue-router';
import ThemeToggle from '../components/ThemeToggle.vue';
import apiClient from '../services/axiosConfig';
import { getApiErrorMessage } from '../services/apiError';
import '../styles/Account.css';

const PASSWORD_POLICY_MESSAGE = 'La contraseña debe tener entre 8 y 72 caracteres e incluir una minúscula, una mayúscula y un número.';
const isStrong = (v: string) => v.length >= 8 && new TextEncoder().encode(v).length <= 72 && /[a-z]/.test(v) && /[A-Z]/.test(v) && /\d/.test(v);

const currentPassword = ref('');
const newPassword = ref('');
const confirmPassword = ref('');
const error = ref('');
const success = ref('');
const loading = ref(false);

const onSubmit = async () => {
  error.value = '';
  success.value = '';
  if (!isStrong(newPassword.value)) { error.value = PASSWORD_POLICY_MESSAGE; return; }
  if (newPassword.value !== confirmPassword.value) { error.value = 'Las contraseñas no coinciden.'; return; }
  loading.value = true;
  try {
    await apiClient.post('/auth/change-password', { currentPassword: currentPassword.value, newPassword: newPassword.value });
    success.value = 'Contraseña actualizada correctamente. Las demás sesiones abiertas se han cerrado.';
    currentPassword.value = '';
    newPassword.value = '';
    confirmPassword.value = '';
  } catch (err) {
    error.value = getApiErrorMessage(err, 'Error al cambiar la contraseña.');
  } finally {
    loading.value = false;
  }
};
</script>

<template>
  <main class="change-password-container">
    <ThemeToggle />
    <RouterLink class="account-back" to="/dashboard">Volver al panel</RouterLink>
    <h1>Cambiar contraseña</h1>
    <div v-if="error" class="alert alert-danger" role="alert">{{ error }}</div>
    <div v-if="success" class="alert alert-success" role="status">{{ success }}</div>
    <form @submit.prevent="onSubmit">
      <div class="input-group"><label for="currentPassword">Contraseña actual</label><input id="currentPassword" v-model="currentPassword" type="password" autocomplete="current-password" required :disabled="loading" /></div>
      <div class="input-group"><label for="newPassword">Nueva contraseña</label><input id="newPassword" v-model="newPassword" type="password" autocomplete="new-password" placeholder="(8+ con mayúscula, minúscula y número)" required :disabled="loading" /></div>
      <div class="input-group"><label for="confirmPassword">Confirmar nueva contraseña</label><input id="confirmPassword" v-model="confirmPassword" type="password" autocomplete="new-password" required :disabled="loading" /></div>
      <button type="submit" class="btn btn-primary" :disabled="loading">{{ loading ? 'Actualizando...' : 'Actualizar contraseña' }}</button>
    </form>
  </main>
</template>
