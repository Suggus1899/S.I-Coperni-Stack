import { defineConfig, loadEnv } from 'vite';
import vue from '@vitejs/plugin-vue';

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '');
  const proxy = {
    '/api': { target: env.API_PROXY_TARGET || 'http://localhost:4002', changeOrigin: false },
  };
  return {
    plugins: [vue()],
    server: {
      host: '0.0.0.0',
      port: 5173,
      proxy,
      watch: env.CHOKIDAR_USEPOLLING === 'true' ? { usePolling: true } : undefined,
    },
    preview: {
      host: '0.0.0.0',
      port: 4173,
      proxy,
    },
  };
});
