<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue';
import { useRouter } from 'vue-router';
import type { ApiResponse } from '../types/api';
import type { CourseSummary } from '../types/appointments';
import type { TutorDirectoryEntry } from '../types/auth';
import apiClient from '../services/axiosConfig';
import { getApiErrorMessage } from '../services/apiError';
import '../styles/Tutors.css';

const router = useRouter();
const tutors = ref<TutorDirectoryEntry[]>([]);
const loading = ref(true);
const error = ref('');
const searchTerm = ref('');
const selectedTutorId = ref<string | null>(null);
const showModal = ref(false);
const selectedEducator = ref<TutorDirectoryEntry | null>(null);
const courses = ref<CourseSummary[]>([]);
const coursesError = ref('');
const submitting = ref(false);
const requestFeedback = ref<{ type: 'success' | 'error'; message: string } | null>(null);
const form = reactive({ tutorId: '', courseId: '', topic: '', date: '', time: '', durationMinutes: 60 });

const localToday = () => {
  const now = new Date();
  now.setMinutes(now.getMinutes() - now.getTimezoneOffset());
  return now.toISOString().slice(0, 10);
};

const fetchTutors = async () => {
  loading.value = true;
  error.value = '';
  try {
    const res = await apiClient.get<ApiResponse<TutorDirectoryEntry[]>>('/users/available-educators', { params: { role: 'tutor', limit: 100 } });
    tutors.value = res.data.data || [];
  } catch {
    error.value = 'No se pudieron cargar los tutores disponibles';
  } finally {
    loading.value = false;
  }
};

const filtered = computed(() => {
  const q = searchTerm.value.toLowerCase();
  if (!q) return tutors.value;
  return tutors.value.filter((t) =>
    `${t.personalInfo?.firstName} ${t.personalInfo?.lastName}`.toLowerCase().includes(q) ||
    (t.personalInfo?.email || t.email).toLowerCase().includes(q) ||
    (t.tutorProfile?.specialties || []).some((s) => s.toLowerCase().includes(q)) ||
    (t.academicProfile?.skills || []).some((s) => s.toLowerCase().includes(q)),
  );
});

const openRequest = async (tutor: TutorDirectoryEntry) => {
  requestFeedback.value = null;
  selectedEducator.value = tutor;
  Object.assign(form, { tutorId: tutor._id, courseId: '', topic: '', date: '', time: '', durationMinutes: 60 });
  courses.value = [];
  coursesError.value = '';
  showModal.value = true;
  try {
    const res = await apiClient.get<ApiResponse<CourseSummary[]>>(`/appointments/tutors/${tutor._id}/courses`);
    courses.value = res.data.data || [];
  } catch (err) {
    coursesError.value = getApiErrorMessage(err, 'No se pudieron cargar los cursos del tutor');
  }
};

const submitRequest = async () => {
  if (submitting.value) return;
  submitting.value = true;
  try {
    const startsAt = new Date(`${form.date}T${form.time}`);
    await apiClient.post('/appointments', {
      tutorId: form.tutorId,
      courseId: form.courseId,
      startsAt: startsAt.toISOString(),
      durationMinutes: Number(form.durationMinutes),
      ...(form.topic.trim() && { topic: form.topic.trim() }),
    });
    requestFeedback.value = { type: 'success', message: 'Solicitud enviada. El tutor deberá confirmarla.' };
    showModal.value = false;
  } catch (err) {
    requestFeedback.value = { type: 'error', message: getApiErrorMessage(err, 'Error al enviar la solicitud. Inténtalo nuevamente.') };
  } finally {
    submitting.value = false;
  }
};

onMounted(() => void fetchTutors());
</script>

