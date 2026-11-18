import { useEffect, useMemo, useRef, useState } from 'react';
import { BrandMark } from './brand';
import { Ellipsis, Pencil, Plus, Search, Trash2 } from './icons';
import { formatDayLabel, formatTime, useBrowserDateFormat } from '../lib/date-format';
import type { ThreadSummary } from '../shared/contracts';

/**
 * el índice de conversaciones: la columna de la izquierda del chat.
 *
 * cada fila es una conversación de verdad (`/api/threads`): su nombre, lo
 * último que se dijo, cuándo y lo que quedó sin leer. los grupos son días
 * locales, no "hace 3 horas": buscar una conversación es buscar un día.
 */
export function Conversations({
  threads,
  activeId,
  loading,
  error,
  onSelect,
  onPrefetch,
  onCreate,
  onRename,
  onDelete,
}: {
  threads: ThreadSummary[];
  activeId?: string;
  loading: boolean;
  error?: string;
  onSelect(id: string): void;
  // avisar de la fila que el puntero o el foco están a punto de abrir: quien
  // escucha adelanta la conversación y el clic llega con los datos puestos
  onPrefetch?(id: string): void;
  onCreate(): void;
  onRename(id: string, title: string): void;
  onDelete(id: string): void;
}) {
  const [query, setQuery] = useState('');
  const [editing, setEditing] = useState<{ id: string; value: string } | null>(null);
  const [menu, setMenu] = useState<string | null>(null);
  const [pendingDelete, setPendingDelete] = useState<string | null>(null);
  const format = useBrowserDateFormat();
  const search = useRef<HTMLInputElement>(null);
  const editField = useRef<HTMLInputElement>(null);

  const visibles = useMemo(() => {
    const texto = query.trim().toLowerCase();
    if (!texto) return threads;
    return threads.filter(
      (thread) =>
        thread.title.toLowerCase().includes(texto) ||
        thread.preview.toLowerCase().includes(texto),
    );
  }, [threads, query]);

  const grupos = useMemo(() => agrupar(visibles), [visibles]);

  useEffect(() => {
    // cerrar el menú olvida el "¿seguro?": al reabrir, borrar es otra vez una
    // decisión y no una trampa de un clic
    if (!menu) setPendingDelete(null);
    if (!menu) return;
    const close = (event: MouseEvent) => {
      if ((event.target as HTMLElement).closest('.conv-menu, .conv-more')) return;
      setMenu(null);
    };
    const escape = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setMenu(null);
    };
    window.addEventListener('mousedown', close);
    window.addEventListener('keydown', escape);
    return () => {
      window.removeEventListener('mousedown', close);
      window.removeEventListener('keydown', escape);
    };
  }, [menu]);

  useEffect(() => {
    if (editing) editField.current?.select();
  }, [editing]);

  const guardar = () => {
    if (!editing) return;
    onRename(editing.id, editing.value);
    setEditing(null);
  };

  return (
    <aside className="conversations" aria-label="Conversaciones">
      <div className="conv-brand">
        <span className="conv-brand-mark">
          <BrandMark />
        </span>
        <span className="conv-brand-name">Rous ✨</span>
        <button className="conv-new" onClick={onCreate} aria-label="Nueva conversación" title="Nueva conversación">
          <Plus size={17} />
        </button>
      </div>

      <p className="conv-label">
        Conversaciones
        {threads.length > 0 && <span className="conv-count">{threads.length}</span>}
      </p>

      <label className="conv-search">
        <Search size={14} aria-hidden="true" />
        <input
          ref={search}
          type="search"
          value={query}
          placeholder="Buscar en el cuaderno…"
          aria-label="Buscar conversaciones"
          onChange={(event) => setQuery(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === 'Escape' && query) {
              event.stopPropagation();
              setQuery('');
            }
          }}
        />
      </label>

      <div className="conv-scroll">
        {loading && threads.length === 0 && <p className="conv-empty">Abriendo el cuaderno…</p>}
        {!loading && error && threads.length === 0 && (
          <p className="conv-empty">{error}</p>
        )}
        {!loading && !error && threads.length === 0 && (
          <p className="conv-empty">Aún no hay conversaciones. Escribe para empezar la primera.</p>
        )}
        {threads.length > 0 && visibles.length === 0 && (
          <p className="conv-empty">Ninguna conversación dice «{query}».</p>
        )}

        {grupos.map((grupo) => (
          <section key={grupo.etiqueta} className="conv-group">
            <p className="conv-day">{grupo.etiqueta}</p>
            <ul>
              {grupo.hilos.map((thread) => {
                const activo = thread.id === activeId;
                const editando = editing?.id === thread.id;
                return (
                  <li key={thread.id}>
                    <div className={`conv${activo ? ' is-active' : ''}`} data-thread={thread.id}>
                      {editando ? (
                        <input
                          ref={editField}
                          className="conv-rename"
                          value={editing.value}
                          aria-label="Nombre de la conversación"
                          onChange={(event) =>
                            setEditing({ id: thread.id, value: event.target.value })
                          }
                          onBlur={guardar}
                          onKeyDown={(event) => {
                            if (event.key === 'Enter') {
                              event.preventDefault();
                              guardar();
                            }
                            if (event.key === 'Escape') {
                              event.stopPropagation();
                              setEditing(null);
                            }
                          }}
                        />
                      ) : (
                        <button
                          className="conv-open"
                          aria-current={activo ? 'true' : undefined}
                          onClick={() => onSelect(thread.id)}
                          onPointerEnter={() => onPrefetch?.(thread.id)}
                          onFocus={() => onPrefetch?.(thread.id)}
                          onDoubleClick={() => setEditing({ id: thread.id, value: thread.title })}
                        >
                          <span className="conv-title">{thread.title}</span>
                          {thread.waiting && (
                            <span className="conv-wait" title="Rous preguntó algo y espera" />
                          )}
                          <span className="conv-time">{etiquetaDeTiempo(thread.updatedAt, format)}</span>
                          {thread.preview && (
                            <span className="conv-preview">
                              {thread.previewRole === 'user' ? 'Tú: ' : 'Rous: '}
                              {thread.preview}
                            </span>
                          )}
                          {thread.unread > 0 && (
                            <span className="conv-unread">{thread.unread > 99 ? '99+' : thread.unread}</span>
                          )}
                        </button>
                      )}

                      {!editando && (
                        <button
                          className="conv-more"
                          aria-label={`Opciones de ${thread.title}`}
                          aria-expanded={menu === thread.id}
                          onClick={() => setMenu(menu === thread.id ? null : thread.id)}
                        >
                          <Ellipsis size={15} />
                        </button>
                      )}

                      {menu === thread.id && (
                        <div className="conv-menu" role="menu">
                          <button
                            role="menuitem"
                            onClick={() => {
                              setMenu(null);
                              setEditing({ id: thread.id, value: thread.title });
                            }}
                          >
                            <Pencil size={14} />
                            Renombrar
                          </button>
                          {pendingDelete === thread.id ? (
                            <button
                              role="menuitem"
                              className="conv-menu-danger"
                              onClick={() => {
                                setMenu(null);
                                setPendingDelete(null);
                                onDelete(thread.id);
                              }}
                            >
                              <Trash2 size={14} />
                              Borrar y sus mensajes
                            </button>
                          ) : (
                            <button
                              role="menuitem"
                              className="conv-menu-danger"
                              onClick={() => setPendingDelete(thread.id)}
                            >
                              <Trash2 size={14} />
                              Borrar conversación
                            </button>
                          )}
                        </div>
                      )}
                    </div>
                  </li>
                );
              })}
            </ul>
          </section>
        ))}
      </div>
    </aside>
  );
}

