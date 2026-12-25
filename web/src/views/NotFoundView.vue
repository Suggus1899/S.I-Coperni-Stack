<script setup lang="ts">
import { RouterLink } from 'vue-router';
import ThemeToggle from '../components/ThemeToggle.vue';
</script>

<template>
  <main class="not-found">
    <ThemeToggle />
    <p class="eyebrow">COPÉRNICO</p>
    <h1>No encontramos esta página</h1>
    <p>La dirección puede haber cambiado o no estar disponible.</p>
    <RouterLink class="btn btn-primary" to="/">Volver al inicio</RouterLink>
  </main>
</template>
