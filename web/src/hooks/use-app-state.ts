import { useCallback, useEffect, useReducer, useRef, useState } from 'react';
import type { Activity, AppState } from '../shared/contracts';
import { api, errorMessage, post } from '../lib/api';
import { initialStreamState, streamReducer } from '../lib/streams';
import { pageDataCache } from '../lib/page-data-cache';
import { subscribeAppEvents } from '../lib/app-events';

// cacheDeHilos guarda lo último que se supo de cada conversación.
//
// cambiar de chat era esperar una vuelta completa al servidor con la pantalla
// todavía en el chat anterior. con esto, volver a una conversación que ya se
// abrió es instantáneo: se pinta lo guardado y la respuesta del servidor llega
// detrás a corregir. el tope es pequeño a propósito: son conversaciones, no un
// archivo, y cada entrada son sus mensajes
const CACHE_MAXIMO = 12;
// más viejo que esto se vuelve a pedir aunque esté en la cache: el dueño pudo
// escribir desde otro sitio
const CACHE_FRESCO_MS = 5_000;

type EntradaCache = { estado: AppState; cuando: number };

export function useAppState(
  accountId?: string,
  selectedThreadId?: string | null,
  // lo que ya se sabe del hilo elegido aunque no se haya abierto nunca: sirve
  // para poner el título al instante en vez de dejar el del chat anterior
  tituloConocido?: string,
) {
  const [state, setState] = useState<AppState | null>(null);
  const [streamState, dispatchStream] = useReducer(streamReducer, initialStreamState);
  const [error, setError] = useState('');
  const [connected, setConnected] = useState(false);
  // cambiandoHilo es verdad mientras se pide una conversación que no estaba en
  // la cache. el chat pinta esqueleto en vez de la bienvenida: un «hola, ¿qué
  // necesitas?» de medio segundo parece que se perdió la conversación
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
    // abrir una conversación la saca del cajón de las retiradas: volver a un
    // hilo que ya se dejó es lo normal en un cuaderno con varios chats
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

  // aplicar es pintar un estado que ya está en la mano, venga del servidor o
  // de la cache. los streams y el desfase de actividad se ajustan aquí una
  // sola vez para que las dos vías se comporten igual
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
      // sin hilo en la url el servidor devuelve el más reciente: eso es lo
      // que queremos al arrancar, cuando todavía no se eligió ninguno
      const destino = selectedThreadId
        ? `/api/state?thread=${encodeURIComponent(selectedThreadId)}`
        : '/api/state';
      const next = await api<AppState>(destino, { signal: controller.signal });
      if (!active.current || controller.signal.aborted || version !== requestVersion.current)
        return;
      // una respuesta de un hilo que el dueño ya dejó no puede ocupar la
      // pantalla, salvo que sea justo el que se acaba de pedir: ahí el que
      // manda es el clic. esto era «no puedo abrir otro chat»: al volver a
      // una conversación ya visitada, su respuesta se tiraba a la basura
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

  // adelantar una conversación que el dueño parece que va a abrir (el puntero
  // está encima o el foco cayó en ella). si ya está fresca en la cache no se
  // pide nada: el clic será instantáneo igual
  const adelanto = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const prefetchThread = useCallback(
    (id: string) => {
      if (!active.current || !accountId || id === threadId.current) return;
      const guardado = cache.current.get(id);
      if (guardado && Date.now() - guardado.cuando < CACHE_FRESCO_MS * 4) return;
      // con retardo: pasar el ratón por encima de diez filas no puede disparar
      // diez peticiones. solo se pide la que se queda quieta
      clearTimeout(adelanto.current);
      adelanto.current = setTimeout(() => {
        void (async () => {
          try {
            const next = await api<AppState>(`/api/state?thread=${encodeURIComponent(id)}`);
            if (!active.current) return;
            // solo cachea: la pantalla la decide el clic, no el ratón
            guardar(next);
          } catch {
            // adelantar es un lujo: si falla, el clic lo pedirá otra vez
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

  // el manejador del stream vive en un ref para que suscribirse no dependa de
  // `refresh`: con `refresh` en las dependencias, cada cambio de chat cerraba
  // el EventSource y abría otro (handshake TLS nuevo) antes de pintar nada
  const manejador = useRef<(event: MessageEvent<string>) => void>(() => {});
  manejador.current = (event) => {
    try {
      const data = JSON.parse(event.data) as {
        type: string;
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

  // cambiar de conversación no puede esperar al servidor para pintar el chat.
  // esto corre antes de la petición: si el hilo está en la cache se pinta ya, y
  // si no, se pinta su hueco con el título bueno y un esqueleto
  const elegido = selectedThreadId ?? '';
  useEffect(() => {
    if (!elegido || !active.current) return;
    if (elegido === threadId.current) return;
    const guardado = cache.current.get(elegido);
    if (guardado) {
      aplicar(guardado.estado, activitySeen.current);
      setCambiandoHilo(false);
      // recién traído del servidor: otra vuelta no cambiaría nada
      if (Date.now() - guardado.cuando < CACHE_FRESCO_MS) return;
    } else {
      advanceThread(elegido);
      setCambiandoHilo(true);
      setState((current) =>
        current
          ? {
              ...current,
              threadId: elegido,
              // el título del índice, no el del chat anterior: si no, el
              // encabezado miente durante el cambio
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
    // la cache es una promesa de rapidez, no la verdad: el servidor vuelve a
    // contestar y su respuesta manda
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
    // solo la cuenta: el resto de dependencias viven en refs para no reabrir
    // el stream en cada cambio de conversación
    // eslint-disable-next-line react-hooks/exhaustive-deps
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
