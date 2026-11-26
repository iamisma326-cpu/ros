import { useCallback, useEffect, useReducer, useRef, useState } from 'react';
import type { Activity, AppState } from '../shared/contracts';
import { api, errorMessage, post } from '../lib/api';
import { initialStreamState, streamReducer } from '../lib/streams';
import { pageDataCache } from '../lib/page-data-cache';
import { subscribeAppEvents } from '../lib/app-events';

const CACHE_MAXIMO = 12;
const CACHE_FRESCO_MS = 5_000;

type EntradaCache = { estado: AppState; cuando: number };

export function useAppState(
  accountId?: string,
  selectedThreadId?: string | null,
  tituloConocido?: string,
) {
  const [state, setState] = useState<AppState | null>(null);
  const [streamState, dispatchStream] = useReducer(streamReducer, initialStreamState);
  const [error, setError] = useState('');
  const [connected, setConnected] = useState(false);
  const [cambiandoHilo, setCambiandoHilo] = useState(false);
  const requestVersion = useRef(0);
  const threadId = useRef('');
  const cache = useRef(new Map<string, EntradaCache>());
  const retiredThreads = useRef(new Set<string>());
  const resetRequest = useRef<Promise<string> | null>(null);
  const active = useRef(false);
  const stateRequest = useRef<AbortController | null>(null);
  const activitySeen = useRef(0);
  const refreshAfterRequest = useRef(false);

  const guardar = useCallback((next: AppState) => {
    const mapa = cache.current;
    mapa.delete(next.threadId);
    mapa.set(next.threadId, { estado: next, cuando: Date.now() });
    while (mapa.size > CACHE_MAXIMO) {
      const masViejo = mapa.keys().next().value;
      if (masViejo === undefined) break;
      mapa.delete(masViejo);
    }
  }, []);

  const advanceThread = useCallback((next: string) => {
    if (next === threadId.current) return;
    if (threadId.current) {
      retiredThreads.current.add(threadId.current);
      const [oldest] = retiredThreads.current;
      if (retiredThreads.current.size > 20 && oldest) retiredThreads.current.delete(oldest);
      requestVersion.current++;
    }
    retiredThreads.current.delete(next);
    threadId.current = next;
    dispatchStream({ type: 'thread', threadId: next });
    setState((current) =>
      current && current.threadId !== next
        ? {
            ...current,
            threadId: next,
            messages: [],
            hiddenMessageCount: 0,
            hiddenMessageIds: [],
            turns: [],
            activity: [],
          }
        : current,
    );
  }, []);

  const aplicar = useCallback(
    (next: AppState, seen: number) => {
      advanceThread(next.threadId);
      dispatchStream({
        type: 'persisted',
        threadId: next.threadId,
        streamIds: next.messages.flatMap((message) => (message.streamId ? [message.streamId] : [])),
        discardedTurnIds: next.turns
          .filter((turn) => turn.status === 'failed' || turn.status === 'cancelled')
          .map((turn) => turn.id),
      });
      setState((current) =>
        current && activitySeen.current !== seen ? { ...next, activity: current.activity } : next,
      );
      setError('');
      if (next.threadId === threadId.current) setCambiandoHilo(false);
    },
    [advanceThread],
  );

  const refresh = useCallback(async () => {
    if (!active.current) return;
    const version = ++requestVersion.current;
    const seen = activitySeen.current;
    refreshAfterRequest.current = false;
    stateRequest.current?.abort();
    const controller = new AbortController();
    stateRequest.current = controller;
    try {
      const destino = selectedThreadId
        ? `/api/state?thread=${encodeURIComponent(selectedThreadId)}`
        : '/api/state';
      const next = await api<AppState>(destino, { signal: controller.signal });
      if (!active.current || controller.signal.aborted || version !== requestVersion.current)
        return;
      const pedido = selectedThreadId ?? '';
      const esElPedido = pedido !== '' && next.threadId === pedido;
      if (!esElPedido && retiredThreads.current.has(next.threadId)) return;
      guardar(next);
      aplicar(next, seen);
    } catch (cause) {
      if (active.current && !controller.signal.aborted && version === requestVersion.current) {
        setError(errorMessage(cause));
        setCambiandoHilo(false);
      }
    } finally {
      if (stateRequest.current === controller) {
        stateRequest.current = null;
        if (refreshAfterRequest.current) void refresh();
      }
    }
  }, [aplicar, guardar, selectedThreadId]);

  const adelanto = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const prefetchThread = useCallback(
    (id: string) => {
      if (!active.current || !accountId || id === threadId.current) return;
      const guardado = cache.current.get(id);
      if (guardado && Date.now() - guardado.cuando < CACHE_FRESCO_MS * 4) return;
      clearTimeout(adelanto.current);
      adelanto.current = setTimeout(() => {
        void (async () => {
          try {
            const next = await api<AppState>(`/api/state?thread=${encodeURIComponent(id)}`);
            if (!active.current) return;
            guardar(next);
          } catch {
          }
        })();
      }, 120);
    },
    [accountId, guardar],
  );
  useEffect(() => () => clearTimeout(adelanto.current), []);

  const resetConversation = useCallback(
    (expectedThreadId: string) => {
      if (resetRequest.current) return resetRequest.current;
      const request = (async () => {
        requestVersion.current++;
        const result = await post<{ ok: true; threadId: string }>('/api/conversation/reset', {
          threadId: expectedThreadId,
        });
        if (typeof result.threadId !== 'string' || !result.threadId)
          throw new Error('No se pudo reiniciar la conversación. Inténtalo otra vez.');
        if (!active.current) return result.threadId;
        advanceThread(result.threadId);
        setError('');
        return result.threadId;
      })();
      resetRequest.current = request;
      void request
        .finally(() => {
          if (resetRequest.current === request) resetRequest.current = null;
        })
        .catch(() => {});
      return request;
    },
    [advanceThread],
  );

  const manejador = useRef<(event: MessageEvent<string>) => void>(() => {});
  manejador.current = (event) => {
    try {
      const data = JSON.parse(event.data) as {
        type: string;
        jid?: string;
        threadId?: string;
        turnId?: string;
        text?: string;
        streamId?: string;
        done?: boolean;
        items?: Activity[];
      };
      if (data.type === 'activity' && Array.isArray(data.items)) {
        const activity = data.items;
        setState((current) => (current ? { ...current, activity } : current));
        activitySeen.current++;
        pageDataCache.revalidateActive('/api/tasks');
      }
      if (data.type === 'refresh') {
        pageDataCache.revalidateActive();
        void refresh();
      }
      if (data.type === 'mensaje') {
        window.dispatchEvent(new CustomEvent('ros:mensaje', { detail: data }));
        pageDataCache.revalidateActive();
      }
      if (
        data.type === 'delta' &&
        typeof data.threadId === 'string' &&
        typeof data.turnId === 'string' &&
        (typeof data.text === 'string' || data.done === true)
      ) {
        if (threadId.current && data.threadId !== threadId.current) {
          if (!retiredThreads.current.has(data.threadId)) void refresh();
          return;
        }
        dispatchStream({
          type: 'delta',
          threadId: data.threadId,
          turnId: data.turnId,
          text: typeof data.text === 'string' ? data.text : '',
          ...(typeof data.streamId === 'string' ? { streamId: data.streamId } : {}),
          done: data.done === true,
        });
      }
    } catch {
      setError('No se pudo leer una actualización. Recarga la página para reconectar.');
    }
  };
  const refrescarRef = useRef(refresh);
  refrescarRef.current = refresh;

  const elegido = selectedThreadId ?? '';
  useEffect(() => {
    if (!elegido || !active.current) return;
    if (elegido === threadId.current) return;
    const guardado = cache.current.get(elegido);
    if (guardado) {
      aplicar(guardado.estado, activitySeen.current);
      setCambiandoHilo(false);
      if (Date.now() - guardado.cuando < CACHE_FRESCO_MS) return;
    } else {
      advanceThread(elegido);
      setCambiandoHilo(true);
      setState((current) =>
        current
          ? {
              ...current,
              threadId: elegido,
              threadTitle: tituloConocido || current.threadTitle,
              threadUnread: 0,
              messages: [],
              hiddenMessageCount: 0,
              hiddenMessageIds: [],
              turns: [],
              activity: [],
            }
          : current,
      );
    }
    void refrescarRef.current();
  }, [aplicar, advanceThread, elegido, tituloConocido]);

  useEffect(() => {
    active.current = true;
    let subscribed = true;
    void refrescarRef.current();
    const closeEvents = subscribeAppEvents(accountId, {
      open() {
        if (!subscribed) return;
        setConnected(true);
        if (stateRequest.current) refreshAfterRequest.current = true;
        else void refrescarRef.current();
      },
      error() {
        if (!subscribed || !active.current) return;
        setConnected(false);
      },
      message(event) {
        if (!subscribed || !active.current) return;
        manejador.current(event);
      },
    });
    return () => {
      active.current = false;
      subscribed = false;
      requestVersion.current++;
      stateRequest.current?.abort();
      closeEvents();
    };
  }, [accountId]);

  const streams = Object.fromEntries(
    Object.entries(streamState.active).map(([id, stream]) => [id, stream.text]),
  );
  return {
    state,
    streams,
    error,
    connected,
    switchingThread: cambiandoHilo,
    refresh,
    prefetchThread,
    resetConversation,
  };
}
