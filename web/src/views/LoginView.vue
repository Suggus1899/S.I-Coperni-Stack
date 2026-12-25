<script setup lang="ts">
import { ref } from 'vue';
import { RouterLink, useRoute, useRouter } from 'vue-router';
import apiClient from '../services/axiosConfig';
import { getApiErrorMessage } from '../services/apiError';
import { setSessionUser } from '../composables/useSession';
import type { ApiResponse } from '../types/api';
import type { User } from '../types/auth';
import '../styles/AuthPages.css';

const route = useRoute();
const router = useRouter();
const registeredEmail = typeof route.query.email === 'string' ? route.query.email : '';
const email = ref(registeredEmail);
const password = ref('');
const error = ref('');
const loading = ref(false);

const handleSubmit = async () => {
  loading.value = true;
  error.value = '';
  try {
    const res = await apiClient.post<ApiResponse<User>>('/auth/signin', { email: email.value, password: password.value });
    setSessionUser(res.data.data);
    await router.push('/dashboard');
  } catch (err) {
    error.value = getApiErrorMessage(err, 'No se pudo iniciar sesión. Inténtalo de nuevo.');
    loading.value = false;
  }
};
</script>

<template>
  <div class="login-container">
    <div class="login-box">
      <h2>Iniciar Sesión</h2>
      <p>Bienvenido de nuevo, ¡inicia sesión en tu cuenta!</p>
      <div v-if="registeredEmail && !error" class="alert alert-success" role="alert">
        ¡Cuenta creada exitosamente! Por favor, inicia sesión con tus credenciales.
      </div>
      <div v-if="error" class="alert alert-danger" role="alert">{{ error }}</div>
      <form @submit.prevent="handleSubmit">
        <div class="input-group">
          <label for="email">Correo Electrónico</label>
          <input id="email" v-model="email" type="email" autocomplete="email" placeholder="Ingresa tu correo electrónico" required :disabled="loading" @input="error = ''" />
        </div>
        <div class="input-group">
          <label for="password">Contraseña</label>
          <input id="password" v-model="password" type="password" autocomplete="current-password" placeholder="Ingresa tu contraseña" required :disabled="loading" @input="error = ''" />
        </div>
        <button type="submit" class="sign-in-btn" :disabled="loading">{{ loading ? 'Iniciando sesión...' : 'Iniciar Sesión' }}</button>
      </form>
      <p class="signup-link">¿No tienes una cuenta? <RouterLink to="/signup">Regístrate ahora</RouterLink></p>
    </div>
  </div>
</template>
