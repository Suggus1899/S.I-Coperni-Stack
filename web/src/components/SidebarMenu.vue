<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { RouterLink, useRoute, useRouter } from 'vue-router';
import type { Pagination } from '../types/api';
import type { UserRole } from '../types/auth';
import apiClient from '../services/axiosConfig';
import { usePolling } from '../composables/usePolling';
import { useSession } from '../composables/useSession';
import logo from '../assets/logo.jpg';
import iconCursos from '../assets/course.png';
import iconVideos from '../assets/videos.png';
import iconTutores from '../assets/tutors.png';
import iconAsesoria from '../assets/asesorias.png';
import iconNotas from '../assets/notas.png';
import iconPerfil from '../assets/profile.png';
import iconConfig from '../assets/settings.png';
import iconLogout from '../assets/logout.png';
import '../styles/SidebarMenu.css';

const props = defineProps<{ userRole: UserRole; userName: string; open: boolean }>();
const emit = defineEmits<{ close: [] }>();

type MenuItem = { path: string; icon: string; label: string };

const studentItems: MenuItem[] = [
  { path: '/dashboard', icon: iconPerfil, label: 'Inicio' },
  { path: '/dashboard/cursos', icon: iconCursos, label: 'Mis tutorías' },
  { path: '/dashboard/videos', icon: iconVideos, label: 'Mi aprendizaje' },
  { path: '/dashboard/progreso-videos', icon: iconConfig, label: 'Mi progreso' },
  { path: '/dashboard/tutores', icon: iconTutores, label: 'Encontrar tutor' },
  { path: '/dashboard/notas', icon: iconNotas, label: 'Mis notas' },
  { path: '/dashboard/mensajes', icon: iconAsesoria, label: 'Mensajes' },
];

const tutorItems: MenuItem[] = [
  { path: '/dashboard', icon: iconPerfil, label: 'Inicio' },
  { path: '/dashboard/agenda', icon: iconAsesoria, label: 'Agenda' },
  { path: '/dashboard/cursos-tutor', icon: iconCursos, label: 'Mis tutorías' },
  { path: '/dashboard/estudiantes', icon: iconTutores, label: 'Mis estudiantes' },
  { path: '/dashboard/videos-tutor', icon: iconVideos, label: 'Videos de clases' },
  { path: '/dashboard/progreso', icon: iconConfig, label: 'Progreso' },
  { path: '/dashboard/notificaciones', icon: iconAsesoria, label: 'Notificaciones' },
  { path: '/dashboard/mensajes-tutor', icon: iconNotas, label: 'Mensajes' },
];

const adminItems: MenuItem[] = [
  { path: '/dashboard', icon: iconConfig, label: 'Administración' },
  { path: '/dashboard/perfil', icon: iconPerfil, label: 'Mi perfil' },
];

const route = useRoute();
const router = useRouter();
const { signOutSession } = useSession();
const navRef = ref<HTMLElement | null>(null);
const unreadCount = ref(0);

const isTutor = computed(() => props.userRole === 'tutor');
const items = computed(() => (props.userRole === 'admin' ? adminItems : isTutor.value ? tutorItems : studentItems));
const roleLabel = computed(() => (props.userRole === 'tutor' ? 'Tutor' : props.userRole === 'admin' ? 'Administrador' : 'Estudiante'));
const profileLink = computed(() => (props.userRole === 'tutor' ? '/dashboard/perfil-tutor' : '/dashboard/perfil'));
const initials = computed(() =>
  props.userName.split(/[\s@.]+/).filter(Boolean).slice(0, 2).map((p) => p[0]).join('').toUpperCase() || 'C',
);

const isActive = (path: string) => (path === '/dashboard' ? route.path === path || route.path === `${path}/` : route.path === path);
const badgeCount = (label: string) => (label === 'Mensajes' && props.userRole === 'student' ? unreadCount.value : label === 'Notificaciones' && isTutor.value ? unreadCount.value : 0);

