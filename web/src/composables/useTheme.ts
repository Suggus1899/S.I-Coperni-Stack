import { ref } from 'vue';

export type ThemeMode = 'light' | 'dark';

const STORAGE_KEY = 'copernico-theme';

function readStoredTheme(): ThemeMode | null {
  try {
    const val = localStorage.getItem(STORAGE_KEY);
    return val === 'light' || val === 'dark' ? val : null;
  } catch {
    return null;
  }
}

const theme = ref<ThemeMode>('light');
let initialized = false;

export function useTheme() {
  if (!initialized && typeof window !== 'undefined') {
    initialized = true;
    const media = window.matchMedia('(prefers-color-scheme: dark)');
    theme.value = readStoredTheme() ?? (media.matches ? 'dark' : 'light');
    document.documentElement.dataset.theme = theme.value;
    media.addEventListener('change', () => {
      if (!readStoredTheme()) {
        theme.value = media.matches ? 'dark' : 'light';
        document.documentElement.dataset.theme = theme.value;
      }
    });
  }

  function toggleTheme() {
    const next: ThemeMode = theme.value === 'dark' ? 'light' : 'dark';
    theme.value = next;
    try {
      localStorage.setItem(STORAGE_KEY, next);
    } catch {
      // Sigue activo en memoria durante la sesión.
    }
    if (typeof document !== 'undefined') {
      document.documentElement.dataset.theme = next;
    }
  }

  return { theme, toggleTheme };
}
