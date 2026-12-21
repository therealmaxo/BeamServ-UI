import { decimal, locale, t } from './i18n.js';

const MINUTE = 60;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;

export const now = () => Date.now() / 1000;

export function size(bytes) {
  if (bytes >= 1e9) return decimal((bytes / 1e9).toFixed(1)) + ' ' + t('GB');
  if (bytes >= 1e6) return Math.round(bytes / 1e6) + ' ' + t('MB');
  return Math.max(1, Math.round(bytes / 1e3)) + ' ' + t('kB');
}

export function duration(seconds) {
  const whole = (value, unit) => Math.floor(value / unit);
  if (seconds < MINUTE) return `${Math.max(0, Math.floor(seconds))} ${t('s')}`;
  if (seconds < HOUR) return `${whole(seconds, MINUTE)} ${t('min')}`;
  if (seconds < DAY) {
    return `${whole(seconds, HOUR)} ${t('h')} ${whole(seconds % HOUR, MINUTE)} ${t('min')}`;
  }
  return t('{d} d {h} h', { d: whole(seconds, DAY), h: whole(seconds % DAY, HOUR) });
}

export function ago(time) {
  const seconds = now() - time;
  if (seconds < MINUTE) return t('just now');
  const x = seconds < HOUR || seconds >= DAY ? duration(seconds) : `${Math.floor(seconds / HOUR)} ${t('h')}`;
  return t('{x} ago', { x });
}

export const dateText = time =>
  new Date(time * 1000).toLocaleString(locale, {
    day: '2-digit',
    month: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });

// snowy_mountain.zip → snowy mountain
export const readable = file => file.replace(/\.zip$/, '').replaceAll('_', ' ');
