import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import type { AppState, Schedule } from '../../shared/contracts';
import type { AccountPreferences } from '../../shared/account';
import { usePageData } from '../../hooks/use-page-data';
import { api, errorMessage } from '../../lib/api';
import { browserNotificationQuietTime } from '../../lib/browser-notifications';
import { navigate } from '../../lib/navigation';
import {
  achievementLabels,
  baseMood,
  deriveNudges,
  isNight,
  localDayKey,
  moodLine,
  nudgeLine,
  pendingLine,
} from '../../lib/pet/model';
import {
  applyAward,
  levelInfo,
  unlockTodoAlDia,
  XP_TAREA,
  XP_TURNO,
} from '../../lib/pet/progress';
import { spriteUrlFor } from '../../lib/pet/catalog';
import { useSpritePack } from '../../lib/pet/sprite';
import { petStore, updatePet, usePetSave } from '../../lib/pet/store';
import type {
  AchievementId,
  Award,
  Nudge,
  PetMood,
  TareasResponse,
} from '../../lib/pet/types';
import { PetPanel } from './pet-panel';
import { PetSprite } from './pet-sprite';
import { RousCat } from './rous-cat';

const HOUR = 60 * 60 * 1000;
const EMPTY_TURNS: AppState['turns'] = [];
const EMPTY_TASKS: NonNullable<AppState['tasks']> = [];
const EMPTY_VERIFICATIONS: NonNullable<AppState['verificationRequests']> = [];
const EMPTY_SCHEDULES: Schedule[] = [];
const EMPTY_TAREAS: TareasResponse['tareas'] = [];

/** Mantiene la mascota completa dentro de la ventana, sin recortarse. */
function clampPosition(x: number, y: number, size: number) {
  const margin = size / 2 + 8;
  const minX = margin / window.innerWidth;
  const maxX = 1 - margin / window.innerWidth;
  const minY = margin / window.innerHeight;
  const maxY = 1 - margin / window.innerHeight;
  return {
    x: Math.max(minX, Math.min(maxX, x)),
    y: Math.max(minY, Math.min(maxY, y)),
  };
}

