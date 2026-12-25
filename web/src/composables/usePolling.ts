import { onBeforeUnmount, onMounted } from 'vue';

export function usePolling(task: () => void | Promise<void>, intervalMs: number) {
  let timer: ReturnType<typeof setInterval> | null = null;

  const start = () => {
    if (timer === null) timer = setInterval(() => void task(), intervalMs);
  };
  const stop = () => {
    if (timer !== null) clearInterval(timer);
    timer = null;
  };
  const onVisibilityChange = () => {
    if (document.hidden) {
      stop();
      return;
    }
    void task();
    start();
  };

  onMounted(() => {
    onVisibilityChange();
    document.addEventListener('visibilitychange', onVisibilityChange);
  });
  onBeforeUnmount(() => {
    document.removeEventListener('visibilitychange', onVisibilityChange);
    stop();
  });
}
