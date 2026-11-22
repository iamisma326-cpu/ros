import type {
  Preferences,
  Schedule,
  Task,
  Turn,
  VerificationRequest,
} from '../../shared/contracts';
import type {
  Nudge,
  NudgeKind,
  NudgePriority,
  PetIntegrations,
  PetMood,
  PetVoice,
  TareaCrm,
} from './types';

const MINUTE = 60_000;
const HOUR = 60 * MINUTE;

function timeZoneOf(preferences: Preferences | null) {
  return preferences?.timeZone || Intl.DateTimeFormat().resolvedOptions().timeZone;
}

function partsInZone(date: Date, timeZone: string) {
  const parts = new Intl.DateTimeFormat('en-CA', {
    timeZone,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hourCycle: 'h23',
  }).formatToParts(date);
  const value = (type: Intl.DateTimeFormatPartTypes) =>
    parts.find((part) => part.type === type)?.value ?? '';
  return {
    day: `${value('year')}-${value('month')}-${value('day')}`,
    hour: Number(value('hour')),
    minute: Number(value('minute')),
  };
}

export function localDayKey(date: Date, preferences: Preferences | null = null) {
  return partsInZone(date, timeZoneOf(preferences)).day;
}

export function localHour(date: Date, preferences: Preferences | null = null) {
  return partsInZone(date, timeZoneOf(preferences)).hour;
}

export function isNight(date: Date, preferences: Preferences | null = null) {
  const hour = localHour(date, preferences);
  return hour >= 23 || hour < 6;
}

function dueDate(value: string | null | undefined) {
  if (!value) return null;
  const parsed = Date.parse(value);
  return Number.isFinite(parsed) ? parsed : null;
}

/** El texto del globo cuando ya hay un aviso concreto. */
export function nudgeLine(voice: PetVoice, nudge: Nudge) {
  switch (nudge.kind) {
    case 'tarea_vencida':
      return voice === 'juguetona'
        ? 'Esto se nos pasó de fecha. ¿Lo cerramos?'
        : voice === 'breve'
          ? 'Una tarea vencida.'
          : 'Hay una tarea que se pasó de fecha. La tengo aquí.';
    case 'tarea_vence_hoy':
      return voice === 'juguetona'
        ? 'Hoy toca. Nada de dejarlo para mañana.'
        : voice === 'breve'
          ? 'Una tarea vence hoy.'
          : 'Una tarea vence hoy. Aviso con calma.';
    case 'tarea_vence_pronto':
      return voice === 'juguetona'
        ? 'Se acerca una fecha. Yo vigilo, tú decides.'
        : voice === 'breve'
          ? 'Algo vence pronto.'
          : 'Tienes algo que vence pronto.';
    case 'agente_te_necesita':
      return voice === 'juguetona'
        ? '¡Miau! Te estoy esperando en el chat.'
        : voice === 'breve'
          ? 'Te espero en el chat.'
          : 'Te estoy esperando en el chat para seguir.';
    case 'agente_fallo':
      return voice === 'breve' ? 'Un turno falló.' : 'Algo falló. Lo miramos juntos.';
    case 'agenda_fallo':
      return voice === 'breve' ? 'La agenda falló.' : 'La última ejecución de la agenda no salió bien.';
    case 'agenda_proxima':
      return voice === 'breve' ? 'La agenda se acerca.' : 'Ya casi toca lo de la agenda.';
  }
}

export function pendingLine(voice: PetVoice, count: number) {
  if (!count) return '';
  if (count === 1) {
    if (voice === 'juguetona') return 'Miau. Tienes 1 pendiente.';
    if (voice === 'breve') return '1 pendiente.';
    return 'Tienes 1 pendiente. Lo tengo aquí.';
  }
  if (voice === 'juguetona') return `Miau. ${count} pendientes te esperan.`;
  if (voice === 'breve') return `${count} pendientes.`;
  return `Tienes ${count} pendientes. Los tengo aquí.`;
}

export function moodLine(voice: PetVoice, mood: PetMood, seed: string) {
  return pickLine(moodLines(voice, mood), seed);
}

export function pickLine(lines: string[], seed: string) {
  if (!lines.length) return '';
  let hash = 5381;
  for (let index = 0; index < seed.length; index++)
    hash = ((hash << 5) + hash + seed.charCodeAt(index)) | 0;
  return lines[Math.abs(hash) % lines.length] ?? lines[0]!;
}