const fetchUnreadCount = async () => {
  if (props.userRole === 'admin') return;
  try {
    if (isTutor.value) {
      const res = await apiClient.get<{ success: boolean; data: { unreadCount: number } }>('/notifications/unread-count');
      unreadCount.value = res.data.data?.unreadCount ?? 0;
      return;
    }
    const res = await apiClient.get<{ success: boolean; pagination: Pagination }>('/notifications', {
      params: { type: 'message_received', read: false, limit: 1 },
    });
    unreadCount.value = res.data.pagination?.total ?? 0;
  } catch {
    // Informativo: no interrumpe la navegación.
  }
};

usePolling(fetchUnreadCount, 30000);

const onMessagesRead = () => void fetchUnreadCount();
onMounted(() => window.addEventListener('messagesRead', onMessagesRead));
onBeforeUnmount(() => window.removeEventListener('messagesRead', onMessagesRead));

watch(() => route.path, (path) => {
  if (path !== '/dashboard/mensajes' && path !== '/dashboard/mensajes-tutor') void fetchUnreadCount();
});
watch(() => props.open, async (isOpen) => {
  if (isOpen) {
    await nextTick();
    navRef.value?.querySelector<HTMLElement>('a[href], button:not(:disabled)')?.focus();
  }
});

const handleKeyDown = (event: KeyboardEvent) => {
  if (!props.open || event.key !== 'Tab') return;
  const focusable = Array.from(navRef.value?.querySelectorAll<HTMLElement>('a[href], button:not(:disabled)') ?? []);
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

const handleLogout = async () => {
  await signOutSession();
  await router.replace('/login');
};
</script>

<template>
  <nav id="primary-sidebar" ref="navRef" class="sidebar-menu" :class="{ 'is-open': open }" aria-label="Navegación principal" @keydown="handleKeyDown">
    <div class="sidebar-menu__brand-row">
      <RouterLink to="/dashboard" class="sidebar-logo-container" aria-label="Copérnico, inicio" @click="emit('close')">
        <img :src="logo" alt="" class="sidebar-logo" />
        <span>Copérnico</span>
      </RouterLink>
      <button class="sidebar-menu__close" type="button" aria-label="Cerrar menú" @click="emit('close')">×</button>
    </div>

    <p class="sidebar-menu__section-label">MI ESPACIO</p>
    <ul class="menu-list">
      <li v-for="item in items" :key="item.path">
        <RouterLink :to="item.path" class="menu-link" :class="{ active: isActive(item.path) }" :aria-current="isActive(item.path) ? 'page' : undefined" @click="emit('close')">
          <img :src="item.icon" alt="" class="menu-icon-img" />
          <span class="menu-label">{{ item.label }}</span>
          <span v-if="badgeCount(item.label) > 0" class="notification-badge" :aria-label="`${badgeCount(item.label)} sin leer`">
            {{ badgeCount(item.label) > 9 && !isTutor ? '9+' : badgeCount(item.label) > 99 ? '99+' : badgeCount(item.label) }}
          </span>
        </RouterLink>
      </li>
      <li class="menu-list__logout">
        <button type="button" class="menu-link logout" @click="handleLogout">
          <img :src="iconLogout" alt="" class="menu-icon-img" />
          <span class="menu-label">Salir</span>
        </button>
      </li>
    </ul>

    <div class="sidebar-menu__bottom">
      <p class="sidebar-menu__quote">El conocimiento<br />nos mueve.</p>
      <RouterLink :to="profileLink" class="sidebar-user" @click="emit('close')">
        <span class="sidebar-user__initials" aria-hidden="true">{{ initials }}</span>
        <span class="sidebar-user__copy"><strong>{{ userName }}</strong><small>{{ roleLabel }}</small></span>
        <span class="sidebar-user__arrow" aria-hidden="true">›</span>
      </RouterLink>
    </div>
  </nav>
</template>
