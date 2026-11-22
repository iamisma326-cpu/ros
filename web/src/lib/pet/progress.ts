import type { AchievementId, Award, PetSave } from './types';

export const XP_TAREA = 12;
export const XP_TURNO = 4;
export const XP_TODO_AL_DIA = 15;

export interface PetLevel {
  level: number;
  name: string;
  min: number;
}

/**
 * Cinco etapas, sin hambre y sin castigos.
 *
 * AgentPet se alimenta de tokens; aquí eso sería ansiedad por el gasto. La
 * mascota crece con trabajo terminado (tareas cerradas y turnos completos) y
 * nunca pierde lo ganado. Es la parte "tamagotchi" sin convertir la agenda en
 * una obligación.
 */
export const PET_LEVELS: PetLevel[] = [
  { level: 1, name: 'Gatito', min: 0 },
  { level: 2, name: 'Compañero', min: 80 },
  { level: 3, name: 'Explorador', min: 240 },
  { level: 4, name: 'Guardián', min: 600 },
  { level: 5, name: 'Leyenda', min: 1200 },
];

export interface LevelInfo {
  level: number;
  name: string;
  xp: number;
  currentLevelXp: number;
  nextLevelXp: number | null;
  nextName: string | null;
  xpToNext: number;
  progress: number;
}

export function levelInfo(xp: number): LevelInfo {
  const safe = Math.max(0, xp);
  let current = PET_LEVELS[0]!;
  for (const level of PET_LEVELS) if (safe >= level.min) current = level;
  const next = PET_LEVELS.find((level) => level.min > safe) ?? null;
  const span = next ? next.min - current.min : 1;
  return {
    level: current.level,
    name: current.name,
    xp: safe,
    currentLevelXp: current.min,
    nextLevelXp: next?.min ?? null,
    nextName: next?.name ?? null,
    xpToNext: next ? next.min - safe : 0,
    progress: next ? Math.min(1, (safe - current.min) / span) : 1,
  };
}

export interface Achievement {
  id: AchievementId;
  label: string;
  hint: string;
}

export const ACHIEVEMENTS: Achievement[] = [
  { id: 'primer_pendiente', label: 'Primer pendiente resuelto', hint: 'Cierra una tarea.' },
  { id: 'diez_resueltos', label: 'Diez pendientes resueltos', hint: 'Cierra diez tareas.' },
  { id: 'cincuenta_resueltos', label: 'Cincuenta pendientes resueltos', hint: 'Cierra cincuenta.' },
  { id: 'racha_3', label: 'Tres días seguidos', hint: 'Avanza tres días seguidos.' },
  { id: 'racha_7', label: 'Una semana seguida', hint: 'Avanza siete días seguidos.' },
  { id: 'todo_al_dia', label: 'Todo al día', hint: 'Deja la agenda sin pendientes.' },
  { id: 'noctambulo', label: 'Noctámbulo', hint: 'Cierra algo de noche.' },
];

function addDays(day: string, amount: number) {
  const date = new Date(`${day}T12:00:00`);
  date.setDate(date.getDate() + amount);
  const month = `${date.getMonth() + 1}`.padStart(2, '0');
  const dayOfMonth = `${date.getDate()}`.padStart(2, '0');
  return `${date.getFullYear()}-${month}-${dayOfMonth}`;
}

export interface AwardResult {
  save: PetSave;
  leveledUp: boolean;
  unlocked: AchievementId[];
}

/**
 * Aplica una recompensa una sola vez. El `id` del aviso/turno es la clave: si
 * ya se pagó, no se vuelve a pagar aunque la lista se recargue veinte veces.
 */
export function applyAward(save: PetSave, award: Award): AwardResult {
  if (save.awarded.includes(award.id)) {
    return { save, leveledUp: false, unlocked: [] };
  }

  const before = levelInfo(save.xp);
  const xp = save.xp + Math.max(0, award.xp);
  const after = levelInfo(xp);

  const unlocked = new Set<string>(save.achievements);
  const newly: AchievementId[] = [];
  const unlock = (id: AchievementId) => {
    if (unlocked.has(id)) return;
    unlocked.add(id);
    newly.push(id);
  };

  let streakDays = save.streakDays;
  if (save.lastActiveDay !== award.day) {
    streakDays = save.lastActiveDay === addDays(award.day, -1) ? save.streakDays + 1 : 1;
  }

  const awarded = [...save.awarded, award.id].slice(-500);
  const hour = new Date(award.at).getHours();
  if (hour >= 22 || hour < 6) unlock('noctambulo');
  if (awarded.length >= 1) unlock('primer_pendiente');
  if (awarded.length >= 10) unlock('diez_resueltos');
  if (awarded.length >= 50) unlock('cincuenta_resueltos');
  if (streakDays >= 3) unlock('racha_3');
  if (streakDays >= 7) unlock('racha_7');

  return {
    save: {
      ...save,
      xp,
      streakDays,
      lastActiveDay: award.day,
      awarded,
      achievements: [...unlocked],
    },
    leveledUp: after.level > before.level,
    unlocked: newly,
  };
}

export function unlockTodoAlDia(save: PetSave, day: string): AwardResult {
  if (save.achievements.includes('todo_al_dia'))
    return { save: { ...save, hadPending: false }, leveledUp: false, unlocked: [] };
  const before = levelInfo(save.xp);
  const xp = save.xp + XP_TODO_AL_DIA;
  const after = levelInfo(xp);
  return {
    save: {
      ...save,
      xp,
      achievements: [...save.achievements, 'todo_al_dia'],
      lastActiveDay: save.lastActiveDay ?? day,
      hadPending: false,
    },
    leveledUp: after.level > before.level,
    unlocked: ['todo_al_dia'],
  };
}
