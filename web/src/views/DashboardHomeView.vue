<script setup lang="ts">
import { useSession } from '../composables/useSession';
import AdminHomeView from './AdminHomeView.vue';
import TutorHomeView from './TutorHomeView.vue';
import StudentHomeView from './StudentHomeView.vue';

const { user } = useSession();
</script>

<template>
  <AdminHomeView v-if="user?.role === 'admin'" />
  <TutorHomeView v-else-if="user?.role === 'tutor'" />
  <StudentHomeView v-else />
</template>
