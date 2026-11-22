import type { ReactNode } from 'react';
import {
  CalendarClock,
  Check,
  CircleAlert,
  Clock,
  MessageCircle,
  Minimize2,
  Settings,
  Sparkles,
  X,
} from '../icons';
import { formatDateTime } from '../../lib/date-format';
import { kindLabels } from '../../lib/pet/model';
import type { LevelInfo } from '../../lib/pet/progress';
import { petOption } from '../../lib/pet/catalog';
import type { Nudge, NudgeKind, PetSave } from '../../lib/pet/types';

function iconFor(kind: NudgeKind): ReactNode {
  switch (kind) {
    case 'agente_te_necesita':
      return <MessageCircle size={14} aria-hidden="true" />;
    case 'agenda_proxima':
      return <Clock size={14} aria-hidden="true" />;
    case 'tarea_vence_hoy':
    case 'tarea_vence_pronto':
    case 'agenda_fallo':
      return <CalendarClock size={14} aria-hidden="true" />;
    default:
      return <CircleAlert size={14} aria-hidden="true" />;
  }
}

function actionLabel(nudge: Nudge) {
  if (nudge.action.tareaId) return 'Abrir';
  if (nudge.kind === 'agente_te_necesita' || nudge.kind === 'agente_fallo') return 'Ver chat';
  return 'Abrir';
}

function dueLabel(nudge: Nudge, timeZone: string | null) {
  if (!nudge.dueAt) return null;
  const parsed = Date.parse(nudge.dueAt);
  if (!Number.isFinite(parsed)) return null;
  return formatDateTime(nudge.dueAt, undefined, {
    timeZone: timeZone ?? undefined,
    weekday: true,
  });
}

export function PetPanel({
  save,
  nudges,
  level,
  timeZone,
  busyId,
  onClose,
  onOpen,
  onComplete,
  onSnooze,
  onSnoozeAll,
  onOpenPath,
  onSettings,
  onHide,
  onCollapse,
  panelRef,
}: {
  save: PetSave;
  nudges: Nudge[];
  level: LevelInfo;
  timeZone: string | null;
  busyId: number | null;
  onClose(): void;
  onOpen(nudge: Nudge): void;
  onComplete(nudge: Nudge): void;
  onSnooze(nudge: Nudge): void;
  onSnoozeAll(): void;
  onOpenPath(path: string): void;
  onSettings(): void;
  onHide(): void;
  onCollapse(): void;
  panelRef: React.RefObject<HTMLDivElement | null>;
}) {
  const petKind = save.spriteUrl ? 'Mascota importada' : petOption(save.petId).kind;
  const groups = [
    { id: 'ahora', title: 'Ahora', items: nudges.filter((nudge) => nudge.priority === 'alta') },
    { id: 'hoy', title: 'Hoy', items: nudges.filter((nudge) => nudge.priority === 'media') },
    { id: 'pronto', title: 'Próximamente', items: nudges.filter((nudge) => nudge.priority === 'baja') },
  ].filter((group) => group.items.length);

  return (
    <div
      ref={panelRef}
      className="pet-panel"
      role="dialog"
      aria-label={`Pendientes de ${save.name}`}
      tabIndex={-1}
    >
      <header className="pet-panel-head">
        <div className="pet-panel-id">
          <span className="pet-level-chip">Nv. {level.level}</span>
          <span className="pet-panel-title">
            <strong>{save.name}</strong>
            <span>
              {level.name} · {petKind} ✨
            </span>
          </span>
        </div>
        <button type="button" className="pet-icon-button" aria-label="Cerrar" onClick={onClose}>
          <X size={16} aria-hidden="true" />
        </button>
      </header>

      <div className="pet-level">
        <div
          className="pet-level-track"
          role="progressbar"
          aria-label="Progreso de la mascota"
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={Math.round(level.progress * 100)}
        >
          <span style={{ width: `${Math.round(level.progress * 100)}%` }} />
        </div>
        <p className="pet-level-meta">
          <span>{level.nextName ? `${level.xpToNext} XP para ${level.nextName}` : 'Nivel máximo'}</span>
          <span>
            {save.xp} XP · racha {save.streakDays} d
          </span>
        </p>
      </div>

      <div className="pet-panel-body">
        {!nudges.length ? (
          <div className="pet-panel-empty">
            <Sparkles size={22} aria-hidden="true" />
            <strong>Todo al día</strong>
            <p>No hay tareas vencidas ni agenda cerca. Yo me quedo por aquí.</p>
          </div>
        ) : (
          groups.map((group) => (
            <section key={group.id} className="pet-group" aria-label={group.title}>
              <h3 className="pet-group-title">{group.title}</h3>
              <ul className="pet-nudge-list">
                {group.items.map((nudge) => {
                  const due = dueLabel(nudge, timeZone);
                  return (
                    <li
                      key={nudge.id}
                      className="pet-nudge"
                      data-priority={nudge.priority}
                    >
                      <span className="pet-nudge-icon">{iconFor(nudge.kind)}</span>
                      <div className="pet-nudge-text">
                        <strong>{nudge.title}</strong>
                        <span>
                          {kindLabels[nudge.kind]}
                          {due ? ` · ${due}` : ''}
                          {nudge.silent ? ' · ya avisado en el chat' : ''}
                        </span>
                        {nudge.body && <p>{nudge.body}</p>}
                      </div>
                      <div className="pet-nudge-actions">
                        {nudge.action.path && (
                          <button
                            type="button"
                            className="pet-nudge-action"
                            onClick={() => onOpen(nudge)}
                          >
                            {actionLabel(nudge)}
                          </button>
                        )}
                        {nudge.action.tareaId !== undefined && (
                          <button
                            type="button"
                            className="pet-nudge-action"
                            data-primary="true"
                            disabled={busyId === nudge.action.tareaId}
                            onClick={() => onComplete(nudge)}
                          >
                            {busyId === nudge.action.tareaId ? '…' : 'Hecha'}
                          </button>
                        )}
                        <button
                          type="button"
                          className="pet-nudge-action"
                          aria-label={`Posponer ${nudge.title}`}
                          title="Posponer una hora"
                          onClick={() => onSnooze(nudge)}
                        >
                          <Clock size={12} aria-hidden="true" />
                        </button>
                      </div>
                    </li>
                  );
                })}
              </ul>
            </section>
          ))
        )}
      </div>

      <footer className="pet-panel-foot">
        <button type="button" className="pet-foot-button" onClick={() => onOpenPath('/tasks')}>
          <CalendarClock size={12} aria-hidden="true" /> Agenda
        </button>
        <button type="button" className="pet-foot-button" onClick={onSnoozeAll}>
          <Clock size={12} aria-hidden="true" /> Silenciar 1 h
        </button>
        <button type="button" className="pet-foot-button" onClick={onSettings}>
          <Settings size={12} aria-hidden="true" /> Ajustes
        </button>
        <button type="button" className="pet-foot-button" onClick={onCollapse}>
          <Minimize2 size={12} aria-hidden="true" /> Minimizar
        </button>
        <button type="button" className="pet-foot-button" onClick={onHide}>
          Ocultar
        </button>
        {save.achievements.length > 0 && (
          <span
            className="pet-foot-button"
            title="Logros desbloqueados"
            style={{ cursor: 'default', marginLeft: 'auto' }}
          >
            <Check size={12} aria-hidden="true" /> {save.achievements.length}
          </span>
        )}
      </footer>
    </div>
  );
}
