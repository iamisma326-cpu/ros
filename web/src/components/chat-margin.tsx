import { useMemo } from 'react';
import { ArrowUpRight, CalendarClock, Check } from './icons';
import { usePageData } from '../hooks/use-page-data';
import { formatClockTime, formatTime, useBrowserDateFormat } from '../lib/date-format';
import type { Connection, Schedule, Task } from '../shared/contracts';
import { navigate } from '../lib/navigation';

type MemoryNote = { path: string; area: string; title: string; content: string; updatedAt: string };
type MemoryView = { notes: MemoryNote[] };

/**
 * el margen derecho del chat.
 *
 * no es decoración: son las tres cosas que se miran mientras se habla con
 * Rous — qué toca hoy, qué apps están conectadas y la última nota que
 * escribió en su memoria. todo sale de las mismas rutas que usan Agenda,
 * Apps y Memoria, así que si aquí aparece algo, está en su pantalla.
 */
export function ChatMargin() {
  const tasks = usePageData<Task[]>('/api/tasks');
  const schedules = usePageData<Schedule[]>('/api/schedules');
  const apps = usePageData<Connection[]>('/api/apps');
  const memory = usePageData<MemoryView>('/api/memory');
  const format = useBrowserDateFormat();

  const hoy = useMemo(() => {
    const lista: Array<{ id: string; hora: string; titulo: string; hecho: boolean }> = [];
    const ahora = new Date();
    const finDelDia = new Date(ahora.getFullYear(), ahora.getMonth(), ahora.getDate(), 23, 59);
    const empiezaElDia = new Date(ahora.getFullYear(), ahora.getMonth(), ahora.getDate());

    for (const turno of schedules.data ?? []) {
      if (!turno.enabled || !turno.nextRun) continue;
      const cuando = new Date(turno.nextRun);
      if (cuando < empiezaElDia || cuando > finDelDia) continue;
      lista.push({
        id: `s${turno.id}`,
        hora: formatTime(turno.nextRun, format),
        titulo: turno.title,
        hecho: false,
      });
    }
    for (const tarea of tasks.data ?? []) {
      if (tarea.status === 'done' || tarea.status === 'cancelled') continue;
      // (los estados vivos son los que no son done/cancelled)
      // las que vencen hoy o las que esperan al dueño: son las dos que se
      // miran de reojo mientras se escribe
      const vence = tarea.nextCheck ? new Date(tarea.nextCheck) : null;
      if (vence && (vence < empiezaElDia || vence > finDelDia)) continue;
      lista.push({
        id: `t${tarea.id}`,
        hora: vence ? formatTime(vence, format) : '',
        titulo: tarea.title,
        hecho: false,
      });
    }
    lista.sort((a, b) => (a.hora || '99').localeCompare(b.hora || '99'));
    return lista.slice(0, 4);
  }, [schedules.data, tasks.data, format]);

  const conectadas = useMemo(
    () => (apps.data ?? []).filter((app) => app.status === 'connected').slice(0, 4),
    [apps.data],
  );

  const nota = useMemo(() => {
    const notas = (memory.data?.notes ?? []).slice();
    notas.sort((a, b) => Date.parse(b.updatedAt) - Date.parse(a.updatedAt));
    return notas[0];
  }, [memory.data]);

  return (
    <aside className="chat-margin" aria-label="Contexto">
      <section className="margin-note" aria-labelledby="margen-hoy">
        <h2 id="margen-hoy" className="margin-note-title">
          Hoy
        </h2>
        {hoy.length === 0 ? (
          <p className="margin-empty">
            {schedules.loading || tasks.loading ? 'Mirando la agenda…' : 'Nada en la agenda.'}
          </p>
        ) : (
          <ul className="margin-list">
            {hoy.map((item) => (
              <li key={item.id}>
                <span className="margin-time">{item.hora || '—'}</span>
                <span className="margin-item">{item.titulo}</span>
              </li>
            ))}
          </ul>
        )}
        <button className="margin-link" onClick={() => navigate('/tasks')}>
          <CalendarClock size={12} />
          Ir a Agenda
        </button>
      </section>

      <section className="margin-block" aria-labelledby="margen-apps">
        <h2 id="margen-apps" className="margin-title">
          Tus apps
        </h2>
        {conectadas.length === 0 ? (
          <p className="margin-empty">
            {apps.loading ? 'Mirando…' : 'Ninguna app conectada todavía.'}
          </p>
        ) : (
          <div className="margin-apps">
            {conectadas.map((app) => (
              <span key={app.slug} className="margin-app">
                <i aria-hidden="true">
                  {app.logoUrl ? (
                    <img src={app.logoUrl} alt="" />
                  ) : (
                    <span className="margin-app-letter">{app.name.slice(0, 1).toUpperCase()}</span>
                  )}
                </i>
                {app.name}
              </span>
            ))}
          </div>
        )}
        <button className="margin-link" onClick={() => navigate('/apps')}>
          <ArrowUpRight size={12} />
          Ver apps
        </button>
      </section>

      <section className="margin-block" aria-labelledby="margen-nota">
        <h2 id="margen-nota" className="margin-title">
          Memoria
        </h2>
        {nota ? (
          <div className="margin-mini">
            <span className="margin-mini-area">{nota.area.replace('-', ' ')}</span>
            <p>{recorte(nota.content, 190)}</p>
          </div>
        ) : (
          <p className="margin-empty">
            {memory.loading ? 'Abriendo la memoria…' : 'Todavía no hay notas.'}
          </p>
        )}
        <button className="margin-link" onClick={() => navigate('/memory')}>
          <Check size={12} />
          Abrir memoria
        </button>
      </section>
    </aside>
  );
}

function recorte(texto: string, maximo: number) {
  const limpio = texto.replace(/\s+/g, ' ').trim();
  if (limpio.length <= maximo) return limpio;
  const corte = limpio.lastIndexOf(' ', maximo);
  return `${limpio.slice(0, corte > maximo - 24 ? corte : maximo)}…`;
}
