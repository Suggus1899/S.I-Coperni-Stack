<script setup lang="ts">
import { RouterLink } from 'vue-router';
</script>

<template>
  <section class="role-denied" role="status">
    <p class="eyebrow">ACCESO POR ROL</p>
    <h1>Esta vista no está disponible para tu cuenta</h1>
    <p>Vuelve a tu espacio de trabajo para continuar.</p>
    <RouterLink class="btn btn-primary" to="/dashboard">Ir a mi inicio</RouterLink>
  </section>
</template>
