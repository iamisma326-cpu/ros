import type { AccountUpdate, SessionResponse } from '../shared/account';
import { api, ApiError, apiResponse, errorMessage, setRequestAccount } from './api';
import { pageDataCache } from './page-data-cache';
import { applyAccountTheme } from './theme';

interface SessionSnapshot {
  session: SessionResponse | null;
  loading: boolean;
  mutating: boolean;
  locked: boolean;
  error: string;
  epoch: number;
  // ultima respuesta de verdad del servidor: 'unknown' mientras no la haya.
  // la portada y la pantalla del token solo se pintan con 'anonymous': son
  // pantallas de «no hay sesion», no de «todavia no se sabe».
  resolution: SessionResolution;
  // la espera es la despedida del cierre de sesion, no una carga.
  signingOut: boolean;
}

type SessionResolution = 'unknown' | 'anonymous' | 'authenticated';

type SessionRequest = <T>(path: string, options?: RequestInit) => Promise<T>;

function validSession(value: unknown): value is SessionResponse {
  if (!value || typeof value !== 'object') return false;
  const session = value as Partial<SessionResponse>;
  if (
    typeof session.capabilities?.developer !== 'boolean' ||
    typeof session.capabilities.traces !== 'boolean' ||
    (typeof session.capabilities.crmSuite !== 'boolean' &&
      typeof session.capabilities.crmSuite !== 'undefined')
  )
    return false;
  if (session.user === null) return session.settings === null && !session.capabilities.developer;
  const user = session.user;
  return (
    !!user &&
    typeof user.id === 'string' &&
    !!user.id &&
    typeof user.name === 'string' &&
    (user.email === null || typeof user.email === 'string') &&
    (user.avatarUrl === null || typeof user.avatarUrl === 'string') &&
    !!session.settings &&
    ['system', 'light', 'dark'].includes(session.settings.theme) &&
    typeof session.settings.onboardingCompleted === 'boolean' &&
    typeof session.settings.usageData === 'boolean' &&
    typeof session.settings.traces === 'boolean'
  );
}