<template>
  <div class="tutors-page">
    <header class="tutors-header">
      <h1>Tutores disponibles</h1>
      <p>Encuentra tutores especializados para reforzar tus conocimientos académicos</p>
      <div class="info-banner"><div class="info-icon" aria-hidden="true">i</div><div class="info-content"><strong>Nota:</strong> Solo se muestran tutores disponibles.</div></div>
    </header>

    <section class="tutors-toolbar">
      <div class="tutors-filters"><input v-model="searchTerm" type="text" placeholder="Buscar por nombre, especialidad..." class="tutors-search" aria-label="Buscar tutores" /></div>
      <div class="tutors-stats">
        <div class="stat-item"><span class="stat-number">{{ filtered.length }}</span><span class="stat-label">Tutores encontrados</span></div>
        <div class="stat-item"><span class="stat-number">{{ tutors.length }}</span><span class="stat-label">Tutores disponibles</span></div>
        <div class="stat-item"><span class="stat-number">{{ tutors.filter((t) => t.tutorProfile?.available).length }}</span><span class="stat-label">Disponibles ahora</span></div>
        <div class="stat-item"><span class="stat-number">{{ tutors.reduce((s, t) => s + (t.tutorProfile?.specialties?.length || 0), 0) }}</span><span class="stat-label">Especialidades totales</span></div>
      </div>
    </section>

    <div v-if="error" class="alert alert-danger" role="alert">{{ error }} <button type="button" @click="fetchTutors">Reintentar</button></div>
    <p v-if="!showModal && requestFeedback?.type === 'success'" class="tutors-feedback tutors-feedback--success" role="status">{{ requestFeedback.message }}</p>

    <div v-if="loading" class="loading-container" role="status"><div class="loading-spinner" /><p>Cargando tutores...</p></div>
    <template v-else>
      <div class="educators-grid">
        <div v-for="t in filtered" :key="t._id" class="educator-card">
          <div class="educator-header">
            <div class="educator-avatar">
              <div class="avatar-circle">
                <img v-if="t.personalInfo?.avatar" :src="t.personalInfo.avatar" alt="Avatar" class="avatar-image" />
                <span v-else>{{ t.personalInfo?.firstName?.[0] }}{{ t.personalInfo?.lastName?.[0] }}</span>
              </div>
              <div class="role-badge tutor">Tutor</div>
            </div>
            <div class="educator-info">
              <h3>{{ t.personalInfo?.firstName }} {{ t.personalInfo?.lastName }}</h3>
              <p class="educator-email">{{ t.personalInfo?.email || t.email }}</p>
              <span v-if="t.tutorProfile?.available" class="availability-indicator online">Disponible</span>
              <div v-if="t.tutorProfile?.rating" class="educator-rating">
                <span>Calificación {{ t.tutorProfile.rating }}/5.0</span>
                <span>({{ t.tutorProfile.totalSessions || 0 }} sesiones)</span>
              </div>
            </div>
          </div>

          <div class="educator-details">
            <div v-if="t.tutorProfile?.specialties?.length" class="specialties">
              <h4>Especialidades</h4>
              <div class="specialty-tags">
                <span v-for="(s, i) in t.tutorProfile.specialties.slice(0, 3)" :key="i" class="specialty-tag">{{ s }}</span>
                <span v-if="t.tutorProfile.specialties.length > 3" class="specialty-more">+{{ t.tutorProfile.specialties.length - 3 }} más</span>
              </div>
            </div>
            <div class="educator-stats">
              <div v-if="t.academicProfile?.experienceYears" class="stat-item">
                <span class="stat-label">Experiencia</span>
                <span class="stat-value">{{ t.academicProfile.experienceYears }} años</span>
              </div>
              <div v-if="t.tutorProfile?.totalSessions" class="stat-item">
                <span class="stat-label">Sesiones</span>
                <span class="stat-value">{{ t.tutorProfile.totalSessions }}</span>
              </div>
              <div v-if="t.tutorProfile?.hourlyRate" class="stat-item">
                <span class="stat-label">Tarifa por hora</span>
                <span class="stat-value">${{ t.tutorProfile.hourlyRate }}</span>
              </div>
            </div>
            <div v-if="t.personalInfo?.bio" class="bio">
              <h4>Sobre mí</h4>
              <p>{{ t.personalInfo.bio.length > 120 ? `${t.personalInfo.bio.slice(0, 120)}...` : t.personalInfo.bio }}</p>
            </div>
          </div>

          <div class="educator-actions">
            <button type="button" class="btn btn-secondary" @click="selectedTutorId = selectedTutorId === t._id ? null : t._id">
              {{ selectedTutorId === t._id ? 'Ocultar perfil' : 'Ver perfil' }}
            </button>
            <button type="button" class="btn btn-primary" @click="openRequest(t)">Solicitar tutoría</button>
          </div>

          <div v-if="selectedTutorId === t._id" class="educator-expanded">
            <div class="expanded-content">
              <h4>📋 Información completa del tutor</h4>

              <!-- Teléfono, ciudad y país se omiten intencionalmente: TutorDirectoryProjection no expone esos datos privados. -->
              <div class="personal-info">
                <h5>Información personal</h5>
                <div class="info-grid">
                  <div class="info-item">
                    <span class="info-label">Nombre:</span>
                    <span class="info-value">{{ [t.personalInfo?.firstName, t.personalInfo?.lastName].filter(Boolean).join(' ') || 'No especificado' }}</span>
                  </div>
                  <div class="info-item">
                    <span class="info-label">Email:</span>
                    <span class="info-value">{{ t.personalInfo?.email || t.email || 'No especificado' }}</span>
                  </div>
                </div>
                <div class="bio-full">
                  <h6>Biografía</h6>
                  <p>{{ t.personalInfo?.bio || 'No especificada' }}</p>
                </div>
              </div>

              <div class="academic-info">
                <h5>Información académica</h5>
                <div class="info-grid">
                  <div class="info-item">
                    <span class="info-label">Especialización:</span>
                    <span class="info-value">{{ t.personalInfo?.specialty || 'No especificada' }}</span>
                  </div>
                  <div class="info-item">
                    <span class="info-label">Títulos y Grados:</span>
                    <span class="info-value">{{ t.personalInfo?.degrees || 'No especificados' }}</span>
                  </div>
                  <div class="info-item">
                    <span class="info-label">Experiencia Docente:</span>
                    <span class="info-value">{{ t.personalInfo?.experience || 'No especificada' }}</span>
                  </div>
                  <div class="info-item">
                    <span class="info-label">Certificaciones:</span>
                    <span class="info-value">{{ t.personalInfo?.certifications || 'No especificadas' }}</span>
                  </div>
                  <div class="info-item">
                    <span class="info-label">Institución:</span>
                    <span class="info-value">{{ t.academicProfile?.institution || 'No especificada' }}</span>
                  </div>
                  <div class="info-item">
                    <span class="info-label">Departamento:</span>
                    <span class="info-value">{{ t.academicProfile?.department || 'No especificado' }}</span>
                  </div>
                  <div class="info-item">
                    <span class="info-label">Título académico:</span>
                    <span class="info-value">{{ t.academicProfile?.title || 'No especificado' }}</span>
                  </div>
                  <div class="info-item">
                    <span class="info-label">Años de experiencia:</span>
                    <span class="info-value">{{ t.academicProfile?.experienceYears != null ? `${t.academicProfile.experienceYears} años` : 'No especificado' }}</span>
                  </div>
                </div>
                <div v-if="t.academicProfile?.skills?.length" class="skills">
                  <h6>Habilidades</h6>
                  <div class="skill-tags">
                    <span v-for="(skill, i) in t.academicProfile.skills" :key="i" class="skill-tag">{{ skill }}</span>
                  </div>
                </div>
                <div v-if="t.tutorProfile?.specializationAreas?.length" class="specialization-areas">
                  <h6>Áreas de especialización</h6>
                  <div class="specialty-tags">
                    <span v-for="(area, i) in t.tutorProfile.specializationAreas" :key="i" class="specialty-tag">{{ area }}</span>
                  </div>
                </div>
              </div>

              <div v-if="t.tutorProfile" class="tutor-info">
                <h5>Perfil de tutor</h5>
                <div class="info-grid">
                  <div v-if="t.tutorProfile.hourlyRate" class="info-item">
                    <span class="info-label">Tarifa por hora:</span>
                    <span class="info-value">${{ t.tutorProfile.hourlyRate }}</span>
                  </div>
                  <div v-if="t.tutorProfile.maxStudents" class="info-item">
                    <span class="info-label">Máximo estudiantes:</span>
                    <span class="info-value">{{ t.tutorProfile.maxStudents }}</span>
                  </div>
                  <div v-if="t.tutorProfile.totalSessions" class="info-item">
                    <span class="info-label">Sesiones totales:</span>
                    <span class="info-value">{{ t.tutorProfile.totalSessions }}</span>
                  </div>
                  <div v-if="t.tutorProfile.rating" class="info-item">
                    <span class="info-label">Calificación:</span>
                    <span class="info-value">{{ t.tutorProfile.rating }}/5.0</span>
                  </div>
                  <div class="info-item">
                    <span class="info-label">Estado:</span>
                    <span class="info-value" :class="t.tutorProfile.available ? 'available' : 'unavailable'">
                      {{ t.tutorProfile.available ? 'Disponible' : 'No disponible' }}
                    </span>
                  </div>
                </div>
                <div v-if="t.tutorProfile.specialties?.length" class="specialties-full">
                  <h6>Especialidades</h6>
                  <div class="specialty-tags">
                    <span v-for="(s, i) in t.tutorProfile.specialties" :key="i" class="specialty-tag">{{ s }}</span>
                  </div>
                </div>
                <div v-if="t.tutorProfile.teachingMethods?.length" class="teaching-methods">
                  <h6>Métodos de enseñanza</h6>
                  <div class="method-tags">
                    <span v-for="(method, i) in t.tutorProfile.teachingMethods" :key="i" class="method-tag">{{ method }}</span>
                  </div>
                </div>
              </div>

              <div class="contact-info">
                <h5>Contacto y disponibilidad</h5>
                <div class="contact-grid">
                  <div class="contact-item">
                    <span class="contact-label">📧 Email:</span>
                    <span class="contact-value">{{ t.email }}</span>
                  </div>
                  <div class="contact-item">
                    <span class="contact-label">Miembro desde</span>
                    <span class="contact-value">{{ new Date(t.createdAt).toLocaleDateString('es-ES', { year: 'numeric', month: 'long', day: 'numeric' }) }}</span>
                  </div>
                  <div class="contact-item">
                    <span class="contact-label">Última actualización</span>
                    <span class="contact-value">{{ new Date(t.updatedAt).toLocaleDateString('es-ES', { year: 'numeric', month: 'long', day: 'numeric' }) }}</span>
                  </div>
                </div>
              </div>

              <div class="profile-actions">
                <button type="button" class="btn btn-primary" @click="selectedTutorId = null; openRequest(t)">Solicitar tutoría ahora</button>
                <button type="button" class="btn btn-outline" @click="router.push(`/dashboard/mensajes?userId=${encodeURIComponent(t._id)}`)">Enviar mensaje</button>
              </div>
            </div>
          </div>
        </div>
      </div>

      <div v-if="!filtered.length && !error" class="empty-state">
        <h3>No se encontraron tutores disponibles</h3>
        <p>{{ searchTerm ? 'No hay tutores disponibles que coincidan con tu búsqueda.' : 'No hay tutores disponibles en este momento. Los tutores con los que ya tienes citas confirmadas no se muestran aquí.' }}</p>
        <div class="empty-suggestions">
          <h4>Sugerencias</h4>
          <ul>
            <template v-if="searchTerm">
              <li>Verifica la ortografía de tu búsqueda</li>
              <li>Usa términos más generales</li>
              <li>Busca por materia en lugar de nombre específico</li>
            </template>
            <template v-else>
              <li>Los tutores con citas confirmadas contigo no aparecen en esta lista</li>
              <li>Revisa la sección "Mis Cursos" para ver tus tutorías activas</li>
              <li>Contacta al administrador si necesitas más tutores</li>
            </template>
            <li>Los tutores se especializan en refuerzo académico</li>
          </ul>
        </div>
      </div>
    </template>

    <dialog v-if="showModal" open class="modal-content large-modal tutors-dialog" aria-labelledby="request-tutoring-title" @click.self="showModal = false" @keydown.esc="showModal = false">
      <div class="modal-header">
        <h2 id="request-tutoring-title">Solicitar tutoría</h2>
        <button type="button" class="modal-close" aria-label="Cerrar solicitud" @click="showModal = false">×</button>
      </div>
      <div class="modal-body">
        <div class="tutor-info-header">
          <p><strong>Tutor seleccionado:</strong> {{ selectedEducator?.personalInfo?.firstName }} {{ selectedEducator?.personalInfo?.lastName }}</p>
          <div v-if="selectedEducator?.tutorProfile?.specialties" class="tutor-specialties">
            <h4>Especialidades</h4>
            <div class="specialty-tags">
              <span v-for="(s, i) in selectedEducator.tutorProfile.specialties" :key="i" class="specialty-tag">{{ s }}</span>
            </div>
          </div>
        </div>
        <form @submit.prevent="submitRequest">
          <div class="form-row">
            <div class="form-group">
              <label for="request-course">Curso *</label>
              <select id="request-course" v-model="form.courseId" :disabled="!courses.length" required>
                <option value="">{{ courses.length ? 'Selecciona un curso' : 'Sin cursos disponibles' }}</option>
                <option v-for="c in courses" :key="c._id" :value="c._id">{{ c.title }}</option>
              </select>
              <p v-if="coursesError" role="alert">{{ coursesError }}</p>
              <p v-else-if="form.tutorId && !courses.length">Este tutor todavía no tiene cursos publicados.</p>
            </div>
            <div class="form-group">
              <label for="request-topic">Tema (opcional)</label>
              <input id="request-topic" v-model="form.topic" type="text" placeholder="Tema particular (opcional)" />
            </div>
          </div>
          <div class="form-row">
            <div class="form-group"><label for="request-date">Fecha *</label><input id="request-date" v-model="form.date" type="date" :min="localToday()" required /></div>
            <div class="form-group"><label for="request-time">Hora *</label><input id="request-time" v-model="form.time" type="time" required /></div>
            <div class="form-group">
              <label for="request-duration">Duración</label>
              <select id="request-duration" v-model.number="form.durationMinutes">
                <option :value="30">30 minutos</option><option :value="60">1 hora</option><option :value="90">1.5 horas</option><option :value="120">2 horas</option>
              </select>
            </div>
          </div>
          <p v-if="requestFeedback?.type === 'error'" class="tutors-feedback tutors-feedback--error" role="alert">{{ requestFeedback.message }}</p>
          <div class="modal-actions">
            <button type="button" class="btn btn-secondary" @click="showModal = false">Cancelar</button>
            <button type="submit" class="btn btn-primary" :disabled="!courses.length || submitting">{{ submitting ? 'Enviando…' : 'Enviar solicitud' }}</button>
          </div>
        </form>
      </div>
    </dialog>
  </div>
</template>
