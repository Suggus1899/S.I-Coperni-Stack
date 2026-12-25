<script setup lang="ts">
import { RouterLink } from 'vue-router';
import logo from '../assets/logo.jpg';
import tutoria from '../assets/tutoria-academica.webp';
import '../styles/Homepage.css';
</script>

<template>
  <main class="homepage">
    <section class="home-hero" aria-labelledby="home-title">
      <div class="home-container home-hero__layout">
        <div class="home-hero__copy">
          <p class="home-eyebrow">Aprendizaje con propósito</p>
          <h1 id="home-title">Aprende con el apoyo académico que necesitas.</h1>
          <p class="home-hero__summary">Encuentra tutores, organiza tus sesiones y mantén tus clases y materiales en un solo espacio.</p>
          <div class="home-hero__actions">
            <RouterLink to="/signup" class="home-button home-button--primary">Crear cuenta</RouterLink>
            <RouterLink to="/login" class="home-button home-button--secondary">Iniciar sesión</RouterLink>
          </div>
          <p class="home-hero__note">Para estudiantes y profesionales que comparten su conocimiento.</p>
        </div>

        <div class="home-hero__visual" role="group" aria-label="Identidad de Copérnico">
          <div class="home-hero__orbit home-hero__orbit--outer" aria-hidden="true" />
          <div class="home-hero__orbit home-hero__orbit--inner" aria-hidden="true" />
          <div class="home-brand-card">
            <img :src="logo" alt="Logo de Copérnico" class="home-brand-card__logo" />
            <p class="home-brand-card__name">Copérnico</p>
            <p class="home-brand-card__tagline">El conocimiento nos mueve.</p>
            <div class="home-brand-card__rule" />
            <p class="home-brand-card__detail">Aprendizaje personalizado, en comunidad.</p>
          </div>
          <span class="home-hero__seal" aria-hidden="true">C</span>
        </div>
      </div>
    </section>

    <div class="home-container home-photo">
      <img :src="tutoria" alt="Una estudiante y un tutor trabajan juntos en una biblioteca" loading="lazy" />
    </div>
    <section class="home-features" aria-labelledby="home-features-title">
      <div class="home-container">
        <div class="home-features__intro">
          <p class="home-eyebrow">Una experiencia conectada</p>
          <h2 id="home-features-title">Todo lo que necesitas para avanzar</h2>
        </div>
        <div class="home-features__grid">
          <article class="home-feature-card">
            <span class="home-feature-card__number" aria-hidden="true">01</span>
            <h3>Conecta con tutores</h3>
            <p>Encuentra acompañamiento según tus materias y objetivos de aprendizaje.</p>
          </article>
          <article class="home-feature-card">
            <span class="home-feature-card__number" aria-hidden="true">02</span>
            <h3>Organiza tus sesiones</h3>
            <p>Revisa tu agenda y mantén la comunicación sobre cada asesoría.</p>
          </article>
          <article class="home-feature-card">
            <span class="home-feature-card__number" aria-hidden="true">03</span>
            <h3>Sigue tu progreso</h3>
            <p>Consulta tus materiales, notas y avances desde un mismo lugar.</p>
          </article>
        </div>
      </div>
    </section>
  </main>
</template>
