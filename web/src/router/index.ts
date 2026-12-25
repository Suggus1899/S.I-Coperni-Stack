import { createRouter, createWebHistory } from 'vue-router';
import type { UserRole } from '../types/auth';
import { checkSession, setSessionUser, useSession } from '../composables/useSession';
import { setUnauthorizedHandler } from '../services/axiosConfig';
import PublicLayout from '../components/PublicLayout.vue';
import AppShell from '../components/AppShell.vue';
import HomepageView from '../views/HomepageView.vue';
import LoginView from '../views/LoginView.vue';
import SignupView from '../views/SignupView.vue';
import DashboardHomeView from '../views/DashboardHomeView.vue';
import ChangeEmailView from '../views/ChangeEmailView.vue';
import ChangePasswordView from '../views/ChangePasswordView.vue';
import RoleDeniedView from '../views/RoleDeniedView.vue';
import NotFoundView from '../views/NotFoundView.vue';
import MyCoursesView from '../views/MyCoursesView.vue';
import VideosListView from '../views/VideosListView.vue';
import VideoProgressDashboardView from '../views/VideoProgressDashboardView.vue';
import TutorsView from '../views/TutorsView.vue';
import NotesListView from '../views/NotesListView.vue';
import UserProfileView from '../views/UserProfileView.vue';
import TutorCoursesView from '../views/TutorCoursesView.vue';
import TutorStudentsView from '../views/TutorStudentsView.vue';
import TutorAgendaView from '../views/TutorAgendaView.vue';
import TutorVideosView from '../views/TutorVideosView.vue';
import TutorProgressView from '../views/TutorProgressView.vue';
import TutorNotificationsView from '../views/TutorNotificationsView.vue';
import TutorProfileView from '../views/TutorProfileView.vue';
import MessagesView from '../views/MessagesView.vue';

declare module 'vue-router' {
  interface RouteMeta {
    requiresAuth?: boolean;
    roles?: UserRole[];
  }
}

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: '/',
      component: PublicLayout,
      children: [
        { path: '', component: HomepageView },
        { path: 'home', component: HomepageView },
        { path: 'login', component: LoginView },
        { path: 'signup', component: SignupView },
      ],
    },
    {
      path: '/dashboard',
      component: AppShell,
      meta: { requiresAuth: true },
      children: [
        { path: '', component: DashboardHomeView },
        { path: 'mensajes', component: MessagesView, meta: { roles: ['student', 'tutor'] } },
        { path: 'cursos', component: MyCoursesView, meta: { roles: ['student'] } },
        { path: 'videos', component: VideosListView, meta: { roles: ['student'] } },
        { path: 'progreso-videos', component: VideoProgressDashboardView, meta: { roles: ['student'] } },
        { path: 'tutores', component: TutorsView, meta: { roles: ['student'] } },
        { path: 'notas', component: NotesListView, meta: { roles: ['student'] } },
        { path: 'perfil', component: UserProfileView, meta: { roles: ['student', 'admin'] } },
        { path: 'cursos-tutor', component: TutorCoursesView, meta: { roles: ['tutor'] } },
        { path: 'estudiantes', component: TutorStudentsView, meta: { roles: ['tutor'] } },
        { path: 'agenda', component: TutorAgendaView, meta: { roles: ['tutor'] } },
        { path: 'videos-tutor', component: TutorVideosView, meta: { roles: ['tutor'] } },
        { path: 'progreso', component: TutorProgressView, meta: { roles: ['tutor'] } },
        { path: 'mensajes-tutor', component: MessagesView, meta: { roles: ['tutor'] } },
        { path: 'notificaciones', component: TutorNotificationsView, meta: { roles: ['tutor'] } },
        { path: 'perfil-tutor', component: TutorProfileView, meta: { roles: ['tutor'] } },
        { path: 'acceso-denegado', component: RoleDeniedView },
      ],
    },
    { path: '/account/change-email', component: ChangeEmailView, meta: { requiresAuth: true } },
    { path: '/account/change-password', component: ChangePasswordView, meta: { requiresAuth: true } },
    { path: '/:pathMatch(.*)*', component: NotFoundView },
  ],
});

setUnauthorizedHandler(() => {
  setSessionUser(null);
  if (router.currentRoute.value.path !== '/login' && router.currentRoute.value.path !== '/signup') {
    void router.replace('/login');
  }
});

router.beforeEach(async (to) => {
  if (!to.meta.requiresAuth) return true;
  const sessionStatus = await checkSession();
  if (sessionStatus === 'anonymous') return { path: '/login', replace: true };
  if (sessionStatus === 'error') return true;
  const { user } = useSession();
  if (to.meta.roles && user.value && !to.meta.roles.includes(user.value.role)) {
    return { path: '/dashboard/acceso-denegado', replace: true };
  }
  return true;
});

export default router;