function createSessionStore(
  request: SessionRequest,
  clearPrivate: () => void,
  applyTheme: (session: SessionResponse | null) => void = () => {},
) {
  let snapshot: SessionSnapshot = {
    session: null,
    loading: true,
    mutating: false,
    locked: false,
    error: '',
    epoch: 0,
    resolution: 'unknown',
    signingOut: false,
  };
  const listeners = new Set<() => void>();
  let version = 0;
  let read: AbortController | undefined;
  let mutation: AbortController | undefined;
  let retryTimer: ReturnType<typeof setTimeout> | undefined;
  let retryAttempt = 0;
  const usageRevoked = new Set<string>();
  const usageLocallyRevoked = new Set<string>();
  const usageVersions = new Map<string, number>();
  function publish(change: Partial<SessionSnapshot>) {
    snapshot = { ...snapshot, ...change };
    for (const listener of listeners) listener();
  }
  function accept(session: SessionResponse) {
    session = {
      ...session,
      capabilities: { ...session.capabilities, crmSuite: session.capabilities.crmSuite !== false },
    };
    if (session.user && session.settings && usageRevoked.has(session.user.id))
      session = {
        ...session,
        settings: { ...session.settings, usageData: false },
        ...(session.analytics && {
          analytics: { ...session.analytics, enabled: false, distinctId: null },
        }),
      };
    const changed = snapshot.session?.user?.id !== session.user?.id;
    if (changed) {
      mutation?.abort();
      mutation = undefined;
      clearPrivate();
    }
    applyTheme(session);
    publish({
      session,
      loading: false,
      locked: false,
      error: '',
      mutating: Boolean(mutation),
      epoch: snapshot.epoch + Number(changed),
      resolution: session.user ? 'authenticated' : 'anonymous',
      signingOut: false,
    });
  }
  // un fallo de red no es una sesion cerrada. mientras no se sepa si hay
  // cuenta, la sesion queda «cargando» y se reintenta sola: si se publicara
  // sin usuario, la portada (o la pantalla del token) saldria por un corte de
  // red y volveria sola un segundo despues, que es justo lo que no debe pasar.
  const retryDelays = [400, 1200, 3000, 5000];
  function cancelRetry() {
    if (retryTimer !== undefined) clearTimeout(retryTimer);
    retryTimer = undefined;
  }
  function invalidate(error = '', locked = false, resolution?: SessionResolution) {
    cancelRetry();
    version++;
    read?.abort();
    mutation?.abort();
    read = undefined;
    mutation = undefined;
    clearPrivate();
    const session = snapshot.session
      ? {
          ...snapshot.session,
          user: null,
          settings: null,
          capabilities: {
            developer: false,
            traces: false,
            updatesEmail: false,
            crmSuite: snapshot.session.capabilities.crmSuite !== false,
          },
        }
      : null;
    applyTheme(null);
    publish({
      session,
      loading: false,
      mutating: false,
      locked,
      error,
      epoch: snapshot.epoch + 1,
      signingOut: false,
      ...(resolution && { resolution }),
    });
  }
  function revokeUsageData(owner = snapshot.session?.user?.id, local = true) {
    if (!owner) return;
    usageRevoked.add(owner);
    if (local) usageLocallyRevoked.add(owner);
    usageVersions.set(owner, (usageVersions.get(owner) ?? 0) + 1);
    if (snapshot.session?.user?.id !== owner) return;
    version++;
    read?.abort();
    read = undefined;
    accept(snapshot.session);
  }
  async function refresh({
    conceal = false,
    grantUsageData,
    retry = false,
  }: { conceal?: boolean; grantUsageData?: string; retry?: boolean } = {}) {
    if (!retry) {
      cancelRetry();
      retryAttempt = 0;
    }
    if (conceal) invalidate();
    read?.abort();
    const controller = new AbortController();
    read = controller;
    const current = ++version;
    const usageVersion = grantUsageData ? usageVersions.get(grantUsageData) : undefined;
    if (!snapshot.session || conceal) publish({ loading: true, error: '' });
    try {
      const session = await request<SessionResponse>('/api/session', {
        signal: controller.signal,
        cache: 'no-store',
      });
      if (controller.signal.aborted || current !== version) return false;
      if (!validSession(session) || (snapshot.locked && !session.user)) {
        invalidate('No se pudo abrir tu cuenta. Inténtalo otra vez.', snapshot.locked);
        return false;
      }
      if (
        grantUsageData &&
        session.user?.id === grantUsageData &&
        session.settings?.usageData &&
        !usageLocallyRevoked.has(grantUsageData) &&
        usageVersions.get(grantUsageData) === usageVersion
      )
        usageRevoked.delete(grantUsageData);
      retryAttempt = 0;
      accept(session);
      return true;
    } catch (cause) {
      if (controller.signal.aborted || current !== version) return false;
      if (cause instanceof ApiError && cause.status === 401) {
        retryAttempt = 0;
        invalidate('', true, 'anonymous');
      } else if (snapshot.session?.user) {
        // ya hay sesion abierta: el fallo se anota, pero no se echa al dueno
        publish({ loading: false, error: errorMessage(cause) });
      } else {
        const delay = retryDelays[retryAttempt];
        if (delay === undefined) {
          retryAttempt = 0;
          publish({ loading: false, error: errorMessage(cause) });
        } else {
          retryAttempt++;
          publish({ loading: true, error: errorMessage(cause) });
          retryTimer = setTimeout(() => {
            retryTimer = undefined;
            void refresh({ retry: true });
          }, delay);
        }
      }
      return false;
    } finally {
      if (read === controller) read = undefined;
    }
  }
  async function update(change: AccountUpdate) {
    const user = snapshot.session?.user;
    if (!user) throw new Error('Vuelve a iniciar sesión para guardar tus cambios.');
    if (mutation) throw new Error('Espera a que terminen de guardarse tus cambios.');
    if (change.usageData === false) revokeUsageData(user.id);
    const controller = new AbortController();
    mutation = controller;
    const epoch = snapshot.epoch;
    const usageVersion = usageVersions.get(user.id);
    publish({ mutating: true });
    try {
      const session = await request<SessionResponse>('/api/account', {
        method: 'PATCH',
        body: JSON.stringify(change),
        signal: controller.signal,
        cache: 'no-store',
      });
      if (controller.signal.aborted || epoch !== snapshot.epoch) return;
      if (!validSession(session) || session.user?.id !== user.id) {
        invalidate();
        throw new Error('Vuelve a iniciar sesión para guardar tus cambios.');
      }
      read?.abort();
      version++;
      if (
        change.usageData === true &&
        session.settings?.usageData &&
        usageVersions.get(user.id) === usageVersion
      ) {
        usageRevoked.delete(user.id);
        usageLocallyRevoked.delete(user.id);
      }
      accept(session);
    } catch (cause) {
      if (change.usageData === false) void refresh();
      throw cause;
    } finally {
      if (mutation === controller) {
        mutation = undefined;
        publish({ mutating: false });
      }
    }
  }
  // logout cierra la sesion de verdad: primero el servidor borra la cookie y
  // solo despues se limpia lo que hay en el navegador. si la peticion falla no
  // se toca nada, porque una sesion limpiada solo en el cliente vuelve entera
  // al recargar y el dueno cree que ya salio. mientras tanto la interfaz se
  // despide con la animacion de entrada (loading sin resolution: la app ya
  // sabe que habia sesion, no es un «todavia no se sabe»), y esa despedida se
  // sostiene un minimo para que la salida se vea, no un parpadeo.
  const goodbye = 650;
  async function logout() {
    if (mutation) throw new Error('Espera a que terminen de guardarse tus cambios.');
    const startedAt = performance.now();
    publish({ loading: true, error: '', signingOut: true });
    try {
      await request('/api/logout', { method: 'POST', cache: 'no-store' });
    } catch (cause) {
      publish({ loading: false, signingOut: false });
      throw new Error(errorMessage(cause));
    }
    const rest = goodbye - (performance.now() - startedAt);
    if (rest > 0) await new Promise((resolve) => setTimeout(resolve, rest));
    invalidate('', false, 'anonymous');
  }
  return {
    subscribe(listener: () => void) {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    getSnapshot: () => snapshot,
    refresh,
    revokeUsageData,
    update,
    logout,
    invalidate,
  };
}

export const sessionStore = createSessionStore(
  api,
  () => {
    setRequestAccount(null);
    pageDataCache.clear();
  },
  (session) => {
    setRequestAccount(session?.user?.id ?? null);
    applyAccountTheme(session?.settings?.theme);
  },
);

export async function claimAccess() {
  const key = new URLSearchParams(window.location.hash.slice(1)).get('access');
  if (!key) return false;
  window.history.replaceState(
    window.history.state,
    '',
    window.location.pathname + window.location.search,
  );
  const response = await apiResponse('/api/access', {
    method: 'POST',
    redirect: 'error',
    body: JSON.stringify({ key }),
  }).catch(() => undefined);
  if (!response?.ok) return false;
  return true;
}
