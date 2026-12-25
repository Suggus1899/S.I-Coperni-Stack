<script setup lang="ts">
import { ref } from 'vue';
import { useRouter } from 'vue-router';
import apiClient from '../services/axiosConfig';
import { getApiErrorMessage } from '../services/apiError';
import { setSessionUser } from '../composables/useSession';

const router = useRouter();
const password = ref('');
const confirmText = ref('');
const loading = ref(false);
const error = ref('');

const onSubmit = async () => {
  error.value = '';
  if (confirmText.value !== 'DESACTIVAR') {
    error.value = 'Escribe DESACTIVAR para confirmar.';
    return;
  }
  loading.value = true;
  try {
    await apiClient.post('/auth/deactivate', { currentPassword: password.value });
    setSessionUser(null);
    await router.replace('/login');
  } catch (err) {
    error.value = getApiErrorMessage(err, 'No se pudo desactivar la cuenta.');
    loading.value = false;
  }
};
</script>

<template>
  <section class="deactivate-account" aria-labelledby="deactivate-account-title">
    <h3 id="deactivate-account-title">Desactivar cuenta</h3>
    <p class="help-text">
      Tu cuenta quedará desactivada y se cerrará tu sesión. No podrás volver a iniciar sesión; para reactivarla, contacta con la administración.
    </p>
    <div v-if="error" class="alert alert-danger" role="alert">{{ error }}</div>
    <form @submit.prevent="onSubmit">
      <div class="input-group">
        <label for="deactivate-password">Contraseña actual</label>
        <input id="deactivate-password" v-model="password" type="password" autocomplete="current-password" required :disabled="loading" />
      </div>
      <div class="input-group">
        <label for="deactivate-confirm">Escribe DESACTIVAR para confirmar</label>
        <input id="deactivate-confirm" v-model="confirmText" type="text" autocomplete="off" required :disabled="loading" />
      </div>
      <button type="submit" class="btn btn-danger" :disabled="loading">{{ loading ? 'Desactivando...' : 'Desactivar cuenta' }}</button>
    </form>
  </section>
</template>
