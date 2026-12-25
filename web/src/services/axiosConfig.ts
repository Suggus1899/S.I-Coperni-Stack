import axios from 'axios';
import type { ApiErrorResponse } from '../types/api';

const SESSION_ERROR_CODES = ['UNAUTHENTICATED', 'SESSION_INVALID'];

let unauthorizedHandler: (() => void) | null = null;

export function setUnauthorizedHandler(fn: (() => void) | null) {
  unauthorizedHandler = fn;
}

const apiClient = axios.create({
  baseURL: import.meta.env?.VITE_API_URL || '/api',
  withCredentials: true,
  headers: { 'Content-Type': 'application/json' },
});

apiClient.interceptors.request.use((config) => {
  if (typeof FormData !== 'undefined' && config.data instanceof FormData) {
    config.headers.delete('Content-Type');
  }
  return config;
});

apiClient.interceptors.response.use(
  (response) => response,
  (error: unknown) => {
    const response = axios.isAxiosError<ApiErrorResponse>(error) ? error.response : undefined;
    const code = response?.data?.error?.code;
    const path = typeof window !== 'undefined' ? window.location.pathname : '';
    if (
      response?.status === 401 &&
      code !== undefined &&
      SESSION_ERROR_CODES.includes(code) &&
      path !== '/login' &&
      path !== '/signup'
    ) {
      unauthorizedHandler?.();
    }
    return Promise.reject(error);
  },
);

export default apiClient;
