import { flushPromises, mount, type VueWrapper } from '@vue/test-utils';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import apiClient from '../services/axiosConfig';
import { VIDEO_PROGRESS_CLEAR_EVENT } from '../services/videoProgressQueue';
import VideoProgressTracker from './VideoProgressTracker.vue';

const userId = 'bbbbbbbbbbbbbbbbbbbbbbbb';
const storageKey = `copernico:video-progress:${userId}`;
const wrappers: VueWrapper[] = [];
const stored = new Map<string, string>();
let originalStorage: PropertyDescriptor | undefined;

type ExposedTracker = {
  handleVideoPlay: () => void;
  handleVideoPause: () => void;
  handleVideoEnded: () => void;
};

const mountTracker = (videoId: string, getVideoTime: () => { currentTime: number; totalDuration: number }) => {
  const wrapper = mount(VideoProgressTracker, {
    props: { videoId, userId, getVideoTime },
  });
  wrappers.push(wrapper);
  return wrapper;
};

beforeEach(() => {
  stored.clear();
  originalStorage = Object.getOwnPropertyDescriptor(globalThis, 'localStorage');
  // Node 26 expone un getter localStorage indefinido sin --localstorage-file; se sustituye en memoria.
  Object.defineProperty(globalThis, 'localStorage', {
    configurable: true,
    value: {
      getItem: (key: string) => stored.get(key) ?? null,
      setItem: (key: string, value: string) => { stored.set(key, value); },
      removeItem: (key: string) => { stored.delete(key); },
      clear: () => { stored.clear(); },
    },
  });
});

afterEach(() => {
  while (wrappers.length) wrappers.pop()?.unmount();
  vi.useRealTimers();
  vi.restoreAllMocks();
  stored.clear();
  if (originalStorage) Object.defineProperty(globalThis, 'localStorage', originalStorage);
  else Reflect.deleteProperty(globalThis, 'localStorage');
});

test('resume and serializes watched time across slow requests and pause', async () => {
  vi.useFakeTimers();
  vi.setSystemTime(1000);

  let finishFirst!: (value: unknown) => void;
  const first = new Promise((resolve) => { finishFirst = resolve; });
  const calls: number[] = [];

  vi.spyOn(apiClient, 'get').mockResolvedValue({
    data: { data: { progressPercentage: 0, isCompleted: false, watchTime: 0, status: 'not_started' } },
  });
  const postSpy = vi.spyOn(apiClient, 'post').mockImplementation(async (url, body) => {
    if (url.endsWith('/start')) return { data: { data: { lastPosition: 42 } } };
    calls.push((body as { watchedSeconds?: number }).watchedSeconds ?? 0);
    if (calls.length === 1) return first;
    return { data: { data: { progressPercentage: 10, isCompleted: false, watchTime: 10, status: 'in_progress' } } };
  });

  const tracker = mountTracker('aaaaaaaaaaaaaaaaaaaaaaaa', () => ({ currentTime: 50, totalDuration: 100 }));
  await flushPromises();
  const vm = tracker.vm as unknown as ExposedTracker;

  vm.handleVideoPlay();
  await flushPromises();
  expect(tracker.emitted('resume')).toEqual([[42]]);

  vi.advanceTimersByTime(5000);
  await Promise.resolve();
  expect(calls).toEqual([5]);

  vi.advanceTimersByTime(5000);
  vm.handleVideoPause();
  expect(calls).toEqual([5]);

  // handleVideoPause ejecuta un cierre final (watchedSeconds: 0) para persistir currentTime.
  finishFirst({ data: { data: { progressPercentage: 5, isCompleted: false, watchTime: 5, status: 'in_progress' } } });
  await flushPromises();
  expect(calls.reduce((sum, seconds) => sum + seconds, 0)).toBe(10);
  expect(calls).toEqual([5, 5, 0]);
  expect(localStorage.getItem(storageKey)).toBeNull();

  // Tras pausar no deben enviarse nuevos intervalos.
  vi.advanceTimersByTime(10000);
  await flushPromises();
  expect(calls).toHaveLength(3);
  tracker.unmount();

  let finishStart!: (value: unknown) => void;
  const slowStart = new Promise((resolve) => { finishStart = resolve; });
  let starts = 0;
  postSpy.mockImplementation(async (url) => {
    if (!url.endsWith('/start')) {
      return { data: { data: { progressPercentage: 0, isCompleted: false, watchTime: 0, status: 'in_progress' } } };
    }
    starts += 1;
    return starts === 1 ? slowStart : { data: { data: { lastPosition: 0 } } };
  });

  const second = mountTracker('cccccccccccccccccccccccc', () => ({ currentTime: 0, totalDuration: 100 }));
  await flushPromises();
  const secondVm = second.vm as unknown as ExposedTracker;
  secondVm.handleVideoPlay();
  await Promise.resolve();
  secondVm.handleVideoPause();
  secondVm.handleVideoPlay();
  expect(starts).toBe(1);

  finishStart({ data: { data: { lastPosition: 42 } } });
  await flushPromises();
  expect(second.emitted('resume')).toEqual([[42]]);
  secondVm.handleVideoPause();
  await flushPromises();
});

test('a failed start still tracks playback and pagehide persists the final interval synchronously', async () => {
  vi.useFakeTimers();
  vi.setSystemTime(1000);

  let confirm!: (response: unknown) => void;
  const pending = new Promise((resolve) => { confirm = resolve; });

  vi.spyOn(apiClient, 'get').mockResolvedValue({
    data: { data: { progressPercentage: 0, isCompleted: false, watchTime: 0, status: 'not_started' } },
  });
  vi.spyOn(apiClient, 'post').mockImplementation(async (url) => {
    if (url.endsWith('/start')) throw new Error('simulated connection failure');
    return pending;
  });

  const tracker = mountTracker('aaaaaaaaaaaaaaaaaaaaaaaa', () => ({ currentTime: 3, totalDuration: 100 }));
  await flushPromises();
  const vm = tracker.vm as unknown as ExposedTracker;

  vm.handleVideoPlay();
  await flushPromises();
  expect(tracker.find('.session-indicator').exists()).toBe(true);

  vi.setSystemTime(4000);
  window.dispatchEvent(new Event('pagehide'));
  await tracker.vm.$nextTick();

  const saved = JSON.parse(localStorage.getItem(storageKey) ?? '[]');
  expect(saved).toHaveLength(1);
  expect(saved[0].payload.watchedSeconds).toBe(3);
  expect(saved[0].payload.currentTime).toBe(3);
  expect(tracker.find('.session-indicator').exists()).toBe(false);

  window.dispatchEvent(new Event('pagehide'));
  expect(JSON.parse(localStorage.getItem(storageKey) ?? '[]')).toHaveLength(1);

  confirm({ data: { data: { progressPercentage: 3, isCompleted: false, watchTime: 3, status: 'in_progress' } } });
  await flushPromises();
  expect(localStorage.getItem(storageKey)).toBeNull();

  vm.handleVideoPlay();
  await flushPromises();
  vi.setSystemTime(8000);
  window.dispatchEvent(new CustomEvent(VIDEO_PROGRESS_CLEAR_EVENT, { detail: { userId } }));
  tracker.unmount();
  expect(localStorage.getItem(storageKey)).toBeNull();
});
