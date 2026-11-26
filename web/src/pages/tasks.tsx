import { useEffect, useId, useMemo, useRef, useState } from 'react';
import Markdown from 'react-markdown';
import {
  CalendarClock,
  ChevronDown,
  Circle,
  CircleAlert,
  CircleCheck,
  CircleSlash,
  Clock,
  Globe2,
  Hourglass,
  LoaderCircle,
  LockKeyhole,
  MessageCircle,
  MessageSquare,
} from '../components/icons';
import type {
  Activity,
  Schedule,
  Task,
  TaskDetail,
  WorkspaceCommand,
} from '../shared/contracts';
import { taskHeadline, taskLabels } from '../shared/task-status';
import type { TableroVentas } from '../shared/ventas';
import { InlineName } from '../components/inline-name';
import { WorkspaceCommandDialog, WorkspaceCommandLine } from '../components/workspace-command';
import { pageDataCache } from '../lib/page-data-cache';
import { api } from '../lib/api';
import { PageTitle } from '../components/page-title';
import { NewPlan, PlanToast, ScheduleTask } from '../components/plan-controls';
import { Button, Loading, Notice } from '../components/ui';
import { MessageText } from '../components/message';
import { usePageData } from '../hooks/use-page-data';
import { captureAnalytics } from '../lib/analytics';
import { formatDateTime, useDateFormat } from '../lib/date-format';
import { post, errorMessage } from '../lib/api';
import { ScheduleRow } from './schedule';
import { LiveLine } from '../components/live-line';

const icons = {
  queued: Clock,
  failed: CircleAlert,
  working: LoaderCircle,
  needs_you: MessageCircle,
  waiting: Hourglass,
  scheduled: CalendarClock,
  done: CircleCheck,
  cancelled: CircleSlash,
};
const closed = (task: Task) => task.status === 'done' || task.status === 'cancelled';
const showMessage = (messageId: string) =>
  window.dispatchEvent(new window.CustomEvent('ros:focus-message', { detail: { messageId } }));

function TaskActivity({ id }: { id: string }) {
  const data = usePageData<TaskDetail>(`/api/tasks/${id}`);
  if (data.error) return <Notice>No se pudo cargar la actividad.</Notice>;
  const rows: Array<TaskDetail['events'][number] & { count: number }> = [];
  for (const event of data.data?.events ?? []) {
    const last = rows.at(-1);
    if (
      last &&
      event.type !== 'message' &&
      event.type !== 'step' &&
      last.type === event.type &&
      last.summary === event.summary &&
      last.site === event.site &&
      last.parentRunId === event.parentRunId
    )
      last.count++;
    else rows.push({ ...event, count: 1 });
  }
  return (
    <ol className="task-activity" role="list">
      {rows.map((event) => (
        <li
          key={event.id}
          data-kind={event.type === 'message' || event.type === 'step' ? event.type : 'tool'}
          data-helper={Boolean(event.parentRunId)}
        >
          {event.type === 'message' || event.type === 'step' ? (
            <Markdown allowedElements={[]} unwrapDisallowed>
              {event.summary}
            </Markdown>
          ) : (
            <span>
              {event.type === 'tool_failed' && (
                <CircleAlert size={14} aria-label="Falló" className="task-activity-failed" />
              )}
              {event.parentRunId ? 'Ayudante · ' : ''}
              {event.summary}
              {event.site ? ` · ${event.site}` : ''}
              {event.count > 1 ? ` ×${event.count}` : ''}
            </span>
          )}
        </li>
      ))}
    </ol>
  );
}