export function PetOverlay({
  ownerId,
  state,
  onOpenSettings,
}: {
  ownerId: string;
  state: AppState | null;
  onOpenSettings(): void;
}) {
  const save = usePetSave(ownerId);
  const sprite = useSpritePack(spriteUrlFor(save));
  const tareasData = usePageData<TareasResponse>('/api/tareas?abiertas=false');
  const schedulesData = usePageData<Schedule[]>('/api/schedules');
  const preferencesData = usePageData<AccountPreferences>('/api/preferences');

  const [now, setNow] = useState(() => new Date());
  useEffect(() => {
    const timer = window.setInterval(() => setNow(new Date()), 30_000);
    const onResize = () => setNow(new Date());
    window.addEventListener('resize', onResize);
    return () => {
      window.clearInterval(timer);
      window.removeEventListener('resize', onResize);
    };
  }, []);

  useEffect(() => {
    const timer = window.setTimeout(() => setNow(new Date()), 5000);
    return () => window.clearTimeout(timer);
  }, []);

  const preferences = preferencesData.data;
  const tareas = tareasData.data?.tareas ?? EMPTY_TAREAS;
  const schedules = schedulesData.data ?? EMPTY_SCHEDULES;
  const turns = state?.turns ?? EMPTY_TURNS;
  const tasks = state?.tasks ?? EMPTY_TASKS;
  const verifications = state?.verificationRequests ?? EMPTY_VERIFICATIONS;

  const quiet =
    Boolean(preferences && browserNotificationQuietTime(preferences, now)) ||
    Boolean(preferences?.proactivePaused) ||
    Boolean(save.mutedUntil && save.mutedUntil > now.getTime());
  const sleepy = quiet || isNight(now, preferences);

  const signalsReady =
    state !== null && tareasData.data !== undefined && schedulesData.data !== undefined;

  // `rawNudges` es la agenda real, sin posposiciones. Sirve para no celebrar
  // "todo al día" cuando el usuario solo pospuso los avisos.
  const rawNudges = useMemo(
    () =>
      deriveNudges({
        now,
        turns,
        tasks,
        verifications,
        tareas,
        schedules,
        preferences: preferences ?? null,
        integrations: save.integrations,
        snoozed: {},
      }),
    [
      now,
      turns,
      tasks,
      verifications,
      tareas,
      schedules,
      preferences,
      save.integrations,
    ],
  );

  const nudges = useMemo(
    () =>
      rawNudges.filter(
        (nudge) => !(save.snoozed[nudge.id] && save.snoozed[nudge.id]! > now.getTime()),
      ),
    [rawNudges, save.snoozed, now],
  );

  const base = useMemo(
    () =>
      baseMood({
        turns,
        tasks,
        tareas,
        schedules,
        nudges,
        sleepy,
      }),
    [turns, tasks, tareas, schedules, nudges, sleepy],
  );

  const [burst, setBurst] = useState<PetMood | null>(null);
  const burstTimer = useRef<number | undefined>(undefined);
  const flash = useCallback((mood: PetMood, ms = 2600) => {
    window.clearTimeout(burstTimer.current);
    setBurst(mood);
    burstTimer.current = window.setTimeout(() => setBurst(null), ms);
  }, []);
  useEffect(() => () => window.clearTimeout(burstTimer.current), []);
  const mood = burst ?? base;

  const [bubble, setBubble] = useState('');
  const bubbleTimer = useRef<number | undefined>(undefined);
  const showBubble = useCallback((text: string, ms = 7000) => {
    if (!text) return;
    window.clearTimeout(bubbleTimer.current);
    setBubble(text);
    bubbleTimer.current = window.setTimeout(() => setBubble(''), ms);
  }, []);
  useEffect(() => () => window.clearTimeout(bubbleTimer.current), []);
  useEffect(() => {
    if (!quiet) return;
    window.clearTimeout(bubbleTimer.current);
    setBubble('');
  }, [quiet]);

  const latest = useRef({ save, base, quiet, nudges, showBubble });
  latest.current = { save, base, quiet, nudges, showBubble };

  // Saludo una vez por montaje, y solo si no hay algo urgente que decir.
  useEffect(() => {
    const timer = window.setTimeout(() => {
      const current = latest.current;
      if (current.quiet || !current.save.enabled) return;
      if (current.nudges.some((nudge) => nudge.priority === 'alta' && !nudge.silent)) return;
      const count = current.nudges.length;
      current.showBubble(
        count
          ? pendingLine(current.save.voice, count)
          : moodLine(current.save.voice, current.base, `${ownerId}:hola`),
        6000,
      );
    }, 1500);
    return () => window.clearTimeout(timer);
  }, [ownerId]);

  const previousMood = useRef<PetMood | null>(null);
  useEffect(() => {
    const previous = previousMood.current;
    previousMood.current = base;
    if (!previous || previous === base) return;
    if (quiet || base === 'idle') return;
    if (
      base === 'waiting' &&
      !latest.current.nudges.some((nudge) => nudge.priority === 'alta' && !nudge.silent)
    )
      return;
    showBubble(
      moodLine(save.voice, base, `${ownerId}:${base}:${Math.floor(now.getTime() / 60_000)}`),
      6000,
    );
  }, [base, quiet, save.voice, ownerId, now, showBubble]);

  const highSignature = nudges
    .filter((nudge) => nudge.priority === 'alta' && !nudge.silent)
    .map((nudge) => nudge.id)
    .join('|');
  useEffect(() => {
    if (quiet) return;
    const fresh = latest.current.nudges.filter(
      (nudge) => nudge.priority === 'alta' && !nudge.silent && !latest.current.save.seen[nudge.id],
    );
    if (!fresh.length) return;
    showBubble(nudgeLine(latest.current.save.voice, fresh[0]!), 9000);
  }, [highSignature, quiet, showBubble]);

  const petSize = save.collapsed ? 56 : 104;
  const [panelOpen, setPanelOpen] = useState(false);
  const [busyId, setBusyId] = useState<number | null>(null);
  const petRef = useRef<HTMLButtonElement>(null);
  const panelRef = useRef<HTMLDivElement>(null);

  // Abrir el panel marca lo visible como visto: el globo no vuelve a insistir,
  // pero el aviso sigue en la lista hasta que se resuelve.
  useEffect(() => {
    if (!panelOpen) return;
    const current = petStore.get(ownerId);
    const at = Date.now();
    let changed = false;
    const seen = { ...current.seen };
    for (const nudge of nudges) {
      if (!seen[nudge.id]) {
        seen[nudge.id] = at;
        changed = true;
      }
    }
    if (changed) petStore.set(ownerId, { ...current, seen });
  }, [panelOpen, nudges, ownerId]);

  // Premios por trabajo terminado. Solo lo posterior a la instalación: no se
  // paga por el historial que ya existía cuando se adoptó la mascota.
  const preferencesRef = useRef(preferences);
  preferencesRef.current = preferences;
  const quietRef = useRef(quiet);
  quietRef.current = quiet;

  useEffect(() => {
    const current = petStore.get(ownerId);
    const awards: Award[] = [];
    const prefs = preferencesRef.current;

    for (const tarea of tareas) {
      if (tarea.estado !== 'hecha' || !tarea.cerrada) continue;
      const at = Date.parse(tarea.cerrada);
      if (!Number.isFinite(at) || at + 1000 < current.installedAt) continue;
      const awardId = `tarea:${tarea.id}:${tarea.cerrada}`;
      if (current.awarded.includes(awardId)) continue;
      awards.push({
        id: awardId,
        xp: XP_TAREA,
        at,
        day: localDayKey(new Date(at), prefs),
        label: tarea.titulo,
      });
    }

    for (const turn of turns) {
      if (turn.status !== 'succeeded' || !turn.finishedAt) continue;
      const at = Date.parse(turn.finishedAt);
      if (!Number.isFinite(at) || at + 1000 < current.installedAt) continue;
      if (current.awarded.includes(`turno:${turn.id}`)) continue;
      awards.push({
        id: `turno:${turn.id}`,
        xp: XP_TURNO,
        at,
        day: localDayKey(new Date(at), prefs),
        label: 'Turno completado',
      });
    }

    if (!awards.length) return;
    awards.sort((left, right) => left.at - right.at);

    let next = current;
    let leveledUp = false;
    const unlocked = new Set<AchievementId>();
    for (const award of awards) {
      const result = applyAward(next, award);
      next = result.save;
      leveledUp ||= result.leveledUp;
      for (const id of result.unlocked) unlocked.add(id);
    }
    petStore.set(ownerId, next);

    if (quietRef.current) return;
    if (leveledUp) {
      flash('levelup', 3200);
      showBubble(`¡Subí a ${levelInfo(next.xp).name}!`, 9000);
    } else {
      flash('celebrate');
      const first = [...unlocked][0];
      showBubble(
        first
          ? `Logro: ${achievementLabels[first] ?? first}`
          : `${awards[0]!.label}: +${awards[0]!.xp} XP`,
        8000,
      );
    }
  }, [tareas, turns, ownerId, flash, showBubble]);

  useEffect(() => {
    if (!signalsReady) return;
    const current = petStore.get(ownerId);
    const pending = rawNudges.length > 0;
    if (pending && !current.hadPending) {
      petStore.set(ownerId, { ...current, hadPending: true });
      return;
    }
    if (pending || !current.hadPending) return;
    const result = unlockTodoAlDia(current, localDayKey(now, preferencesRef.current));
    petStore.set(ownerId, result.save);
    if (quietRef.current) return;
    flash(result.leveledUp ? 'levelup' : 'celebrate', 2800);
    showBubble('Todo al día. Bien ahí.', 8000);
  }, [signalsReady, rawNudges.length, now, ownerId, flash, showBubble]);

  useEffect(() => {
    if (!panelOpen) return;
    const onPointerDown = (event: PointerEvent) => {
      const target = event.target as Node;
      if (panelRef.current?.contains(target)) return;
      if (petRef.current?.contains(target)) return;
      setPanelOpen(false);
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key !== 'Escape') return;
      event.preventDefault();
      setPanelOpen(false);
    };
    document.addEventListener('pointerdown', onPointerDown);
    window.addEventListener('keydown', onKeyDown);
    return () => {
      document.removeEventListener('pointerdown', onPointerDown);
      window.removeEventListener('keydown', onKeyDown);
    };
  }, [panelOpen]);

  useEffect(() => {
    if (!panelOpen) return;
    const frame = window.requestAnimationFrame(() =>
      panelRef.current?.focus({ preventScroll: true }),
    );
    return () => window.cancelAnimationFrame(frame);
  }, [panelOpen]);

  const [dragPos, setDragPos] = useState<{ x: number; y: number } | null>(null);
  const [dragging, setDragging] = useState(false);
  const drag = useRef<{
    pointerId: number;
    startX: number;
    startY: number;
    originX: number;
    originY: number;
    moved: boolean;
  } | null>(null);

  function openPanel() {
    setPanelOpen(true);
    if (save.collapsed) updatePet(ownerId, (current) => ({ ...current, collapsed: false }));
  }

  function closePanel() {
    setPanelOpen(false);
    petRef.current?.focus({ preventScroll: true });
  }

  function onPointerDown(event: React.PointerEvent<HTMLButtonElement>) {
    if (event.pointerType === 'mouse' && event.button !== 0) return;
    if (window.matchMedia?.('(max-width: 640px)').matches) {
      event.preventDefault();
      if (panelOpen) closePanel();
      else openPanel();
      return;
    }
    event.currentTarget.setPointerCapture(event.pointerId);
    drag.current = {
      pointerId: event.pointerId,
      startX: event.clientX,
      startY: event.clientY,
      originX: clampPosition(save.position.x, save.position.y, petSize).x,
      originY: clampPosition(save.position.x, save.position.y, petSize).y,
      moved: false,
    };
    setDragging(true);
  }

  function onPointerMove(event: React.PointerEvent<HTMLButtonElement>) {
    const current = drag.current;
    if (!current || current.pointerId !== event.pointerId) return;
    const dx = event.clientX - current.startX;
    const dy = event.clientY - current.startY;
    if (!current.moved && Math.hypot(dx, dy) > 5) current.moved = true;
    if (!current.moved) return;
    setDragPos(
      clampPosition(
        current.originX + dx / window.innerWidth,
        current.originY + dy / window.innerHeight,
        petSize,
      ),
    );
  }

  function finishDrag(event: React.PointerEvent<HTMLButtonElement>) {
    const current = drag.current;
    if (!current || current.pointerId !== event.pointerId) return;
    drag.current = null;
    setDragging(false);
    setDragPos(null);
    if (current.moved) {
      const dx = event.clientX - current.startX;
      const dy = event.clientY - current.startY;
      const position = clampPosition(
        current.originX + dx / window.innerWidth,
        current.originY + dy / window.innerHeight,
        petSize,
      );
      updatePet(ownerId, (saved) => ({ ...saved, position }));
      return;
    }
    if (panelOpen) closePanel();
    else openPanel();
  }

  function onPointerCancel() {
    drag.current = null;
    setDragging(false);
    setDragPos(null);
  }

  function openNudge(nudge: Nudge) {
    setPanelOpen(false);
    if (nudge.action.messageId)
      window.dispatchEvent(
        new CustomEvent('ros:focus-message', {
          detail: { messageId: nudge.action.messageId },
        }),
      );
    if (nudge.action.path) navigate(nudge.action.path);
    else if (nudge.kind === 'agente_te_necesita' || nudge.kind === 'agente_fallo') navigate('/');
  }

  async function completeNudge(nudge: Nudge) {
    const tareaId = nudge.action.tareaId;
    if (tareaId === undefined) return;
    setBusyId(tareaId);
    try {
      await api(`/api/tareas/${tareaId}/terminar`, { method: 'POST' });
      await tareasData.refresh();
    } catch (cause) {
      showBubble(errorMessage(cause), 9000);
    } finally {
      setBusyId(null);
    }
  }

  function snoozeNudge(nudge: Nudge) {
    const until = Date.now() + HOUR;
    updatePet(ownerId, (current) => ({
      ...current,
      snoozed: { ...current.snoozed, [nudge.id]: until },
    }));
    showBubble('Lo dejo para luego.', 5000);
  }

  function snoozeAll() {
    const until = Date.now() + HOUR;
    const snoozed = { ...save.snoozed };
    for (const nudge of nudges) snoozed[nudge.id] = until;
    updatePet(ownerId, (current) => ({
      ...current,
      snoozed,
      mutedUntil: until,
    }));
    setPanelOpen(false);
  }

  function hidePet() {
    setPanelOpen(false);
    updatePet(ownerId, (current) => ({ ...current, enabled: false }));
  }

  function collapsePet() {
    setPanelOpen(false);
    updatePet(ownerId, (current) => ({ ...current, collapsed: true }));
  }

  function openSettings() {
    setPanelOpen(false);
    onOpenSettings();
  }

  if (!save.enabled) return null;

  const position = dragPos ?? clampPosition(save.position.x, save.position.y, petSize);
  const size = petSize;
  const horizontal = position.x >= 0.5 ? 'right' : 'left';
  const vertical = position.y <= 0.5 ? 'down' : 'up';
  const pending = nudges.length;
  const urgent = nudges.some((nudge) => nudge.priority === 'alta');
  const level = levelInfo(save.xp);

  return createPortal(
    <div
      className="pet-root"
      data-horizontal={horizontal}
      data-vertical={vertical}
      style={{ left: `${position.x * 100}%`, top: `${position.y * 100}%` }}
    >
      <div className="pet-anchor">
        {!panelOpen && bubble && (
          <span className="pet-bubble" role="status" aria-live="polite">
            {bubble}
          </span>
        )}

        <button
          ref={petRef}
          type="button"
          className="pet-button"
          data-dragging={dragging}
          data-collapsed={save.collapsed}
          aria-label={
            pending
              ? `Abrir pendientes de ${save.name}: ${pending}`
              : `Abrir a ${save.name}, tu mascota`
          }
          aria-expanded={panelOpen}
          onPointerDown={onPointerDown}
          onPointerMove={onPointerMove}
          onPointerUp={finishDrag}
          onPointerCancel={onPointerCancel}
          onKeyDown={(event) => {
            if (event.key !== 'Enter' && event.key !== ' ') return;
            event.preventDefault();
            if (panelOpen) closePanel();
            else openPanel();
          }}
        >
          {sprite.pack ? (
            <PetSprite pack={sprite.pack} mood={mood} size={size} />
          ) : (
            <RousCat mood={mood} size={size} />
          )}
          {pending > 0 && (
            <span className="pet-badge" data-priority={urgent ? 'alta' : 'media'} aria-hidden="true">
              {pending > 9 ? '9+' : pending}
            </span>
          )}
        </button>

        <span className="sr-only" role="status" aria-live="polite">
          {pending
            ? `${pending} ${pending === 1 ? 'pendiente' : 'pendientes'} para ${save.name}`
            : `${save.name} no tiene pendientes`}
        </span>
      </div>

      {panelOpen && (
        <PetPanel
          panelRef={panelRef}
          save={save}
          nudges={nudges}
          level={level}
          timeZone={preferences?.timeZone ?? null}
          busyId={busyId}
          onClose={closePanel}
          onOpen={openNudge}
          onComplete={(nudge) => void completeNudge(nudge)}
          onSnooze={snoozeNudge}
          onSnoozeAll={snoozeAll}
          onOpenPath={(path) => {
            setPanelOpen(false);
            navigate(path);
          }}
          onSettings={openSettings}
          onHide={hidePet}
          onCollapse={collapsePet}
        />
      )}
    </div>,
    document.body,
  );
}