export function moodLines(voice: PetVoice, mood: PetMood): string[] {
  const lines = COPY[voice][mood];
  return lines.length ? lines : COPY.calida[mood];
}

const COPY: Record<PetVoice, Record<PetMood, string[]>> = {
  calida: {
    idle: [
      'Aquí sigo, sin prisa.',
      'Todo tranquilo por ahora.',
      'Si aparece algo, te lo digo.',
      'Me quedo cerca.',
    ],
    working: ['Estoy con esto.', 'Dame un momento, lo estoy mirando.', 'Trabajando en ello.'],
    waiting: [
      'Hay algo que te espera cuando puedas.',
      'Cuando tengas un momento, lo vemos.',
      'Te necesito para seguir.',
    ],
    done: ['Listo.', 'Ya quedó.', 'Terminado.'],
    celebrate: ['¡Bien! Una menos.', 'Eso es. Seguimos.', '¡Hecho!'],
    sleepy: ['Bajando el ritmo…', 'Modo silencio.', 'Aquí estaré cuando vuelvas.'],
    levelup: ['¡Subí de nivel!', 'Crecí un poquito.', 'Nuevo nivel. Gracias por el trabajo.'],
  },
  juguetona: {
    idle: [
      'Miau. Todo en orden.',
      'Vigilando la agenda con un ojo abierto.',
      'Si me necesitas, estoy aquí.',
      'Nada urgente. Puedo dormir, ¿no?',
    ],
    working: ['¡Estoy en ello!', 'Patitas al teclado.', 'Dame un segundo, que voy.'],
    waiting: [
      '¡Ey! Hay algo que te está mirando.',
      'Miau. Dos cositas te esperan.',
      'Te toca. Yo solo soy un gato.',
    ],
    done: ['¡Listo!', '¡Chin! Una menos.', '¡Hecho, miau!'],
    celebrate: ['¡Bien! ¡Seguimos!', '¡Eso, eso!', '¡Una más y volamos!'],
    sleepy: ['Modo siesta. No molestar.', 'Zzz… despiértame si arde algo.', 'Bajando revoluciones.'],
    levelup: ['¡Nivel nuevo! ¿Me ves más grande?', '¡Subí! Miau de orgullo.', '¡Crecí!'],
  },
  breve: {
    idle: ['Todo al día.', 'Sin pendientes.', 'Aquí.'],
    working: ['Trabajando.'],
    waiting: ['Te necesito.', 'Hay pendientes.', 'Te espero.'],
    done: ['Listo.', 'Hecho.'],
    celebrate: ['Bien.'],
    sleepy: ['Silencio.'],
    levelup: ['Nivel nuevo.'],
  },
};

export const achievementLabels: Record<string, string> = {
  primer_pendiente: 'Primer pendiente resuelto',
  diez_resueltos: 'Diez pendientes resueltos',
  cincuenta_resueltos: 'Cincuenta pendientes resueltos',
  racha_3: 'Tres días seguidos',
  racha_7: 'Una semana seguida',
  todo_al_dia: 'Todo al día',
  noctambulo: 'Noctámbulo',
};

export const kindLabels: Record<NudgeKind, string> = {
  agente_te_necesita: 'Te necesita',
  agente_fallo: 'Falló',
  tarea_vencida: 'Vencida',
  tarea_vence_hoy: 'Vence hoy',
  tarea_vence_pronto: 'Próxima',
  agenda_proxima: 'Agenda',
  agenda_fallo: 'Agenda falló',
};

const priorityOrder: Record<NudgePriority, number> = { alta: 0, media: 1, baja: 2 };

function pushNudge(list: Nudge[], nudge: Nudge) {
  if (list.some((entry) => entry.id === nudge.id)) return;
  list.push(nudge);
}