type Grupo = { etiqueta: string; hilos: ThreadSummary[] };

/** agrupa por día local, que es como se busca una conversación */
function agrupar(threads: ThreadSummary[]): Grupo[] {
  const hoy = inicioDelDia(new Date());
  const grupos = new Map<string, ThreadSummary[]>();
  const orden = ['Hoy', 'Ayer', 'Esta semana', 'Anteriores'];
  for (const thread of threads) {
    const dias = Math.round((hoy - inicioDelDia(new Date(thread.updatedAt))) / 86_400_000);
    const etiqueta =
      dias <= 0 ? 'Hoy' : dias === 1 ? 'Ayer' : dias < 7 ? 'Esta semana' : 'Anteriores';
    const lista = grupos.get(etiqueta) ?? [];
    lista.push(thread);
    grupos.set(etiqueta, lista);
  }
  return orden
    .filter((etiqueta) => grupos.has(etiqueta))
    .map((etiqueta) => ({ etiqueta, hilos: grupos.get(etiqueta)! }));
}

function inicioDelDia(fecha: Date) {
  return new Date(fecha.getFullYear(), fecha.getMonth(), fecha.getDate()).getTime();
}

/**
 * la hora solo se enseña si es de hoy: en una fila de hace tres días, "12:04"
 * no dice nada y "lunes" sí.
 */
function etiquetaDeTiempo(
  valor: string,
  format: ReturnType<typeof useBrowserDateFormat>,
) {
  const fecha = new Date(valor);
  if (Number.isNaN(fecha.getTime())) return '';
  const dias = Math.round((inicioDelDia(new Date()) - inicioDelDia(fecha)) / 86_400_000);
  if (dias <= 0) return formatTime(valor, format);
  if (dias < 7) return formatDayLabel(valor, format);
  return new Intl.DateTimeFormat(format.locale, { day: 'numeric', month: 'short' }).format(fecha);
}
