<script setup lang="ts">
import { ref } from 'vue';
import { RouterLink } from 'vue-router';
import ThemeToggle from '../components/ThemeToggle.vue';
import apiClient from '../services/axiosConfig';
import { getApiErrorMessage } from '../services/apiError';
import '../styles/Account.css';

const currentPassword = ref('');
const newEmail = ref('');
const confirmEmail = ref('');
const error = ref('');
const success = ref('');
const loading = ref(false);

const onSubmit = async () => {
  error.value = '';
  success.value = '';
  if (newEmail.value.trim().toLowerCase() !== confirmEmail.value.trim().toLowerCase()) {
    error.value = 'Los correos no coinciden.';
    return;
  }
  loading.value = true;
  try {
    await apiClient.post('/auth/change-email', { currentPassword: currentPassword.value, newEmail: newEmail.value.trim() });
    success.value = 'Correo actualizado correctamente.';
    currentPassword.value = '';
    newEmail.value = '';
    confirmEmail.value = '';
  } catch (err) {
    error.value = getApiErrorMessage(err, 'Error al cambiar el correo.');
  } finally {
    loading.value = false;
  }
};
</script>

<template>
  <main class="change-email-container">
    <ThemeToggle />
    <RouterLink class="account-back" to="/dashboard">Volver al panel</RouterLink>
    <h1>Cambiar dirección de correo electrónico</h1>
    <div v-if="error" class="alert alert-danger" role="alert">{{ error }}</div>
    <div v-if="success" class="alert alert-success" role="status">{{ success }}</div>
    <form @submit.prevent="onSubmit">
      <div class="input-group"><label for="currentPassword">Contraseña actual</label><input id="currentPassword" v-model="currentPassword" type="password" autocomplete="current-password" required :disabled="loading" /></div>
      <div class="input-group"><label for="newEmail">Nuevo correo</label><input id="newEmail" v-model="newEmail" type="email" autocomplete="email" required :disabled="loading" /></div>
      <div class="input-group"><label for="confirmEmail">Confirmar nuevo correo</label><input id="confirmEmail" v-model="confirmEmail" type="email" autocomplete="email" required :disabled="loading" /></div>
      <button type="submit" class="btn btn-primary" :disabled="loading">{{ loading ? 'Actualizando...' : 'Actualizar correo' }}</button>
    </form>
  </main>
</template>