function tareaNudge(tarea: TareaCrm, nowMs: number, preferences: Preferences | null): Nudge | null {
  if (tarea.estado === 'hecha' || tarea.estado === 'cancelada') return null;
  const due = dueDate(tarea.vence);
  if (due === null) return null;

  const diff = due - nowMs;
  const today = localDayKey(new Date(nowMs), preferences);
  const dueDay = localDayKey(new Date(due), preferences);
  let kind: NudgeKind;
  let priority: NudgePriority;
  let body: string;

  if (diff < 0) {
    kind = 'tarea_vencida';
    priority = 'alta';
    body = tarea.recordada
      ? 'Ya te lo avisé por el chat. Sigue pendiente.'
      : tarea.detalle || 'Se pasó la fecha.';
  } else if (dueDay === today) {
    kind = 'tarea_vence_hoy';
    priority = diff < 6 * HOUR ? 'alta' : 'media';
    body = tarea.detalle || 'Vence hoy.';
  } else if (diff <= 24 * HOUR) {
    kind = 'tarea_vence_pronto';
    priority = 'media';
    body = tarea.detalle || 'Vence en menos de un día.';
  } else if (diff <= 72 * HOUR) {
    kind = 'tarea_vence_pronto';
    priority = 'baja';
    body = tarea.detalle || 'Vence en los próximos días.';
  } else return null;

  return {
    id: `tarea:${tarea.id}:${tarea.vence ?? tarea.creada}`,
    kind,
    priority,
    title: tarea.titulo,
    body,
    dueAt: tarea.vence,
    silent: Boolean(tarea.recordada),
    action: {
      // Las tareas del CRM viven dentro de su negocio. Si no tiene negocio,
      // no hay una página global donde abrirla: se resuelve desde aquí.
      path: tarea.negocioId ? `/negocios/${tarea.negocioId}` : undefined,
      tareaId: tarea.id,
      negocioId: tarea.negocioId,
    },
  };
}

function agentNudges(
  turns: Turn[],
  tasks: Task[],
  verifications: VerificationRequest[],
  nowMs: number,
): Nudge[] {
  const out: Nudge[] = [];

  for (const request of verifications) {
    out.push({
      id: `verificacion:${request.id}`,
      kind: 'agente_te_necesita',
      priority: 'alta',
      title:
        request.kind === 'otp' ? 'Rous necesita un código' : 'Rous necesita confirmar un pago',
      body: 'Te espera en el chat para continuar.',
      dueAt: null,
      silent: false,
      action: { path: '/' },
    });
  }

  // Las tareas del agente que piden una decisión son más específicas que el
  // turno en espera; si existen, no duplicamos el mismo aviso.
  const needsYou = tasks
    .filter((task) => task.status === 'needs_you')
    .sort((left, right) => Date.parse(right.updatedAt) - Date.parse(left.updatedAt))
    .slice(0, 3);
  for (const task of needsYou) {
    out.push({
      id: `tarea-agente:${task.id}:needs_you`,
      kind: 'agente_te_necesita',
      priority: 'alta',
      title: task.title,
      body: task.question || 'Te espera en el chat.',
      dueAt: null,
      silent: false,
      action: { path: '/', messageId: task.questionMessageId ?? undefined },
    });
  }

  const waiting = turns.find((turn) => turn.status === 'waiting');
  if (waiting && !needsYou.length && !verifications.length)
    out.push({
      id: `turno:${waiting.id}:waiting`,
      kind: 'agente_te_necesita',
      priority: 'alta',
      title: 'Rous ✨ te espera',
      body: 'Hay una pregunta pendiente en el chat.',
      dueAt: null,
      silent: false,
      action: { path: '/' },
    });

  const failedTask = tasks.find(
    (task) => task.status === 'failed' && nowMs - Date.parse(task.updatedAt) < 6 * HOUR,
  );
  if (failedTask)
    out.push({
      id: `tarea-agente:${failedTask.id}:failed`,
      kind: 'agente_fallo',
      priority: 'media',
      title: failedTask.title,
      body: failedTask.result || 'La tarea del agente no terminó bien.',
      dueAt: null,
      silent: false,
      action: { path: '/' },
    });

  const failed = turns.find(
    (turn) =>
      turn.status === 'failed' &&
      turn.finishedAt !== undefined &&
      turn.finishedAt !== null &&
      nowMs - Date.parse(turn.finishedAt) < 6 * HOUR,
  );
  if (failed && !failedTask)
    out.push({
      id: `turno:${failed.id}:failed`,
      kind: 'agente_fallo',
      priority: 'media',
      title: 'Un turno falló',
      body: failed.error || 'El último turno no terminó bien.',
      dueAt: null,
      silent: false,
      action: { path: '/' },
    });
  return out;
}