function TaskCommands({ id }: { id: string }) {
  const data = usePageData<{ commands: WorkspaceCommand[] }>(`/api/tasks/${id}/commands`);
  const commands = data.data?.commands ?? [];
  const [selected, setSelected] = useState<string | null>(null);
  return (
    <section className="task-commands" aria-label="Comandos del espacio de trabajo">
      <p className="task-commands-where">
        <LockKeyhole size={14} aria-hidden="true" />
        Rous ✨ los ejecuta en su espacio de trabajo aislado. Puedes verlos aquí.
      </p>
      {data.error ? (
        <Notice>{data.error}</Notice>
      ) : !data.data ? (
        <Loading label="Cargando comandos…" />
      ) : !commands.length ? (
        <p className="task-preview-meta">Aún no hay comandos.</p>
      ) : (
        <ol role="list">
          {commands.map((command) => (
            <li
              key={command.id}
              className={
                command.state === 'failed' || (command.exitCode !== null && command.exitCode !== 0)
                  ? 'is-failed'
                  : undefined
              }
            >
              {command.helper && <small>Ayudante</small>}
              <WorkspaceCommandLine command={command} onOpen={() => setSelected(command.id)} />
            </li>
          ))}
        </ol>
      )}
      {selected && <WorkspaceCommandDialog id={selected} onClose={() => setSelected(null)} />}
    </section>
  );
}

