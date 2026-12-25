<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue';
import type { ApiResponse, Pagination } from '../types/api';
import type { User } from '../types/auth';
import apiClient from '../services/axiosConfig';
import { getApiErrorMessage } from '../services/apiError';
import '../styles/AdminHome.css';

const roleLabels: Record<User['role'], string> = { admin: 'Administrador', student: 'Estudiante', tutor: 'Tutor' };
const statusLabels: Record<User['status'], string> = { active: 'Activa', inactive: 'Inactiva', suspended: 'Suspendida', deleted: 'Eliminada' };

const users = ref<User[]>([]);
const role = ref('');
const status = ref('');
const page = ref(1);
const pagination = ref<Pagination>({ page: 1, limit: 20, total: 0, pages: 0 });
const loading = ref(true);
const error = ref('');
const reload = ref(0);
let controller: AbortController | null = null;

const load = async () => {
  controller?.abort();
  controller = new AbortController();
  loading.value = true;
  error.value = '';
  try {
    const { data } = await apiClient.get<ApiResponse<User[]> & { pagination: Pagination }>('/users', {
      params: { page: page.value, limit: 20, ...(role.value && { role: role.value }), ...(status.value && { status: status.value }) },
      signal: controller.signal,
    });
    users.value = data.data;
    pagination.value = data.pagination;
  } catch (failure) {
    if (!controller.signal.aborted) error.value = getApiErrorMessage(failure, 'No se pudieron cargar las cuentas.');
  } finally {
    if (!controller.signal.aborted) loading.value = false;
  }
};

watch([page, role, status, reload], () => void load(), { immediate: true });
onBeforeUnmount(() => controller?.abort());
</script>

<template>
  <section class="admin-home" aria-labelledby="admin-title">
    <header><p class="eyebrow">Administración</p><h1 id="admin-title">Cuentas de la comunidad</h1><p>Consulta las cuentas registradas y su estado.</p></header>
    <div class="admin-home__filters">
      <label>Rol
        <select v-model="role" @change="page = 1">
          <option value="">Todos los roles</option><option value="student">Estudiantes</option><option value="tutor">Tutores</option><option value="admin">Administradores</option>
        </select>
      </label>
      <label>Estado
        <select v-model="status" @change="page = 1">
          <option value="">Todos los estados</option><option value="active">Activas</option><option value="inactive">Inactivas</option><option value="suspended">Suspendidas</option>
        </select>
      </label>
      <button class="btn btn-outline" type="button" :disabled="loading" @click="reload++">Actualizar</button>
    </div>
    <p v-if="loading" role="status">Cargando cuentas…</p>
    <p v-else-if="error" role="alert">{{ error }} <button type="button" @click="reload++">Reintentar</button></p>
    <template v-else>
      <p role="status">{{ pagination.total }} cuenta(s) con los filtros seleccionados.</p>
      <div v-if="users.length" class="admin-home__table">
        <table>
          <caption>Cuentas registradas</caption>
          <thead><tr><th scope="col">Nombre</th><th scope="col">Correo</th><th scope="col">Rol</th><th scope="col">Estado</th></tr></thead>
          <tbody>
            <tr v-for="u in users" :key="u._id">
              <td>{{ [u.personalInfo?.firstName, u.personalInfo?.lastName].filter(Boolean).join(' ') || 'Sin nombre' }}</td>
              <td>{{ u.email }}</td><td>{{ roleLabels[u.role] }}</td><td>{{ statusLabels[u.status] }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-else>No hay cuentas con estos filtros.</p>
      <nav class="admin-home__pagination" aria-label="Páginas de cuentas">
        <button type="button" class="btn btn-outline" :disabled="page <= 1" @click="page--">Anterior</button>
        <span>Página {{ page }} de {{ Math.max(1, pagination.pages) }}</span>
        <button type="button" class="btn btn-outline" :disabled="page >= pagination.pages" @click="page++">Siguiente</button>
      </nav>
    </template>
  </section>
</template>
