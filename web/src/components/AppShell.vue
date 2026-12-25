<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { RouterLink, RouterView, useRoute } from 'vue-router';
import { useSession } from '../composables/useSession';
import SidebarMenu from './SidebarMenu.vue';
import ThemeToggle from './ThemeToggle.vue';
import '../styles/Dashboard.css';

const route = useRoute();
const { user, status, progressNotice } = useSession();
const mobileMenuOpen = ref(false);
const menuButtonRef = ref<HTMLButtonElement | null>(null);

const displayName = computed(() => {
  if (!user.value) return '';
  const name = [user.value.personalInfo?.firstName, user.value.personalInfo?.lastName].filter(Boolean).join(' ').trim();
  return name || user.value.email;
});
const initials = computed(() =>
  displayName.value.split(/[\s@.]+/).filter(Boolean).slice(0, 2).map((p) => p[0]).join('').toUpperCase() || 'C',
);
const profilePath = computed(() => (user.value?.role === 'tutor' ? '/dashboard/perfil-tutor' : '/dashboard/perfil'));
const pageLabel = computed(() => {
  const p = route.path;
  if (p === '/dashboard' || p === '/dashboard/') return 'Inicio';
  if (p.includes('mensajes')) return 'Mensajes';
  if (p.includes('perfil')) return 'Perfil';
  if (p.includes('cursos')) return 'Mis tutorías';
  if (p.includes('videos')) return 'Clases';
  if (p.includes('tutores')) return 'Encontrar tutor';
  if (p.includes('estudiantes')) return 'Mis estudiantes';
  if (p.includes('agenda')) return 'Agenda';
  if (p.includes('notas')) return 'Mis notas';
  if (p.includes('progreso')) return 'Progreso';
  if (p.includes('notificaciones')) return 'Notificaciones';
  return 'Mi espacio';
});
const todayLabel = computed(() => new Date().toLocaleDateString('es-ES', { weekday: 'long', day: 'numeric', month: 'short' }));

const closeMenu = () => {
  mobileMenuOpen.value = false;
  requestAnimationFrame(() => menuButtonRef.value?.focus());
};

const onEscape = (event: KeyboardEvent) => {
  if (mobileMenuOpen.value && event.key === 'Escape') closeMenu();
};

watch(() => route.path, () => {
  mobileMenuOpen.value = false;
  window.scrollTo({ top: 0, behavior: 'instant' });
  requestAnimationFrame(() => document.getElementById('main-content')?.focus({ preventScroll: true }));
});

onMounted(() => window.addEventListener('keydown', onEscape));
onBeforeUnmount(() => window.removeEventListener('keydown', onEscape));
</script>

<template>
  <p v-if="status === 'checking'" class="session-message" role="status">Comprobando sesión…</p>
  <p v-else-if="status === 'error'" class="session-message" role="alert">
    No se pudo comprobar tu sesión. Recarga la página para intentarlo de nuevo.
  </p>
  <div v-else-if="user" class="dashboard-shell">
    <button v-if="mobileMenuOpen" class="dashboard-backdrop" type="button" aria-label="Cerrar menú" @click="closeMenu" />
    <SidebarMenu :user-role="user.role" :user-name="displayName" :open="mobileMenuOpen" @close="closeMenu" />
    <div class="dashboard-content">
      <header class="dashboard-topbar">
        <button
          ref="menuButtonRef"
          class="dashboard-menu-toggle"
          type="button"
          :aria-label="mobileMenuOpen ? 'Cerrar menú' : 'Abrir menú'"
          aria-controls="primary-sidebar"
          :aria-expanded="mobileMenuOpen"
          @click="mobileMenuOpen = !mobileMenuOpen"
        >
          <span aria-hidden="true">☰</span>
        </button>
        <div class="dashboard-breadcrumb"><span>Mi espacio</span><span aria-hidden="true">›</span><strong>{{ pageLabel }}</strong></div>
        <div class="dashboard-topbar__actions">
          <ThemeToggle />
          <time :datetime="new Date().toISOString()">{{ todayLabel }}</time>
          <RouterLink class="dashboard-user-initials" :to="profilePath" :aria-label="`Ver perfil de ${displayName}`">{{ initials }}</RouterLink>
        </div>
      </header>
      <p v-if="progressNotice" class="session-message" role="status">{{ progressNotice }}</p>
      <main id="main-content" class="dashboard-main" tabindex="-1">
        <RouterView />
      </main>
      <footer class="dashboard-footer"><span>Copérnico · El conocimiento nos mueve.</span></footer>
    </div>
  </div>
</template>
