<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { RouterLink, RouterView, useRoute } from 'vue-router';
import logo from '../assets/logo.jpg';
import ThemeToggle from './ThemeToggle.vue';
import '../styles/Navigation.css';

const route = useRoute();
const open = ref(false);
const menuRef = ref<HTMLElement | null>(null);
const toggleRef = ref<HTMLButtonElement | null>(null);

watch(() => route.path, () => { open.value = false; });
watch(open, async (isOpen) => {
  if (isOpen) {
    await nextTick();
    menuRef.value?.querySelector<HTMLElement>('a[href]')?.focus();
  }
});

const onEscape = (event: KeyboardEvent) => {
  if (!open.value || event.key !== 'Escape') return;
  open.value = false;
  toggleRef.value?.focus();
};

const trapFocus = (event: KeyboardEvent) => {
  if (!open.value || event.key !== 'Tab') return;
  const focusable = Array.from(menuRef.value?.querySelectorAll<HTMLElement>('a[href], button:not(:disabled)') ?? []);
  const first = focusable[0];
  const last = focusable.at(-1);
  if (event.shiftKey && document.activeElement === first) {
    event.preventDefault();
    last?.focus();
  } else if (!event.shiftKey && document.activeElement === last) {
    event.preventDefault();
    first?.focus();
  }
};

onMounted(() => window.addEventListener('keydown', onEscape));
onBeforeUnmount(() => window.removeEventListener('keydown', onEscape));
</script>

<template>
  <nav class="navbar-copernico" aria-label="Navegación del sitio">
    <div class="nav-container">
      <RouterLink class="navbar-brand-copernico" to="/" aria-label="Copérnico, inicio" @click="open = false">
        <img :src="logo" alt="" class="navbar-logo" />
        <span class="navbar-brand-text">Copérnico</span>
      </RouterLink>

      <button
        ref="toggleRef"
        class="navbar-toggler-custom"
        type="button"
        aria-controls="public-navigation"
        :aria-expanded="open"
        :aria-label="open ? 'Cerrar menú' : 'Abrir menú'"
        @click="open = !open"
      >
        <span aria-hidden="true">{{ open ? '×' : '☰' }}</span>
      </button>

      <button v-if="open" class="navbar-backdrop" type="button" aria-label="Cerrar menú" @click="open = false" />
      <div id="public-navigation" ref="menuRef" class="navbar-menu" :class="{ 'is-open': open }" @keydown="trapFocus">
        <div class="navbar-nav-copernico">
          <RouterLink class="nav-link-copernico" :class="{ active: route.path === '/' || route.path === '/home' }" to="/" @click="open = false">
            Inicio
          </RouterLink>
        </div>
        <div class="navbar-actions">
          <ThemeToggle />
          <RouterLink to="/login" class="btn-nav-login" @click="open = false">Acceder</RouterLink>
          <RouterLink to="/signup" class="btn-nav-signup" @click="open = false">Crear cuenta</RouterLink>
        </div>
      </div>
    </div>
  </nav>
  <RouterView />
</template>
