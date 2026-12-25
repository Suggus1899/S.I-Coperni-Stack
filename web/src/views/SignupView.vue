<script setup lang="ts">
import { computed, ref } from 'vue';
import { RouterLink, useRouter } from 'vue-router';
import type { SignupRequest } from '../types/auth';
import apiClient from '../services/axiosConfig';
import { getApiErrorMessage } from '../services/apiError';
import '../styles/AuthPages.css';

const PASSWORD_RULE = /^(?=.*[a-z])(?=.*[A-Z])(?=.*\d).{8,}$/;
const ACCOUNT_TYPES: { role: SignupRequest['role']; icon: string; title: string; description: string }[] = [
  { role: 'student', icon: 'E', title: 'Estudiante', description: 'Acceso a cursos, tutores y materiales educativos' },
  { role: 'tutor', icon: 'T', title: 'Tutor', description: 'Ofrece tutorías, comparte conocimientos y proporciona asesorías especializadas' },
];

const router = useRouter();
const role = ref<SignupRequest['role'] | ''>('');
const fullname = ref('');
const studentId = ref('');
const specialties = ref('');
const email = ref('');
const confirmEmail = ref('');
const password = ref('');
const confirmPassword = ref('');
const error = ref('');
const loading = ref(false);

const emailMismatch = computed(() => confirmEmail.value !== '' && email.value !== confirmEmail.value);
const passwordMismatch = computed(() => confirmPassword.value !== '' && password.value !== confirmPassword.value);

const onSubmit = async () => {
  error.value = '';
  if (!role.value) { error.value = 'Selecciona un tipo de cuenta.'; return; }
  if (emailMismatch.value) { error.value = 'Los correos no coinciden.'; return; }
  if (passwordMismatch.value) { error.value = 'Las contraseñas no coinciden.'; return; }
  if (!PASSWORD_RULE.test(password.value)) {
    error.value = 'La contraseña debe tener al menos 8 caracteres e incluir mayúsculas, minúsculas y números.';
    return;
  }
  const [firstName = '', ...rest] = fullname.value.trim().replace(/\s+/g, ' ').split(' ');
  const payload: SignupRequest = {
    email: email.value.trim(),
    password: password.value,
    role: role.value,
    personalInfo: { firstName, lastName: rest.join(' ') },
  };
  if (role.value === 'student') payload.studentProfile = { studentId: studentId.value.trim() };
  else payload.tutorProfile = { specialties: specialties.value.split(',').map((s) => s.trim()).filter(Boolean) };

  loading.value = true;
  try {
    await apiClient.post('/auth/signup', payload);
    await router.replace(`/login?email=${encodeURIComponent(payload.email)}`);
  } catch (err) {
    error.value = getApiErrorMessage(err, 'No se pudo crear la cuenta. Inténtalo de nuevo.');
    loading.value = false;
  }
};
</script>

<template>
  <div class="signup-container">
    <div class="signup-card">
      <div class="signup-header">
        <h2>Crear Cuenta</h2>
        <p>Únete a Copérnico y aprende en comunidad.</p>
      </div>
      <div v-if="error" class="alert alert-danger" role="alert">{{ error }}</div>

      <form @submit.prevent="onSubmit">
        <div class="account-type-section">
          <h3 id="account-type-label">¿Qué tipo de cuenta deseas crear?</h3>
          <div class="account-type-cards" role="radiogroup" aria-labelledby="account-type-label">
            <div
              v-for="t in ACCOUNT_TYPES"
              :key="t.role"
              role="radio"
              :aria-checked="role === t.role"
              tabindex="0"
              class="account-type-card"
              :class="{ selected: role === t.role }"
              @click="role = t.role"
              @keydown.enter.prevent="role = t.role"
              @keydown.space.prevent="role = t.role"
            >
              <div class="card-icon">{{ t.icon }}</div>
              <div class="card-content"><h4>{{ t.title }}</h4><p>{{ t.description }}</p></div>
              <div class="card-radio" :class="{ checked: role === t.role }"><div class="radio-dot" /></div>
            </div>
          </div>
        </div>

        <div class="form-section">
          <h3>Información Personal</h3>
          <div class="form-grid">
            <div class="input-group">
              <label for="fullname">Nombre Completo</label>
              <input id="fullname" v-model="fullname" type="text" autocomplete="name" placeholder="Ingresa tu nombre completo" required :disabled="loading" />
            </div>
            <div v-if="role === 'student'" class="input-group">
              <label for="studentId">ID estudiantil</label>
              <input id="studentId" v-model="studentId" type="text" maxlength="30" placeholder="Ej. 2024-0001" required :disabled="loading" />
            </div>
            <div v-if="role === 'tutor'" class="input-group">
              <label for="specialties">Especialidades</label>
              <input id="specialties" v-model="specialties" type="text" placeholder="Separadas por comas, p. ej. Matemáticas, Física" required :disabled="loading" />
            </div>
          </div>
        </div>

        <div class="form-section">
          <h3>Información de Acceso</h3>
          <div class="input-group">
            <label for="email">Correo Electrónico</label>
            <input id="email" v-model="email" type="email" autocomplete="email" placeholder="tu@email.com" required :disabled="loading" />
          </div>
          <div class="input-group">
            <label for="confirmemail">Confirmar Correo Electrónico</label>
            <input id="confirmemail" v-model="confirmEmail" type="email" autocomplete="email" placeholder="Confirma tu correo electrónico" required :disabled="loading" :class="{ 'input-error': emailMismatch }" />
            <span v-if="emailMismatch" class="error-message">Los correos no coinciden</span>
          </div>
        </div>

        <div class="form-section">
          <h3>Seguridad</h3>
          <div class="input-group">
            <label for="password">Contraseña</label>
            <input id="password" v-model="password" type="password" autocomplete="new-password" minlength="8" placeholder="Crea una contraseña segura" required :disabled="loading" />
            <div class="password-requirements">
              <small class="help-text"><span class="req-icon">✓</span> Al menos 8 caracteres</small>
              <small class="help-text"><span class="req-icon">✓</span> Una letra mayúscula</small>
              <small class="help-text"><span class="req-icon">✓</span> Una letra minúscula</small>
              <small class="help-text"><span class="req-icon">✓</span> Un número</small>
            </div>
          </div>
          <div class="input-group">
            <label for="confirmPassword">Confirmar Contraseña</label>
            <input id="confirmPassword" v-model="confirmPassword" type="password" autocomplete="new-password" minlength="8" placeholder="Repite tu contraseña" required :disabled="loading" :class="{ 'input-error': passwordMismatch }" />
            <span v-if="passwordMismatch" class="error-message">Las contraseñas no coinciden</span>
          </div>
        </div>

        <div class="form-actions">
          <button type="submit" class="signup-btn" :disabled="loading">{{ loading ? 'Creando cuenta...' : 'Crear Mi Cuenta' }}</button>
        </div>
      </form>
      <div class="signup-footer"><p>¿Ya tienes una cuenta? <RouterLink to="/login">Inicia sesión</RouterLink></p></div>
    </div>
  </div>
</template>
