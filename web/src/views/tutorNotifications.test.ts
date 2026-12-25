import { flushPromises, mount, type VueWrapper } from '@vue/test-utils';
import { afterEach, expect, test, vi } from 'vitest';
import apiClient from '../services/axiosConfig';
import type { Notification } from '../types/communication';
import TutorNotificationsView from './TutorNotificationsView.vue';

const wrappers: VueWrapper[] = [];
const mountView = () => {
  const wrapper = mount(TutorNotificationsView, {
    global: { stubs: { RouterLink: true } },
  });
  wrappers.push(wrapper);
  return wrapper;
};

afterEach(() => {
  while (wrappers.length) wrappers.pop()?.unmount();
  vi.restoreAllMocks();
});

test('appointment requests expose actions only while pending and confirm through the appointment API', async () => {
  const notification: Notification = {
    _id: 'notification',
    title: 'Nueva solicitud',
    message: 'Pendiente de confirmar',
    type: 'appointment_requested',
    priority: 'medium',
    category: 'appointment',
    read: false,
    allowResponse: true,
    createdAt: new Date().toISOString(),
    relatedAppointment: {
      _id: 'appointment',
      startsAt: new Date(Date.now() + 86400000).toISOString(),
      status: 'pending',
    },
  };

  let current = [notification];
  let pagination = { page: 1, limit: 20, total: 1, pages: 1 };
  let unreadCount = 1;
  let lastParams: unknown;

  vi.spyOn(apiClient, 'get').mockImplementation(async (_url, config) => {
    lastParams = config?.params;
    return { data: { success: true, data: current, pagination, unreadCount } };
  });

  const requests: string[] = [];
  const postSpy = vi.spyOn(apiClient, 'post').mockImplementation(async (url) => {
    requests.push(url);
    if (url.endsWith('/respond')) {
      current = [{ ...notification, read: true, userResponse: 'confirm' }];
    }
    return { data: { success: true } };
  });
  const patchSpy = vi.spyOn(apiClient, 'patch').mockImplementation(async (url) => {
    requests.push(url);
    current = [{ ...notification, read: true, userResponse: 'confirm' }];
    return { data: { success: true } };
  });

  const first = mountView();
  await flushPromises();
  expect(first.text()).toContain('Aceptar solicitud');
  expect(first.text()).toContain('Rechazar');

  await first.find('button.notificaciones-page__btn--success').trigger('click');
  await flushPromises();
  expect(requests).toEqual(['/appointments/appointment/confirm', '/notifications/notification/respond']);
  expect(first.text()).not.toContain('Aceptar solicitud');
  first.unmount();

  current = [{ ...notification, allowResponse: false }];
  requests.length = 0;
  const second = mountView();
  await flushPromises();
  await second.find('button.notificaciones-page__btn--success').trigger('click');
  await flushPromises();
  expect(requests).toEqual(['/appointments/appointment/confirm', '/notifications/notification/read']);
  expect(postSpy).toHaveBeenCalledWith('/appointments/appointment/confirm', {});
  expect(patchSpy).toHaveBeenCalledWith('/notifications/notification/read');
  second.unmount();

  current = [];
  pagination = { page: 1, limit: 20, total: 45, pages: 3 };
  unreadCount = 23;
  const third = mountView();
  await flushPromises();
  await third.find('select.notificaciones-page__select').setValue('appointment_requested');
  await flushPromises();
  expect(lastParams).toEqual({ page: 1, limit: 20, type: 'appointment_requested' });

  pagination = { page: 2, limit: 20, total: 45, pages: 3 };
  const nextBtn = third.findAll('nav[aria-label="Páginas de notificaciones"] button').find((b) => b.text() === 'Siguiente');
  expect(nextBtn).toBeDefined();
  await nextBtn!.trigger('click');
  await flushPromises();
  expect(lastParams).toEqual({ page: 2, limit: 20, type: 'appointment_requested' });
  expect(third.text()).toContain('23 sin leer');
  expect(third.find('nav[aria-label="Páginas de notificaciones"]').exists()).toBe(true);
  third.unmount();

  current = [{ ...notification, relatedAppointment: { _id: 'appointment', startsAt: new Date(Date.now() + 86400000).toISOString(), status: 'confirmed' } }];
  pagination = { page: 1, limit: 20, total: 1, pages: 1 };
  unreadCount = 1;
  const fourth = mountView();
  await flushPromises();
  expect(fourth.text()).not.toContain('Aceptar solicitud');
  expect(fourth.text()).toContain('Confirmada');
});