export function TaskCard({
  task,
  live,
  onScheduled,
  onReply,
}: {
  task: Task;
  live?: Activity;
  onScheduled?(): void;
  onReply?(): void;
}) {
  const headingId = useId();
  const stuck = task.status === 'failed';
  const [expanded, setExpanded] = useState(stuck);
  useEffect(() => {
    if (stuck) setExpanded(true);
  }, [stuck]);
  const card = useRef<HTMLElement>(null);
  const inChat = Boolean(onReply);
  useEffect(() => {
    if (!inChat) return;
    const open = (event: Event) => {
      const element = card.current;
      if (
        (event as CustomEvent<{ taskId?: unknown }>).detail?.taskId !== task.id ||
        !element?.getClientRects().length
      )
        return;
      event.preventDefault();
      setExpanded(true);
      element.focus({ preventScroll: true });
      element.classList.remove('task-preview-pulse');
      void element.offsetWidth;
      element.classList.add('task-preview-pulse');
    };
    window.addEventListener('ros:open-task', open);
    return () => window.removeEventListener('ros:open-task', open);
  }, [inChat, task.id]);
  const [showActivity, setShowActivity] = useState(false);
  const [showCommands, setShowCommands] = useState(false);
  const [stopping, setStopping] = useState(false);
  const [error, setError] = useState('');
  const format = useDateFormat();
  // un estado que la interfaz no conozca (por ejemplo un backend viejo) no debe
  // tumbar toda la pantalla: se muestra como pendiente y la tarea sigue visible
  const status = task.status in taskLabels ? task.status : 'queued';
  const Icon = icons[status];
  const when = (value: string) => formatDateTime(value, format, { weekday: true });
  const steps = task.steps ?? [];
  const completed =
    task.status === 'done' ? steps.length : Math.min(task.stepIndex ?? 0, steps.length);
  const state = (index: number) =>
    task.status === 'done' || index < completed
      ? 'done'
      : !closed(task) && index === (task.stepIndex ?? 0)
        ? 'current'
        : 'todo';
  const chevron = <ChevronDown size={16} aria-hidden="true" className="task-preview-chevron" />;
  const handoffMessage = task.browserHandoff ? task.questionMessageId : null;
  const startMessage = task.questionMessageId ?? task.messageId;
  const line =
    !onReply && expanded && task.status === 'needs_you'
      ? task.now || 'Esperando tu respuesta'
      : taskHeadline(task);
  const showLive = live && (task.status === 'working' || task.status === 'queued') ? live : null;
  return (
    <article
      ref={card}
      className="task-preview"
      data-status={status}
      data-task-id={task.id}
      onAnimationEnd={(event) => {
        if (event.animationName === 'task-preview-pulse')
          event.currentTarget.classList.remove('task-preview-pulse');
      }}
      aria-labelledby={headingId}
      tabIndex={-1}
      data-message-id={onReply ? task.messageId : undefined}
    >
      <h2 className="task-preview-heading">
        <button
          type="button"
          className="task-preview-head"
          aria-expanded={expanded}
          aria-controls={`${headingId}-body`}
          onClick={() => {
            if (!expanded) captureAnalytics('task_action', { action: 'expand' });
            setExpanded(!expanded);
          }}
        >
          <span className="task-preview-top">
            <span className="task-preview-title" id={headingId}>
              {task.title}
            </span>
            <span className="task-status" data-status={status}>
              <Icon
                size={16}
                aria-hidden="true"
                className={status === 'working' ? 'spin' : undefined}
              />
              {taskLabels[status]}
            </span>
            {chevron}
          </span>
          <span className="task-preview-line">
            {showLive ? (
              <LiveLine item={showLive} />
            ) : (
              <Markdown allowedElements={[]} unwrapDisallowed>
                {line}
              </Markdown>
            )}
          </span>
        </button>
      </h2>
      <div
        className="task-preview-disclosure"
        id={`${headingId}-body`}
        data-open={expanded}
        aria-hidden={!expanded}
        inert={!expanded}
      >
        <div className="task-preview-clip">
          <div className="task-preview-body">
            <InlineName
              value={task.title}
              label="título de la tarea"
              save={async (title) => {
                await api(`/api/tasks/${task.id}`, {
                  method: 'PATCH',
                  body: JSON.stringify({ title }),
                });
                await pageDataCache.refresh('/api/tasks', true);
              }}
            />
            {!onReply && task.status === 'needs_you' && task.question && (
              <div className="task-preview-question">
                <MessageText text={task.question} />
              </div>
            )}
            {closed(task) && task.result && (
              <div className="task-preview-result">
                <MessageText text={task.result} />
              </div>
            )}
            {steps.length > 0 && (
              <ol className="task-preview-steps">
                {steps.map((step, index) => {
                  const progress = state(index);
                  const StepIcon =
                    progress === 'done' ? CircleCheck : progress === 'current' ? Icon : Circle;
                  return (
                    <li
                      key={index}
                      data-state={progress}
                      aria-current={progress === 'current' ? 'step' : undefined}
                    >
                      <StepIcon
                        size={16}
                        aria-hidden="true"
                        className={
                          progress === 'current' && task.status === 'working' ? 'spin' : undefined
                        }
                      />
                      <span>{step}</span>
                    </li>
                  );
                })}
              </ol>
            )}
            <p className="task-preview-meta">
              <Clock size={16} aria-hidden="true" />
              <span>
                {task.closedAt
                  ? `${task.status === 'cancelled' ? 'Detenida' : 'Terminada'} ${formatDateTime(task.closedAt, format)}`
                  : `Started ${formatDateTime(task.createdAt, format)}`}
              </span>
            </p>
            {!closed(task) && (task.waitingFor.length > 0 || task.nextCheck || task.doneWhen) && (
              <ul className="task-facts">
                {task.waitingFor.map((wait) => (
                  <li key={`${wait.who}:${wait.via}`}>
                    <span>Esperando</span>
                    {wait.who} · {wait.via}
                  </li>
                ))}
                {task.nextCheck && (
                  <li>
                    <span>Próxima comprobación</span>
                    {when(task.nextCheck)}
                  </li>
                )}
                {task.doneWhen && (
                  <li>
                    <span>Listo cuando</span>
                    {task.doneWhen}
                  </li>
                )}
              </ul>
            )}
            {(task.revision ?? 0) > (task.appliedRevision ?? 0) && !closed(task) && (
              <p className="task-preview-meta">Novedad para ti en cola</p>
            )}
            <div className="task-preview-actions">
              {handoffMessage ? (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    captureAnalytics('task_action', { action: 'open_browser' });
                    showMessage(handoffMessage);
                  }}
                >
                  <Globe2 size={16} aria-hidden="true" />
                  Abrir el navegador
                </Button>
              ) : onReply ? (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    captureAnalytics('task_action', { action: 'reply' });
                    onReply();
                  }}
                >
                  Reply
                </Button>
              ) : (
                startMessage && (
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => {
                      captureAnalytics('task_action', { action: 'show_in_chat' });
                      showMessage(startMessage);
                    }}
                  >
                    <MessageSquare size={16} aria-hidden="true" />
                    Ver en el chat
                  </Button>
                )
              )}
              <Button
                variant="ghost"
                size="sm"
                aria-expanded={showActivity}
                onClick={() => {
                  if (!showActivity) captureAnalytics('task_action', { action: 'show_activity' });
                  setShowActivity(!showActivity);
                }}
              >
                {showActivity ? 'Ocultar actividad' : 'Ver actividad'}
              </Button>
              <Button
                variant="ghost"
                size="sm"
                aria-expanded={showCommands}
                onClick={() => {
                  if (!showCommands) captureAnalytics('task_action', { action: 'show_commands' });
                  setShowCommands(!showCommands);
                }}
              >
                {showCommands ? 'Ocultar comandos' : 'Ver comandos'}
              </Button>
              {!closed(task) && (
                <Button
                  variant="ghost"
                  size="sm"
                  disabled={stopping}
                  onClick={async () => {
                    captureAnalytics('task_action', { action: 'stop' });
                    setStopping(true);
                    setError('');
                    try {
                      await post(`/api/tasks/${task.id}/stop`);
                    } catch (cause) {
                      setError(errorMessage(cause));
                    } finally {
                      setStopping(false);
                    }
                  }}
                >
                  {stopping ? 'Deteniendo…' : 'Detener esta tarea'}
                </Button>
              )}
            </div>
            {error && <Notice>{error}</Notice>}
            {showActivity && <TaskActivity id={task.id} />}
            {showCommands && <TaskCommands id={task.id} />}
            {task.status === 'done' && <ScheduleTask taskId={task.id} onCreated={onScheduled} />}
          </div>
        </div>
      </div>
    </article>
  );
}

