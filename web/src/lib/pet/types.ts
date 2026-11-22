import type { AppState, Preferences, Schedule, Turn } from '../../shared/contracts';

export type PetMood =
  'idle' | 'working' | 'waiting' | 'done' | 'celebrate' | 'sleepy' | 'levelup';

export type PetVoice = 'calida' | 'juguetona' | 'breve';

export interface PetIntegrations {
  tareas: boolean;
  schedules: boolean;
  chat: boolean;
}

export interface PetPosition {
  x: number;
  y: number;
}

/**
 * Lo que se guarda de la mascota en este navegador.
 *
 * No vive en la base porque la mascota es una capa de la interfaz: su posición,
 * lo que ya viste y su progreso no cambian lo que Rous hace. Guardarlo aquí
 * evita una migración y mantiene el backend de 512 MB igual de liviano.
 */
export interface PetSave {
  version: 1;
  installedAt: number;
  enabled: boolean;
  name: string;
  /** id del catálogo (`rous`, `boba`, …) o `custom` para una URL importada. */
  petId: string;
  voice: PetVoice;
  integrations: PetIntegrations;
  position: PetPosition;
  collapsed: boolean;
  mutedUntil: number | null;
  /** id del aviso -> cuándo se vio. Sirve para no repetir el globo. */
  seen: Record<string, number>;
  /** id del aviso -> hasta cuándo no se muestra. */
  snoozed: Record<string, number>;
  spriteUrl: string | null;
  xp: number;
  streakDays: number;
  lastActiveDay: string | null;
  awarded: string[];
  achievements: string[];
  /** Si alguna vez hubo algo pendiente, para poder celebrar "todo al día". */
  hadPending: boolean;
}

/** La tarea tal como la devuelve /api/tareas?abiertas=false. */
export interface TareaCrm {
  id: number;
  titulo: string;
  detalle: string;
  estado: string;
  origen: string;
  vence: string | null;
  cerrada: string | null;
  creada: string;
  negocioId: number | null;
  recurrencia: string;
  recordada: string | null;
}

export interface TareasResponse {
  tareas: TareaCrm[];
}

export type NudgeKind =
  | 'agente_te_necesita'
  | 'agente_fallo'
  | 'tarea_vencida'
  | 'tarea_vence_hoy'
  | 'tarea_vence_pronto'
  | 'agenda_proxima'
  | 'agenda_fallo';

export type NudgePriority = 'alta' | 'media' | 'baja';

export interface NudgeAction {
  path?: string;
  messageId?: string;
  tareaId?: number;
  negocioId?: number | null;
}

export interface Nudge {
  id: string;
  kind: NudgeKind;
  priority: NudgePriority;
  title: string;
  body: string;
  dueAt: string | null;
  /** El backend ya lo avisó por el chat: se muestra, pero sin insistir. */
  silent: boolean;
  action: NudgeAction;
}

export type AchievementId =
  | 'primer_pendiente'
  | 'diez_resueltos'
  | 'cincuenta_resueltos'
  | 'racha_3'
  | 'racha_7'
  | 'todo_al_dia'
  | 'noctambulo';

export interface Award {
  id: string;
  xp: number;
  at: number;
  /** Día local (AAAA-MM-DD) del premio, para la racha. */
  day: string;
  label: string;
}

export interface PetSignals {
  state: AppState | null;
  tareas: TareaCrm[];
  schedules: Schedule[];
  preferences: Preferences | null;
}

export type { Schedule, Turn };
