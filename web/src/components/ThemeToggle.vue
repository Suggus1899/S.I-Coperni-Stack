<script setup lang="ts">
import { useTheme } from '../composables/useTheme';

const { theme, toggleTheme } = useTheme();
</script>

<template>
  <button type="button" class="theme-toggle" @click="toggleTheme">
    {{ theme === 'dark' ? 'Activar modo claro' : 'Activar modo oscuro' }}
  </button>
</template>