function LoadError({
  what,
  refreshing,
  retry,
}: {
  what: string;
  refreshing: boolean;
  retry(): Promise<unknown>;
}) {
  return (
    <Notice>
      No se pudo cargar {what}.{' '}
      <Button variant="ghost" size="sm" disabled={refreshing} onClick={() => void retry()}>
        {refreshing ? 'Reintentando…' : 'Reintentar'}
      </Button>
    </Notice>
  );
}

function Pending({ label }: { label: string }) {
  return (
    <div role="status">
      <Loading label={label} />
    </div>
  );
}

export function Scheduled({
  onAsk,
  activity = [],
}: {
  onAsk(text: string): void;
  activity?: Activity[];
}) {
  const schedules = usePageData<Schedule[]>('/api/schedules');
  // Los filtros de la agenda: por cuando vence y de qué negocio es. La URL
  // lleva los filtros para que la vista se pueda compartir tal cual.
  const [vencimiento, setVencimiento] = useState('');
  const [negocio, setNegocio] = useState('');
  const consulta = useMemo(() => {
    const params = new URLSearchParams();
    if (vencimiento) params.set('vencimiento', vencimiento);
    if (negocio) params.set('negocio', negocio);
    const texto = params.toString();
    return texto ? `/api/tasks?${texto}` : '/api/tasks';
  }, [vencimiento, negocio]);
  const tasks = usePageData<Task[]>(consulta);
  const tablero = usePageData<TableroVentas>('/api/ventas/tablero');
  const negocios = useMemo(() => {
    const lista: { id: number; titulo: string }[] = [];
    for (const columna of tablero.data?.columnas ?? []) {
      for (const negocio of columna.negocios ?? []) {
        if (negocio.idInterno) lista.push({ id: negocio.idInterno, titulo: negocio.titulo });
      }
    }
    return lista;
  }, [tablero.data]);
  const open = (tasks.data ?? []).filter((task) => !closed(task));
  const upcoming = (schedules.data ?? [])
    .filter((schedule) => schedule.enabled && schedule.nextRun)
    .sort((a, b) => a.nextRun!.localeCompare(b.nextRun!) || a.id.localeCompare(b.id));
  const inactive = (schedules.data ?? []).filter((schedule) => !upcoming.includes(schedule));
  const empty = Boolean(schedules.data && !schedules.data.length);
  return (
    <div className="content-page secondary-page tasks-page">
      <PlanToast />
      <header className="page-heading secondary-heading">
        <PageTitle path="/tasks" />
        <div className="secondary-heading-actions">
          <Button variant="ghost" size="sm" onClick={() => onAsk('Enséñame mis reglas')}>
            Reglas
          </Button>
          {!empty && <NewPlan onAsk={onAsk} />}
        </div>
      </header>
      {schedules.error && (
        <LoadError what="las programaciones" refreshing={schedules.refreshing} retry={schedules.refresh} />
      )}
      {tasks.error && (
        <LoadError what="las tareas" refreshing={tasks.refreshing} retry={tasks.refresh} />
      )}
      <div className="tasks-filtros">
        <div className="tasks-filtro-grupo" role="group" aria-label="Filtrar por vencimiento">
          {(
            [
              ['', 'Todas'],
              ['vencidas', 'Vencidas'],
              ['hoy', 'Hoy'],
              ['manana', 'Mañana'],
              ['semana', 'Esta semana'],
              ['sin_fecha', 'Sin fecha'],
            ] as const
          ).map(([valor, etiqueta]) => (
            <button
              key={valor}
              type="button"
              className={`tasks-chip ${vencimiento === valor ? 'is-active' : ''}`}
              aria-pressed={vencimiento === valor}
              onClick={() => setVencimiento(valor)}
            >
              {etiqueta}
            </button>
          ))}
        </div>
        <label className="tasks-filtro-negocio">
          <span className="sr-only">Filtrar por negocio</span>
          <select
            className="input"
            value={negocio}
            onChange={(evento) => setNegocio(evento.target.value)}
          >
            <option value="">Todos los negocios</option>
            {negocios.map((item) => (
              <option key={item.id} value={item.id}>
                {item.titulo}
              </option>
            ))}
          </select>
        </label>
      </div>

      {open.length > 0 && (
        <div className="saved-plan-list open-task-list">
          {open.map((task) => (
            <TaskCard
              key={task.id}
              task={task}
              live={activity.find((item) => item.taskId === task.id)}
            />
          ))}
        </div>
      )}
      {!schedules.data ? (
        schedules.loading && <Pending label="Cargando programaciones…" />
      ) : (
        <>
          {upcoming.length ? (
            <div className="saved-plan-list">
              {upcoming.map((schedule) => (
                <ScheduleRow key={schedule.id} schedule={schedule} onAsk={onAsk} />
              ))}
            </div>
          ) : empty ? (
            <section className="schedule-empty" aria-labelledby="schedule-empty-title">
              <span className="schedule-empty-icon" aria-hidden="true">
                <CalendarClock size={32} />
              </span>
              <h2 id="schedule-empty-title">Tu primera programación</h2>
              <p>
                Configura un recordatorio, un resumen periódico o un punto de control. Rous ✨ te ayuda a
                decidir qué hacer y cuándo.
              </p>
              <NewPlan onAsk={onAsk} />
              <span className="schedule-empty-note">Empieza con una conversación.</span>
            </section>
          ) : (
            <p className="muted">No hay programaciones próximas.</p>
          )}
          {inactive.length > 0 && (
            <details className="schedule-inactive" open={!upcoming.length}>
              <summary>
                Inactivas <span>{inactive.length}</span>
                <ChevronDown size={16} aria-hidden="true" />
              </summary>
              <div className="saved-plan-list">
                {inactive.map((schedule) => (
                  <ScheduleRow key={schedule.id} schedule={schedule} onAsk={onAsk} />
                ))}
              </div>
            </details>
          )}
        </>
      )}
    </div>
  );
}