function scheduleNudges(schedules: Schedule[], nowMs: number): Nudge[] {
  const out: Nudge[] = [];
  for (const schedule of schedules) {
    if (!schedule.enabled) continue;

    const next = dueDate(schedule.nextRun);
    if (next !== null && next > nowMs && next - nowMs <= 90 * MINUTE) {
      out.push({
        id: `agenda:${schedule.id}:${schedule.nextRun}`,
        kind: 'agenda_proxima',
        priority: next - nowMs <= 15 * MINUTE ? 'media' : 'baja',
        title: schedule.title,
        body: 'La agenda se ejecuta pronto.',
        dueAt: schedule.nextRun,
        silent: false,
        action: { path: '/tasks' },
      });
    }

    const last = schedule.lastRun;
    if (last && last.status === 'failed' && last.createdAt) {
      const at = dueDate(last.createdAt);
      if (at !== null && nowMs - at < 24 * HOUR) {
        out.push({
          id: `agenda-fallo:${last.id}`,
          kind: 'agenda_fallo',
          priority: 'media',
          title: schedule.title,
          body: last.error || 'La última ejecución no salió bien.',
          dueAt: last.createdAt,
          silent: false,
          action: { path: '/tasks' },
        });
      }
    }
  }
  return out;
}

export interface DeriveNudgesInput {
  now: Date;
  turns: Turn[];
  tasks?: Task[];
  verifications?: VerificationRequest[];
  tareas: TareaCrm[];
  schedules: Schedule[];
  preferences: Preferences | null;
  integrations: PetIntegrations;
  snoozed: Record<string, number>;
}

/**
 * Convierte lo que Rous ya sabe en avisos que la mascota puede enseñar.
 *
 * Es una función pura: recibe datos y devuelve la lista. No pide nada, no
 * guarda nada y no decide por su cuenta. Así se puede probar y, sobre todo, no
 * se convierte en un segundo sistema de recordatorios que compita con el del
 * backend (`recordatorio_tareas.go`).
 */
export function deriveNudges(input: DeriveNudgesInput): Nudge[] {
  const nowMs = input.now.getTime();
  const list: Nudge[] = [];

  if (input.integrations.chat)
    for (const nudge of agentNudges(
      input.turns,
      input.tasks ?? [],
      input.verifications ?? [],
      nowMs,
    ))
      pushNudge(list, nudge);

  if (input.integrations.tareas)
    for (const tarea of input.tareas) {
      const nudge = tareaNudge(tarea, nowMs, input.preferences);
      if (nudge) pushNudge(list, nudge);
    }

  if (input.integrations.schedules)
    for (const nudge of scheduleNudges(input.schedules, nowMs)) pushNudge(list, nudge);

  return list
    .filter((nudge) => !(input.snoozed[nudge.id] && input.snoozed[nudge.id]! > nowMs))
    .sort((left, right) => {
      const priority = priorityOrder[left.priority] - priorityOrder[right.priority];
      if (priority !== 0) return priority;
      const leftDue = dueDate(left.dueAt) ?? Number.POSITIVE_INFINITY;
      const rightDue = dueDate(right.dueAt) ?? Number.POSITIVE_INFINITY;
      if (leftDue !== rightDue) return leftDue - rightDue;
      return left.title.localeCompare(right.title, 'es');
    })
    .slice(0, 40);
}

export function isWorking(
  turns: Turn[],
  tasks: Task[],
  tareas: TareaCrm[],
  schedules: Schedule[],
) {
  if (turns.some((turn) => turn.status === 'queued' || turn.status === 'running')) return true;
  if (tasks.some((task) => task.status === 'queued' || task.status === 'working')) return true;
  if (tareas.some((tarea) => tarea.estado === 'en-curso')) return true;
  return schedules.some((schedule) => Boolean(schedule.activeRun));
}

export function baseMood(input: {
  turns: Turn[];
  tasks?: Task[];
  tareas: TareaCrm[];
  schedules: Schedule[];
  nudges: Nudge[];
  sleepy: boolean;
}): PetMood {
  if (input.turns.some((turn) => turn.status === 'waiting')) return 'waiting';
  if (input.tasks?.some((task) => task.status === 'needs_you')) return 'waiting';
  if (input.nudges.some((nudge) => nudge.priority === 'alta')) return 'waiting';
  if (isWorking(input.turns, input.tasks ?? [], input.tareas, input.schedules))
    return 'working';
  if (input.sleepy) return 'sleepy';
  return 'idle';
}

export function nextMute(now: Date, mode: 'none' | 'hour' | 'tomorrow') {
  if (mode === 'none') return null;
  if (mode === 'hour') return now.getTime() + HOUR;
  const next = new Date(now);
  next.setDate(next.getDate() + (now.getHours() >= 8 ? 1 : 0));
  next.setHours(8, 0, 0, 0);
  return next.getTime();
}
