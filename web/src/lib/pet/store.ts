import { useCallback, useSyncExternalStore } from 'react';
import { isKnownPet } from './catalog';
import type { PetSave, PetVoice } from './types';

const SEEN_LIMIT = 300;
const SEEN_MAX_AGE = 14 * 24 * 60 * 60 * 1000;
const SNOOZE_LIMIT = 100;
const AWARD_LIMIT = 500;
const VOICES: PetVoice[] = ['calida', 'juguetona', 'breve'];

function keyFor(ownerId: string) {
  return `ros.pet.v1.${encodeURIComponent(ownerId)}`;
}

function clamp(value: number, min: number, max: number, fallback: number) {
  return Number.isFinite(value) ? Math.min(max, Math.max(min, value)) : fallback;
}

function recordOf(value: unknown) {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return {};
  const out: Record<string, number> = {};
  for (const [key, entry] of Object.entries(value as Record<string, unknown>))
    if (typeof entry === 'number' && Number.isFinite(entry)) out[key] = entry;
  return out;
}

function pruneSeen(seen: Record<string, number>, now: number) {
  return Object.fromEntries(
    Object.entries(seen)
      .filter(([, at]) => now - at < SEEN_MAX_AGE)
      .sort((left, right) => right[1] - left[1])
      .slice(0, SEEN_LIMIT),
  );
}

function pruneSnoozed(snoozed: Record<string, number>, now: number) {
  return Object.fromEntries(
    Object.entries(snoozed)
      .filter(([, until]) => until > now)
      .sort((left, right) => left[1] - right[1])
      .slice(0, SNOOZE_LIMIT),
  );
}

export function defaultPetSave(now = Date.now()): PetSave {
  return {
    version: 1,
    installedAt: now,
    enabled: true,
    name: 'Michi',
    petId: 'rous',
    voice: 'calida',
    integrations: { tareas: true, schedules: true, chat: true },
    position: { x: 0.94, y: 0.72 },
    collapsed: false,
    mutedUntil: null,
    seen: {},
    snoozed: {},
    spriteUrl: null,
    xp: 0,
    streakDays: 0,
    lastActiveDay: null,
    awarded: [],
    achievements: [],
    hadPending: false,
  };
}

function petIdDe(value: Record<string, unknown>, defecto: string) {
  const guardado = typeof value.petId === 'string' ? value.petId : '';
  if (guardado === 'custom') {
    return typeof value.spriteUrl === 'string' && value.spriteUrl.trim() ? 'custom' : defecto;
  }
  if (isKnownPet(guardado)) return guardado;
  if (typeof value.spriteUrl === 'string' && value.spriteUrl.trim()) return 'custom';
  return defecto;
}

function normalize(raw: unknown, now = Date.now()): PetSave {
  const base = defaultPetSave(now);
  if (!raw || typeof raw !== 'object') return base;
  const value = raw as Record<string, unknown>;
  const integrations =
    value.integrations && typeof value.integrations === 'object'
      ? (value.integrations as Record<string, unknown>)
      : {};
  const position =
    value.position && typeof value.position === 'object'
      ? (value.position as Record<string, unknown>)
      : {};
  const voice = VOICES.includes(value.voice as PetVoice) ? (value.voice as PetVoice) : base.voice;
  return {
    version: 1,
    installedAt:
      typeof value.installedAt === 'number' && Number.isFinite(value.installedAt)
        ? value.installedAt
        : now,
    enabled: typeof value.enabled === 'boolean' ? value.enabled : true,
    name:
      typeof value.name === 'string' && value.name.trim()
        ? value.name.trim().slice(0, 24)
        : base.name,
    petId: petIdDe(value, base.petId),
    voice,
    integrations: {
      tareas: integrations.tareas !== false,
      schedules: integrations.schedules !== false,
      chat: integrations.chat !== false,
    },
    position: {
      x: clamp(Number(position.x), 0.04, 0.96, base.position.x),
      y: clamp(Number(position.y), 0.06, 0.94, base.position.y),
    },
    collapsed: value.collapsed === true,
    mutedUntil:
      typeof value.mutedUntil === 'number' && Number.isFinite(value.mutedUntil)
        ? value.mutedUntil
        : null,
    seen: pruneSeen(recordOf(value.seen), now),
    snoozed: pruneSnoozed(recordOf(value.snoozed), now),
    spriteUrl:
      typeof value.spriteUrl === 'string' && value.spriteUrl.trim()
        ? value.spriteUrl.trim()
        : null,
    xp: Math.max(0, Math.round(Number(value.xp) || 0)),
    streakDays: Math.max(0, Math.round(Number(value.streakDays) || 0)),
    lastActiveDay: typeof value.lastActiveDay === 'string' ? value.lastActiveDay : null,
    awarded: Array.isArray(value.awarded)
      ? value.awarded.filter((id): id is string => typeof id === 'string').slice(-AWARD_LIMIT)
      : [],
    achievements: Array.isArray(value.achievements)
      ? value.achievements.filter((id): id is string => typeof id === 'string')
      : [],
    hadPending: value.hadPending === true,
  };
}

class PetStore {
  private saves = new Map<string, PetSave>();
  private listeners = new Map<string, Set<() => void>>();

  get(ownerId: string): PetSave {
    const cached = this.saves.get(ownerId);
    if (cached) return cached;
    const loaded = this.read(ownerId);
    this.saves.set(ownerId, loaded);
    return loaded;
  }

  subscribe(ownerId: string, listener: () => void) {
    let set = this.listeners.get(ownerId);
    if (!set) {
      set = new Set();
      this.listeners.set(ownerId, set);
    }
    set.add(listener);
    return () => {
      set?.delete(listener);
      if (set && set.size === 0) this.listeners.delete(ownerId);
    };
  }

  set(ownerId: string, next: PetSave) {
    const normalized = normalize(next);
    this.saves.set(ownerId, normalized);
    this.write(ownerId, normalized);
    for (const listener of this.listeners.get(ownerId) ?? []) listener();
  }

  update(ownerId: string, update: (current: PetSave) => PetSave) {
    this.set(ownerId, update(this.get(ownerId)));
  }

  reset(ownerId: string) {
    const fresh = defaultPetSave();
    this.saves.set(ownerId, fresh);
    try {
      window.localStorage.removeItem(keyFor(ownerId));
    } catch {}
    this.write(ownerId, fresh);
    for (const listener of this.listeners.get(ownerId) ?? []) listener();
  }

  private read(ownerId: string): PetSave {
    try {
      const raw = window.localStorage.getItem(keyFor(ownerId));
      return raw ? normalize(JSON.parse(raw)) : defaultPetSave();
    } catch {
      return defaultPetSave();
    }
  }

  private write(ownerId: string, save: PetSave) {
    try {
      window.localStorage.setItem(keyFor(ownerId), JSON.stringify(save));
    } catch {
      // Sin almacenamiento (modo privado agresivo) la mascota sigue viva en
      // memoria mientras dure la pestaña; no es motivo para romper la app.
    }
  }
}

export const petStore = new PetStore();

export function updatePet(ownerId: string, update: (current: PetSave) => PetSave) {
  petStore.update(ownerId, update);
}

export function usePetSave(ownerId: string): PetSave {
  const subscribe = useCallback(
    (listener: () => void) => petStore.subscribe(ownerId, listener),
    [ownerId],
  );
  const snapshot = useCallback(() => petStore.get(ownerId), [ownerId]);
  return useSyncExternalStore(subscribe, snapshot, snapshot);
}
