import { useCallback, useEffect, useRef, useState } from 'react';
import { api, apiResponse, errorMessage } from '../lib/api';
import type { ThreadSummary } from '../shared/contracts';

type ListaHilos = { threads: ThreadSummary[]; activeId?: string };

/**
 * las conversaciones del chat: la lista, y abrir, crear, renombrar y borrar.
 *
 * la lista se recarga cuando cambia el hilo abierto, cuando llega un mensaje
 * (el preview y el "sin leer" cambian) y al volver a la pestaña, que es cuando
 * de verdad hace falta: nadie mira una lista quieta.
 */
export function useThreads(activeId?: string, mensajes = 0) {
  const [threads, setThreads] = useState<ThreadSummary[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const generation = useRef(0);

  const load = useCallback(async () => {
    const mine = ++generation.current;
    try {
      const data = await api<ListaHilos>('/api/threads');
      if (mine !== generation.current) return;
      setThreads(Array.isArray(data.threads) ? data.threads : []);
      setError('');
    } catch (cause) {
      if (mine === generation.current) setError(errorMessage(cause));
    } finally {
      if (mine === generation.current) setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load, activeId, mensajes]);

  useEffect(() => {
    const onFocus = () => void load();
    window.addEventListener('focus', onFocus);
    // mientras la pestaña está a la vista la lista se refresca sola: una
    // conversación puede recibir una respuesta de un turno programado y no
    // hay evento que lo cuente en esta pestaña
    const timer = window.setInterval(() => {
      if (!document.hidden) void load();
    }, 30_000);
    return () => {
      window.removeEventListener('focus', onFocus);
      window.clearInterval(timer);
    };
  }, [load]);

  /** abre una conversación en blanco y devuelve su id */
  const create = useCallback(async () => {
    const data = await api<{ id: string }>('/api/threads', {
      method: 'POST',
      body: JSON.stringify({}),
    });
    if (!data.id) throw new Error('No se pudo crear la conversación.');
    // la lista se actualiza al cambiar de hilo; esto evita el salto visual
    setThreads((current) => [
      {
        id: data.id,
        title: 'Conversación nueva',
        preview: '',
        previewRole: '',
        updatedAt: new Date().toISOString(),
        createdAt: new Date().toISOString(),
        unread: 0,
        messages: 0,
      },
      ...current,
    ]);
    return data.id;
  }, []);

  const rename = useCallback(async (id: string, title: string) => {
    const limpio = title.trim();
    if (!limpio) return;
    setThreads((current) =>
      current.map((thread) => (thread.id === id ? { ...thread, title: limpio } : thread)),
    );
    try {
      await api(`/api/threads/${encodeURIComponent(id)}`, {
        method: 'PATCH',
        body: JSON.stringify({ title: limpio }),
      });
    } catch (cause) {
      setError(errorMessage(cause));
      void load();
    }
  }, [load]);

  const remove = useCallback(
    async (id: string) => {
      const response = await apiResponse(`/api/threads/${encodeURIComponent(id)}`, {
        method: 'DELETE',
      });
      if (!response.ok && response.status !== 404)
        throw new Error('No se pudo borrar la conversación.');
      setThreads((current) => current.filter((thread) => thread.id !== id));
    },
    [],
  );

  return { threads, loading, error, reload: load, create, rename, remove };
}
