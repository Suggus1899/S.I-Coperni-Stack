<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue';

const props = defineProps<{ videoId: string; title: string }>();
const emit = defineEmits<{
  playerChange: [player: YT.Player | null];
  play: [];
  pause: [];
  ended: [];
}>();

const YOUTUBE_API_SRC = 'https://www.youtube.com/iframe_api';
const YOUTUBE_HOST = 'https://www.youtube-nocookie.com';
const PLAYER_STATE = { ENDED: 0, PLAYING: 1, PAUSED: 2 };

let apiPromise: Promise<typeof YT> | null = null;
function loadYouTubeApi(): Promise<typeof YT> {
  if (window.YT?.Player) return Promise.resolve(window.YT);
  if (!apiPromise) {
    apiPromise = new Promise((resolve, reject) => {
      const previousReady = window.onYouTubeIframeAPIReady;
      window.onYouTubeIframeAPIReady = () => {
        previousReady?.();
        if (window.YT?.Player) resolve(window.YT);
        else reject(new Error('No se pudo cargar la API de YouTube'));
      };
      const script = document.createElement('script');
      script.src = YOUTUBE_API_SRC;
      script.async = true;
      script.onerror = () => { apiPromise = null; reject(new Error('No se pudo cargar la API de YouTube')); };
      document.head.appendChild(script);
    });
  }
  return apiPromise;
}

const containerRef = ref<HTMLDivElement | null>(null);
const loadError = ref(false);
// shallowRef prevents Vue from wrapping the third-party iframe player in a reactive Proxy.
const playerRef = shallowRef<YT.Player | null>(null);
let node: HTMLDivElement | null = null;
let generation = 0;

const destroyPlayer = () => {
  emit('playerChange', null);
  playerRef.value?.destroy();
  playerRef.value = null;
  node?.remove();
  node = null;
};

const initPlayer = async (id: string) => {
  const current = ++generation;
  destroyPlayer();
  loadError.value = false;
  try {
    const YT = await loadYouTubeApi();
    if (current !== generation || !containerRef.value) return;
    node = document.createElement('div');
    containerRef.value.appendChild(node);
    playerRef.value = new YT.Player(node, {
      videoId: id,
      host: YOUTUBE_HOST,
      playerVars: { rel: 0, modestbranding: 1 },
      events: {
        onReady: () => emit('playerChange', playerRef.value),
        onError: () => {
          if (current === generation) {
            emit('pause');
            loadError.value = true;
          }
        },
        onStateChange: ({ data }) => {
          if (data === PLAYER_STATE.PLAYING) emit('play');
          else if (data === PLAYER_STATE.PAUSED) emit('pause');
          else if (data === PLAYER_STATE.ENDED) emit('ended');
        },
      },
    });
  } catch {
    if (current === generation) loadError.value = true;
  }
};

onMounted(() => void initPlayer(props.videoId));
watch(() => props.videoId, (next) => void initPlayer(next));
onBeforeUnmount(() => { generation++; destroyPlayer(); });
</script>

<template>
  <div ref="containerRef" class="youtube-player" role="region" :aria-label="`Reproductor: ${title}`">
    <p v-if="loadError" class="clases-page__video-missing" role="alert">
      No se pudo reproducir este vídeo aquí.
      <a :href="`https://www.youtube.com/watch?v=${videoId}`" target="_blank" rel="noreferrer">Ver en YouTube</a>
    </p>
  </div>
</template>
