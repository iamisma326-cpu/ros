import { type ReactNode, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { ArrowLeft } from './components/icons';
import { Chat } from './pages/chat';
import { Skills } from './pages/skills';
import { Contacto } from './pages/contacto';
import { AgenteHub, ClientesHub, PanelHub } from './pages/hubs';
import { Webhooks } from './pages/webhooks';
import { Ventas } from './pages/ventas';
import { VentasReportes } from './pages/ventas-reportes';
import { VentasSecuencias } from './pages/ventas-secuencias';
import { VentasCampanias } from './pages/ventas-campanias';
import { NegocioFicha } from './pages/negocio';
import { Apps } from './pages/apps';
import { Scheduled } from './pages/tasks';
import { Channels } from './pages/channels';
import { Usage } from './pages/usage';
import { Inbox } from './pages/inbox';
import { useAppState } from './hooks/use-app-state';
import { useChatUnread } from './hooks/use-chat-unread';
import { useInboxUnread } from './hooks/use-inbox-unread';
import { useBrowserNotifications } from './hooks/use-browser-notifications';
import { prefetchPageData } from './hooks/use-page-data';
import { Button, Notice } from './components/ui';
import { ChatSkeleton } from './components/startup';
import { SetupProgress } from './components/setup-progress';
import { ServerAccess } from './components/server-access';
import { Sidebar } from './components/sidebar';
import { Buscador } from './components/buscador';
import { Conversations } from './components/conversations';
import { ChatMargin } from './components/chat-margin';
import { useThreads } from './hooks/use-threads';
import { MessageCircle, X } from './components/icons';
import { DesktopToolbar } from './components/desktop-toolbar';
import { DesktopUpdateToast } from './components/desktop-update-toast';
import { SidebarToggle } from './components/sidebar-toggle';
import { FeedbackDialog } from './components/feedback';
import { createFeedbackCapture } from './lib/feedback-capture';
import {
  esRutaDeNavegacion,
  navigate,
  replaceNavigation,
  rutasViejas,
  subscribeNavigation,
} from './lib/navigation';
import { appPagePath } from './shared/app-links';
import { readUiPreference, writeUiPreference } from './lib/ui-preferences';
import type { AccountPreferences, AccountUpdate, SessionResponse } from './shared/account';
import type { useSession } from './hooks/use-session';
import { Privacy } from './pages/privacy';
import { Planes } from './pages/planes';
import { ContactoPublico } from './pages/contacto-publico';
import { Landing } from './pages/landing';
import { RousBoot } from './components/rous-boot';
import { PetOverlay } from './components/pet/pet-overlay';
import { Onboarding } from './pages/onboarding';
import { AccountSettings, isSettingsPage, settingsSections } from './components/account-settings';
import { capturePageview } from './lib/analytics';
import type { AccountControls, AccountTab } from './components/account-menu';
import { usePageData } from './hooks/use-page-data';
import { resolveBrowserRegion, setDateFormat } from './lib/date-format';
import { useBrowserTimeZone } from './hooks/use-browser-time-zone';
import {
  desktopSettingsAvailable,
  desktopRendererReady,
  saveDesktopSettings,
  onFeedbackRequested,
  subscribeDesktopFocusMessage,
  subscribeDesktopSettings,
  subscribeDesktopNavigation,
  subscribeDesktopStatus,
  desktopStatus,
} from './lib/desktop';

function replayingOnboarding(path: string) {
  return (import.meta.env?.DEV === true || desktopSettingsAvailable()) && path === '/onboarding';
}
function useSavedDateFormat() {
  const { data } = usePageData<AccountPreferences>('/api/preferences');
  useEffect(() => {
    if (!data) return;
    let cancel = () => {};
    const update = () => {
      cancel();
      setDateFormat(data);
      const resolve = () => {
        resolveBrowserRegion();
        setDateFormat(data);
      };
      if (typeof window.requestIdleCallback === 'function') {
        const handle = window.requestIdleCallback(resolve, { timeout: 1000 });
        cancel = () => window.cancelIdleCallback(handle);
      } else {
        const handle = window.setTimeout(resolve, 0);
        cancel = () => window.clearTimeout(handle);
      }
    };
    update();
    window.addEventListener('focus', update);
    window.addEventListener('languagechange', update);
    return () => {
      cancel();
      window.removeEventListener('focus', update);
      window.removeEventListener('languagechange', update);
    };
  }, [data]);
}

function settingsPage(path: string) {
  return isSettingsPage(path);
}

function Workspace({
  path,
  session,
  account,
  onFeedback,
  onDismissFeedbackDiscovery,
  initialFocusMessageId,
  onFocusMessageHandled,
  settings,
  onReturnToMemory,
}: {
  path: string;
  session: SessionResponse;
  account: AccountControls;
  onFeedback(): void;
  onDismissFeedbackDiscovery?(): void;
  initialFocusMessageId?: string;
  onFocusMessageHandled(): void;
  settings: ReactNode;
  onReturnToMemory?(): void;
}) {
  const [selectedThread, setSelectedThread] = useState<string | null>(
    () => readUiPreference('ros.thread') || null,
  );
  const [chatsOpen, setChatsOpen] = useState(false);
  const [buscadorOpen, setBuscadorOpen] = useState(false);

  // ⌘K / Ctrl+K abre el buscador, en cualquier pantalla.
  useEffect(() => {
    const atajo = (evento: KeyboardEvent) => {
      const modifier = /Mac|iPhone|iPad/.test(navigator.platform)
        ? evento.metaKey && !evento.ctrlKey
        : evento.ctrlKey && !evento.metaKey;
      if (
        !modifier ||
        evento.key.toLowerCase() !== 'k' ||
        evento.altKey ||
        evento.shiftKey ||
        evento.repeat ||
        evento.isComposing ||
        evento.defaultPrevented
      )
        return;
      evento.preventDefault();
      setBuscadorOpen((abierto) => !abierto);
    };
    window.addEventListener('keydown', atajo);
    return () => window.removeEventListener('keydown', atajo);
  }, []);
  const chatsSheet = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!chatsOpen) return;
    const cerrar = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setChatsOpen(false);
    };
    window.addEventListener('keydown', cerrar);
    const frame = window.requestAnimationFrame(() =>
      chatsSheet.current?.querySelector<HTMLElement>('.conv-open, .conv-new')?.focus(),
    );
    return () => {
      window.removeEventListener('keydown', cerrar);
      window.cancelAnimationFrame(frame);
    };
  }, [chatsOpen]);
  useEffect(() => {
    if (selectedThread) writeUiPreference('ros.thread', selectedThread);
  }, [selectedThread]);
  const titulosDeHilos = useRef(new Map<string, string>());
  const {
    state,
    streams,
    error,
    connected,
    refresh,
    switchingThread,
    prefetchThread,
  } = useAppState(
    session.user!.id,
    selectedThread,
    selectedThread ? titulosDeHilos.current.get(selectedThread) : undefined,
  );
  const threads = useThreads(
    selectedThread ?? state?.threadId,
    state?.messages.length ?? 0,
  );
  for (const hilo of threads.threads) titulosDeHilos.current.set(hilo.id, hilo.title);
  const unreadTotal = threads.threads.reduce((total, thread) => total + (thread.unread ?? 0), 0);
  const unread = useChatUnread(session.user!.id, state);
  const inboxUnread = useInboxUnread();
  useBrowserNotifications(session.user!.id, state);
  useSavedDateFormat();
  useBrowserTimeZone();
  const [collapsed, setCollapsed] = useState(() => readUiPreference('ros.sidebar') !== 'expanded');
  const [toolbarActions, setToolbarActions] = useState<HTMLDivElement | null>(null);
  const [mobileActions, setMobileActions] = useState<HTMLDivElement | null>(null);
  const [mobileHeader, setMobileHeader] = useState(
    () => window.matchMedia?.('(max-width: 640px)').matches ?? false,
  );
  useEffect(() => {
    const media = window.matchMedia?.('(max-width: 640px)');
    const update = () => setMobileHeader(media?.matches ?? false);
    media?.addEventListener('change', update);
    return () => media?.removeEventListener('change', update);
  }, []);
  const [pendingMessageFocus, setPendingMessageFocus] = useState(initialFocusMessageId);
  useEffect(() => {
    if (initialFocusMessageId) onFocusMessageHandled();
  }, [initialFocusMessageId]);
  const [notificationTarget, setNotificationTarget] = useState<{
    threadId: string;
    messageId: string;
  } | null>();
  const [chatRequests, setChatRequests] = useState<Array<{ id: string; text: string }>>([]);
  const askInChat = (text: string) => {
    setChatRequests((current) => [...current, { id: crypto.randomUUID(), text }]);
    navigate('/');
  };
  useEffect(() => subscribeDesktopFocusMessage(setNotificationTarget), []);
  useEffect(() => {
    if (notificationTarget === undefined || (notificationTarget && !state)) return;
    setNotificationTarget(undefined);
    if (notificationTarget && notificationTarget.threadId !== state?.threadId) return;
    navigate('/');
    if (notificationTarget)
      window.dispatchEvent(
        new CustomEvent('ros:focus-message', {
          detail: { messageId: notificationTarget.messageId },
        }),
      );
  }, [notificationTarget, state]);
  useEffect(() => {
    const focusMessage = (event: Event) => {
      const detail = (event as CustomEvent<{ messageId?: unknown }>).detail;
      if (typeof detail?.messageId === 'string') {
        if (!state) setPendingMessageFocus(detail.messageId);
        navigate('/');
      }
    };
    window.addEventListener('ros:focus-message', focusMessage);
    return () => window.removeEventListener('ros:focus-message', focusMessage);
  }, [state]);
  const hasMessages = state ? state.messages.length > 0 : null;
  useEffect(() => {
    if (hasMessages !== null)
      writeUiPreference('ros.chat-layout', hasMessages ? 'conversation' : 'welcome');
  }, [hasMessages]);
  const [entering, setEntering] = useState(true);
  useEffect(() => {
    const timer = setTimeout(() => setEntering(false), 600);
    return () => clearTimeout(timer);
  }, []);
  useEffect(() => {
    prefetchPageData([
      '/api/trust',
      '/api/tasks',
      '/api/schedules',
      '/api/tareas?abiertas=false',
      '/api/apps',
      '/api/apps/catalog',
      '/api/memory',
      '/api/skills',
    ]);
  }, []);
  useEffect(() => {
    writeUiPreference('ros.sidebar', collapsed ? 'collapsed' : 'expanded');
  }, [collapsed]);
  function toggleSidebar() {
    setCollapsed((value) => !value);
  }
  return (
    <div
      className={`app-shell ${collapsed ? 'sidebar-collapsed' : ''} ${entering ? 'shell-entering' : ''} ${settingsPage(path) ? 'settings-open' : ''} ${path === '/' ? 'chat-open' : ''} ${path.startsWith('/inbox') ? 'inbox-open' : ''}`}
    >
      <a href="#workspace" className="skip-link">
        Ir al contenido
      </a>
      {desktopSettingsAvailable() && <DesktopToolbar actionsRef={setToolbarActions} />}
      <Buscador abierto={buscadorOpen} onCerrar={() => setBuscadorOpen(false)} />
      {!settingsPage(path) && (
        <Sidebar
          path={path}
          onBuscar={() => setBuscadorOpen(true)}
          unreadCount={unreadTotal || unread.count}
          inboxUnread={inboxUnread}
          unreadPending={unread.pending}
          presence={
            !connected
              ? undefined
              : state?.turns[0]?.status === 'waiting' ||
                  state?.tasks?.some((task) => task.status === 'needs_you')
                ? 'waiting'
                : state?.activity?.some((item) => !item.background)
                  ? 'working'
                  : undefined
          }
          onToggle={toggleSidebar}
          onNavigate={navigate}
          account={account}
          actionsRef={setMobileActions}
          crmSuite={session.capabilities.crmSuite !== false}
        />
      )}
      <div className="workspace-frame">
        {!settingsPage(path) && <SidebarToggle collapsed={collapsed} onToggle={toggleSidebar} />}
        <div className="workspace-body">
          <main id="workspace" className="main-workspace" tabIndex={-1}>
            <div className="chat-route" hidden={path !== '/'}>
              <button
                className="chats-toggle"
                onClick={() => setChatsOpen(true)}
                aria-label="Abrir conversaciones"
              >
                <MessageCircle size={15} aria-hidden="true" />
                Conversaciones
              </button>
              <Conversations
                threads={threads.threads}
                activeId={state?.threadId}
                loading={threads.loading}
                error={threads.error}
                onSelect={(id) => {
                  setSelectedThread(id);
                  setChatsOpen(false);
                  navigate('/');
                }}
                onPrefetch={prefetchThread}
                onCreate={() => {
                  void threads
                    .create()
                    .then((id) => {
                      setSelectedThread(id);
                      navigate('/');
                    })
                    .catch(() => refresh());
                }}
                onRename={(id, title) => void threads.rename(id, title)}
                onDelete={(id) => {
                  void threads
                    .remove(id)
                    .then(() => {
                      if (state?.threadId !== id) return;
                      setSelectedThread(null);
                      void refresh();
                    })
                    .catch(() => void threads.reload());
                }}
              />
              {state ? (
                <Chat
                  ownerId={session.user!.id}
                  state={state}
                  streams={streams}
                  connected={connected}
                  refresh={refresh}
                  initialFocusMessageId={pendingMessageFocus}
                  onReturnToMemory={onReturnToMemory}
                  toolbarActions={
                    path === '/'
                      ? !desktopSettingsAvailable() && mobileHeader
                        ? mobileActions
                        : toolbarActions
                      : null
                  }
                  visible={path === '/'}
                  readCursor={unread.cursor}
                  readUnavailable={unread.unavailable}
                  onReadLatest={unread.markRead}
                  onFeedback={onFeedback}
                  onDismissFeedbackDiscovery={onDismissFeedbackDiscovery}
                  switchingThread={switchingThread}
                  requestedMessage={chatRequests[0]}
                  onRequestHandled={(id) =>
                    setChatRequests((current) => current.filter((request) => request.id !== id))
                  }
                />
              ) : error ? (
                <div className="initial-loading">
                  <Notice>{error}</Notice>
                  <Button variant="outline" onClick={() => void refresh()}>
                    Reintentar
                  </Button>
                </div>
              ) : (
                <ChatSkeleton />
              )}
              <ChatMargin />
              {chatsOpen && (
                <div
                  ref={chatsSheet}
                  className="chats-sheet"
                  role="dialog"
                  aria-modal="true"
                  aria-label="Conversaciones"
                  onClick={(event) => {
                    if (event.target === event.currentTarget) setChatsOpen(false);
                  }}
                >
                  <div className="chats-sheet-body">
                    <Conversations
                      threads={threads.threads}
                      activeId={state?.threadId}
                      loading={threads.loading}
                      error={threads.error}
                      onSelect={(id) => {
                        setSelectedThread(id);
                        setChatsOpen(false);
                        navigate('/');
                      }}
                      onPrefetch={prefetchThread}
                      onCreate={() => {
                        void threads.create().then((id) => {
                          setSelectedThread(id);
                          setChatsOpen(false);
                          navigate('/');
                        });
                      }}
                      onRename={(id, title) => void threads.rename(id, title)}
                      onDelete={(id) => {
                        void threads.remove(id).then(() => {
                          if (state?.threadId !== id) return;
                          setSelectedThread(null);
                          void refresh();
                        });
                      }}
                    />
                    <button
                      className="chats-sheet-close"
                      onClick={() => setChatsOpen(false)}
                      aria-label="Cerrar conversaciones"
                    >
                      <X size={16} />
                    </button>
                  </div>
                </div>
              )}
            </div>
            {session.capabilities.crmSuite !== false &&
              (path === '/inbox' || path.startsWith('/inbox/')) && (
              <Inbox
                jid={
                  path.startsWith('/inbox/') ? decodeURIComponent(path.slice('/inbox/'.length)) : undefined
                }
              />
            )}
            {path === '/crm' && <ClientesHub seccion="contactos" path={path} />}
            {path === '/crm/contactos' && <ClientesHub seccion="contactos" path={path} />}
            {path === '/crm/empresas' && <ClientesHub seccion="empresas" path={path} />}
            {path === '/crm/embudo' && <ClientesHub seccion="embudo" path={path} />}
            {path === '/crm/secuencias' && <ClientesHub seccion="seguimiento" path={path} />}
            {path === '/crm/campanas' && <ClientesHub seccion="campanas" path={path} />}
            {path === '/panel' && <PanelHub seccion="resumen" path={path} />}
            {path === '/panel/ventas' && <PanelHub seccion="ventas" path={path} />}
            {path === '/agentes' && <AgenteHub seccion="agente" path={path} />}
            {path === '/agentes/conocimiento' && (
              <AgenteHub seccion="conocimiento" path={path} />
            )}
            {path === '/agentes/reglas' && <AgenteHub seccion="reglas" path={path} />}
            {path === '/agentes/enrutadores' && (
              <AgenteHub seccion="enrutadores" path={path} />
            )}
            {path === '/agentes/casos' && <AgenteHub seccion="casos" path={path} />}
            {path === '/channels/plantillas' && (
              <ClientesHub seccion="plantillas" path={path} />
            )}
            {/* Los dos caminos son la misma pantalla: los números que tienes
             * enlazados viven dentro de los canales, no aparte. */}
            {(path === '/channels' || path === '/channels/cuentas') && <Channels />}
            {path === '/webhooks' && <Webhooks />}
            {path === '/usage' && <Usage />}
            {path === '/apps' && <Apps configuration={state?.configuration} onAsk={askInChat} />}
            {path === '/skills' && <Skills />}
            {path === '/ventas' && <Ventas />}
            {path === '/ventas/reportes' && <VentasReportes />}
            {path === '/ventas/secuencias' && <VentasSecuencias />}
            {path === '/ventas/campanias' && <VentasCampanias />}
            {path === '/analitica' && <VentasReportes />}
            {path === '/campanas' && <VentasCampanias />}
            {path === '/secuencias' && <VentasSecuencias />}
            {path.startsWith('/negocios/') && (
              <NegocioFicha id={decodeURIComponent(path.slice('/negocios/'.length))} />
            )}
            {path.startsWith('/contactos/') && (
              <Contacto jid={decodeURIComponent(path.slice('/contactos/'.length))} />
            )}
            {path === '/tasks' && (
              <Scheduled onAsk={askInChat} activity={connected ? state?.activity : undefined} />
            )}
            {settings}
            {!settingsPage(path) &&
              !path.startsWith('/contactos/') &&
              !path.startsWith('/ventas/') &&
              !path.startsWith('/negocios/') &&
              !path.startsWith('/inbox') &&
              /* La memoria se abre encima del chat: es una capa, no una
               * pantalla, así que aquí no se complaint. */
              path !== '/memory' &&
              !esRutaDeNavegacion(path) && (
                <div className="empty-state">
                  <h1>Esta página no existe.</h1>
                  <Button variant="outline" onClick={() => navigate('/')}>
                    <ArrowLeft size={16} />
                    Volver al chat
                  </Button>
                </div>
              )}
            {state && (error || !connected) && (
              <div className="connection-notice">
                <Notice kind={error ? 'error' : 'info'}>{error || 'Reconectando…'}</Notice>
              </div>
            )}
          </main>
        </div>
      </div>
      <PetOverlay
        ownerId={session.user!.id}
        state={state}
        onOpenSettings={() => account.onSettings('General')}
      />
    </div>
  );
}
function BrowserNotificationWindow({
  ownerId,
  onFocusMessage,
}: {
  ownerId: string;
  onFocusMessage(messageId: string): void;
}) {
  const { state } = useAppState(ownerId);
  useBrowserNotifications(ownerId, state);
  useEffect(() => {
    const focusMessage = (event: Event) => {
      const detail = (event as CustomEvent<{ messageId?: unknown }>).detail;
      if (typeof detail?.messageId === 'string') {
        onFocusMessage(detail.messageId);
        navigate('/');
      }
    };
    window.addEventListener('ros:focus-message', focusMessage);
    return () => window.removeEventListener('ros:focus-message', focusMessage);
  }, [onFocusMessage]);
  return null;
}

function AuthenticatedApp({
  path,
  session,
  saving,
  onAccountUpdate,
  onLogout,
  feedbackRequest,
  onFeedbackHandled,
}: {
  path: string;
  session: SessionResponse;
  saving: boolean;
  onAccountUpdate(change: AccountUpdate): Promise<void>;
  onLogout(): Promise<void>;
  feedbackRequest: number;
  onFeedbackHandled(): void;
}) {
  const feedbackDiscoveryKey = `ros.feedback.discovery.${session.user!.id}` as const;
  const [feedbackDiscovery, setFeedbackDiscovery] = useState(
    () => readUiPreference(feedbackDiscoveryKey) === 'pending',
  );
  const dismissFeedbackDiscovery = () => {
    writeUiPreference(feedbackDiscoveryKey, 'dismissed');
    setFeedbackDiscovery(false);
  };
  const [feedbackOpen, setFeedbackOpen] = useState(false);
  const [feedbackScreenshot, setFeedbackScreenshot] = useState<File | null>(null);
  const draftCapture = useMemo(() => createFeedbackCapture(session.user!.id), [session.user!.id]);
  const feedbackCapture = useRef<Promise<File | null> | null>(null);
  const feedbackTrigger = useRef<HTMLElement | null>(null);
  const openFeedback = async () => {
    if (feedbackOpen || feedbackCapture.current) return;
    dismissFeedbackDiscovery();
    feedbackTrigger.current =
      document.activeElement !== document.body ? (document.activeElement as HTMLElement) : null;
    const capture = draftCapture.capture();
    feedbackCapture.current = capture;
    const screenshot = await capture;
    if (feedbackCapture.current !== capture) return;
    feedbackCapture.current = null;
    setFeedbackScreenshot(screenshot);
    setFeedbackOpen(true);
  };
  useLayoutEffect(() => {
    setFeedbackOpen(false);
    setFeedbackScreenshot(null);
    return () => {
      feedbackCapture.current = null;
    };
  }, [session.user!.id]);
  useEffect(() => {
    if (!feedbackRequest) return;
    openFeedback();
    onFeedbackHandled();
  }, [feedbackRequest, onFeedbackHandled]);
  const settingsOpen = settingsPage(path);
  const settingsReturn = useRef<{ path: string; trigger: HTMLElement | null }>({
    path: settingsOpen || path === '/memory' ? '/' : path,
    trigger: null,
  });
  useEffect(() => {
    if (!settingsOpen && path !== '/memory') settingsReturn.current = { path, trigger: null };
  }, [path, settingsOpen]);
  const [browserNotificationTarget, setBrowserNotificationTarget] = useState<string>();
  const [memorySource, setMemorySource] = useState(false);
  useEffect(() => {
    if (path !== '/') setMemorySource(false);
  }, [path]);
  useEffect(() => {
    const focus = (event: Event) => {
      const detail = (event as CustomEvent<{ source?: unknown }>).detail;
      if (detail?.source !== 'memory') setMemorySource(false);
    };
    window.addEventListener('ros:focus-message', focus);
    return () => window.removeEventListener('ros:focus-message', focus);
  }, []);
  const [finishingOnboarding, setFinishingOnboarding] = useState(false);
  const onboarding =
    finishingOnboarding || !session.settings!.onboardingCompleted || replayingOnboarding(path);
  useEffect(() => {
    if (
      !onboarding ||
      path === '/browser' ||
      path === '/browser'
    )
      desktopRendererReady();
  }, [onboarding, path]);
  const [settingsRequest, setSettingsRequest] = useState(0);
  const settingsTab: AccountTab =
    settingsSections.find((section) => section.path === path)?.label ?? 'General';
  const settingsPath = (tab: AccountTab) =>
    settingsSections.find((section) => section.label === tab)?.path ?? '/settings';
  const openSettings = (tab: AccountTab, trigger?: HTMLElement) => {
    const current = window.location.pathname;
    if (!settingsPage(current) && current !== '/memory')
      settingsReturn.current = {
        path: current,
        trigger:
          trigger ??
          (document.activeElement instanceof HTMLElement && document.activeElement !== document.body
            ? document.activeElement
            : null),
      };
    setSettingsRequest((current) => current + 1);
    navigate(settingsPath(tab));
  };
  const openPage = (value: string, trigger?: HTMLElement) => {
    const destination = appPagePath(value);
    if (!destination) return;
    if (settingsPage(destination))
      openSettings(
        settingsSections.find((section) => section.path === destination)?.label ?? 'General',
        trigger,
      );
    else {
      navigate(destination);
      window.requestAnimationFrame(() => document.getElementById('workspace')?.focus());
    }
  };
  useEffect(
    () =>
      subscribeDesktopSettings((section) =>
        openSettings(section === 'models' ? 'Modelos' : 'General'),
      ),
    [],
  );
  const pendingDesktopPage = useRef<string | null>(null);
  useEffect(() => {
    if (!onboarding && pendingDesktopPage.current) {
      const destination = pendingDesktopPage.current;
      pendingDesktopPage.current = null;
      openPage(destination);
    }
    return subscribeDesktopNavigation((path) => {
      const destination = appPagePath(path);
      if (!destination) return;
      if (onboarding) {
        if (destination !== '/apps') pendingDesktopPage.current = destination;
      } else openPage(destination);
    });
  }, [onboarding]);
  useEffect(() => {
    if (path !== '/memory' || !session.settings!.onboardingCompleted) return;
    replaceNavigation('/settings/memory');
  }, [path, session.settings!.onboardingCompleted]);
  useEffect(() => {
    const openAppLink = (event: MouseEvent) => {
      const link =
        event.target instanceof Element && event.target.closest<HTMLAnchorElement>('a[href]');
      if (
        !link ||
        event.defaultPrevented ||
        event.button ||
        event.metaKey ||
        event.ctrlKey ||
        event.shiftKey ||
        event.altKey ||
        link.hasAttribute('download') ||
        (link.target && link.target !== '_self')
      )
        return;
      const url = new URL(link.href);
      if (url.origin !== window.location.origin || url.search || url.hash) return;
      const destination = appPagePath(url.pathname);
      if (!destination) return;
      event.preventDefault();
      openPage(destination, link);
    };
    document.addEventListener('click', openAppLink);
    return () => document.removeEventListener('click', openAppLink);
  }, []);
  useEffect(() => {
    if (!desktopSettingsAvailable()) return;
    const shortcut = (event: KeyboardEvent) => {
      const modifier = /Mac|iPhone|iPad/.test(navigator.platform)
        ? event.metaKey && !event.ctrlKey
        : event.ctrlKey && !event.metaKey;
      if (
        !modifier ||
        event.key !== ',' ||
        event.altKey ||
        event.shiftKey ||
        event.repeat ||
        event.isComposing ||
        event.defaultPrevented
      )
        return;
      if (
        document.querySelector('[role="dialog"], [role="alertdialog"], dialog[open]') &&
        !settingsOpen
      )
        return;
      event.preventDefault();
      if (!settingsOpen) openSettings('General');
    };
    window.addEventListener('keydown', shortcut);
    return () => window.removeEventListener('keydown', shortcut);
  }, [settingsOpen]);
  const account: AccountControls = {
    user: session.user!,
    theme: session.settings!.theme,
    usageData: session.settings!.usageData,
    traces: session.capabilities.traces ? session.settings!.traces : undefined,
    saving,
    onSettings: openSettings,
    onTheme: (theme) => onAccountUpdate({ theme }),
    onUsageData: (usageData) => onAccountUpdate({ usageData }),
    onTraces: (traces) => onAccountUpdate({ traces }),
    // cerrar sesion cierra el candado del servidor, limpia lo que habia en el
    // navegador y lleva a la pantalla del token; en otras pestanas abiertas el
    // aviso de sesion cambiada las devuelve a esa misma pantalla
    onLogout: async () => {
      await onLogout();
      window.dispatchEvent(new CustomEvent('ros:session-changed'));
      navigate('/app');
    },
  };
  const allowed = path !== '/browser' || session.capabilities.developer;
  return (
    <>
      {!allowed ? (
        <main className="empty-state">
          <h1>Esta página no existe.</h1>
          <Button variant="outline" onClick={() => navigate('/')}>
            Volver al chat
          </Button>
        </main>
      ) : onboarding ? (
        <Onboarding
          user={session.user!}
          onFeedback={openFeedback}
          usageShared={Boolean(session.analytics?.enabled)}
          updatesEmail={session.capabilities.updatesEmail}
          traces={account.traces}
          onTraces={account.onTraces}
          onComplete={async () => {
            setFinishingOnboarding(true);
            if (!session.settings!.onboardingCompleted)
              await onAccountUpdate({ onboardingCompleted: true });
            if (desktopSettingsAvailable())
              await saveDesktopSettings({ onboardingCompleted: true });
            pendingDesktopPage.current = null;
            replaceNavigation('/');
            setFinishingOnboarding(false);
          }}
        />
      ) : (
        <>
          <Workspace
            path={path}
            session={session}
            account={account}
            initialFocusMessageId={browserNotificationTarget}
            onFocusMessageHandled={() => setBrowserNotificationTarget(undefined)}
            onReturnToMemory={memorySource ? () => openSettings('Memoria') : undefined}
            settings={
              <AccountSettings
                account={account}
                open={settingsOpen}
                initialTab={settingsTab}
                openRequest={settingsRequest}
                onOpenSource={(messageId) => {
                  setMemorySource(true);
                  window.dispatchEvent(
                    new CustomEvent('ros:focus-message', {
                      detail: { messageId, source: 'memory' },
                    }),
                  );
                }}
                onOpenChange={(open) => {
                  if (!open) {
                    const previous = settingsReturn.current;
                    navigate(previous.path);
                    window.requestAnimationFrame(() => {
                      if (window.location.pathname !== previous.path) return;
                      if (
                        previous.trigger?.isConnected &&
                        !previous.trigger.closest('[hidden], [inert]')
                      ) {
                        previous.trigger.focus({ preventScroll: true });
                        if (document.activeElement === previous.trigger) return;
                      }
                      const composer =
                        previous.path === '/'
                          ? document.querySelector<HTMLElement>(
                              '.composer-editor[contenteditable="true"]',
                            )
                          : null;
                      (composer ?? document.getElementById('workspace'))?.focus({
                        preventScroll: true,
                      });
                    });
                  }
                }}
                onTabChange={(tab, replace) => {
                  if (replace) {
                    replaceNavigation(settingsPath(tab));
                  } else navigate(settingsPath(tab));
                }}
                onReplayOnboarding={
                  import.meta.env?.DEV === true && !desktopSettingsAvailable()
                    ? () => navigate('/onboarding?replay=1')
                    : undefined
                }
              />
            }
            onFeedback={openFeedback}
            onDismissFeedbackDiscovery={
              feedbackDiscovery && !feedbackOpen && !settingsOpen
                ? dismissFeedbackDiscovery
                : undefined
            }
          />
        </>
      )}
      <FeedbackDialog
        key={session.user!.id}
        ownerId={session.user!.id}
        screenshot={feedbackScreenshot}
        onDraftCleared={draftCapture.reset}
        open={feedbackOpen}
        onOpenChange={setFeedbackOpen}
        returnFocus={() =>
          feedbackTrigger.current?.isConnected
            ? feedbackTrigger.current
            : document.getElementById('feedback-launcher')
        }
      />
    </>
  );
}
function AccountApp({
  sessionState,
  path,
  setPath,
  feedbackRequest,
  onFeedbackHandled,
}: {
  sessionState: ReturnType<typeof useSession>;
  path: string;
  setPath(path: string): void;
  feedbackRequest: number;
  onFeedbackHandled(): void;
}) {
  const { session } = sessionState;
  useEffect(() => {
    if (!sessionState.loading && (!session?.user || !session.settings)) desktopRendererReady();
  }, [sessionState.loading, session?.user, session?.settings]);
  useLayoutEffect(() => {
    if (sessionState.loading || !session?.user) return;
    const secure = path === '/browser';
    if (path === '/memory' && session.settings?.onboardingCompleted) return;
    capturePageview(
      (!session.settings?.onboardingCompleted || replayingOnboarding(path)) && !secure
        ? '/onboarding'
        : path === '/onboarding'
          ? '/'
          : (secure && (path !== '/browser' || session.capabilities.developer)) ||
              settingsPage(path) ||
              esRutaDeNavegacion(path)
            ? path
            : '/not-found',
    );
  }, [path, sessionState.loading, session]);
  useEffect(() => {
    if (sessionState.loading || !session?.user || !session.settings) return;
    const secure = path === '/browser';
    const next =
      !session.settings.onboardingCompleted && !secure
        ? '/onboarding'
        : path === '/onboarding' && !replayingOnboarding(path)
          ? '/'
          : null;
    if (next && next !== path) {
      window.history.replaceState(null, '', next);
      setPath(next);
    }
  }, [sessionState.loading, session?.user?.id, session?.settings?.onboardingCompleted, path]);
  // la pantalla del token es de «no hay sesion», no de «todavia no se sabe»:
  // con locked solo alcanzaba para que apareciera un segundo encima de la
  // portada cada vez que un re-chequeo de sesion estaba en vuelo
  if (sessionState.locked && sessionState.resolution === 'anonymous')
    if (!desktopSettingsAvailable()) return <ServerAccess onConnected={sessionState.refresh} />;
    else
      return (
        <main className="empty-state">
          <p>Abrir Rous ✨ en la app de escritorio.</p>
        </main>
      );
  if (sessionState.loading)
    return <RousBoot label={sessionState.signingOut ? 'Cerrando sesión…' : 'Abriendo Rous ✨…'} />;
  if (!session?.user || !session.settings)
    return (
      <main className="initial-loading">
        <Notice>{sessionState.error || 'No se pudo abrir Rous ✨.'}</Notice>
        <Button variant="outline" onClick={() => void sessionState.refresh()}>
          Reintentar
        </Button>
      </main>
    );
  const key = `${session.user.id}:${sessionState.epoch}`;
  return (
    <AuthenticatedApp
      key={key}
      path={path === '/onboarding' && !replayingOnboarding(path) ? '/' : path}
      session={session}
      saving={sessionState.mutating}
      onAccountUpdate={sessionState.update}
      onLogout={sessionState.logout}
      feedbackRequest={feedbackRequest}
      onFeedbackHandled={onFeedbackHandled}
    />
  );
}

export function App({ sessionState }: { sessionState: ReturnType<typeof useSession> }) {
  const [path, setPath] = useState(window.location.pathname);
  const [feedbackRequest, setFeedbackRequest] = useState(0);
  const [updating, setUpdating] = useState(false);
  useEffect(() => {
    let received = false;
    const stop = subscribeDesktopStatus((status) => {
      received = true;
      setUpdating(status.phase === 'updating');
    });
    void desktopStatus()
      ?.then((status) => {
        if (!received) setUpdating(status.phase === 'updating');
      })
      .catch(() => {});
    return stop;
  }, []);
  useEffect(() => {
    return subscribeNavigation(() => setPath(window.location.pathname));
  }, []);
  useEffect(() => {
    if (path === '/app' && !sessionState.loading && sessionState.session?.user)
      replaceNavigation('/');
  }, [path, sessionState.loading, sessionState.session?.user?.id]);
  // Las direcciones viejas llevan a su sitio canónico.
  //
  // Cada pantalla que se movió dentro de un área («/plantillas» ahora es una
  // pestaña de Canales) deja su dirección atrás, y quien la tenga escrita
  // —en un chat, en un documento, en un enlace— llega igual a la pantalla.
  // Las páginas y las APIs viejas siguen existiendo; esto solo evita que la
  // gente se quede con direcciones que ya no significan nada.
  useEffect(() => {
    // Con la suite apagada se quedan las direcciones viejas: el cambio de
    // rutas llega con la suite, no antes. Se espera a que la sesión esté
    // cargada, porque hasta entonces no se sabe si la suite está encendida.
    if (!sessionState.session) return;
    if (sessionState.session.capabilities.crmSuite === false) return;
    const destino = rutasViejas[path];
    if (destino) replaceNavigation(destino);
  }, [path, sessionState.session]);
  // Rollback de la suite: la bandeja nueva desaparece y se vuelve al chat.
  useEffect(() => {
    if (
      sessionState.session?.capabilities.crmSuite === false &&
      (path === '/inbox' || path.startsWith('/inbox/'))
    )
      replaceNavigation('/');
  }, [path, sessionState.session?.capabilities.crmSuite]);
  useEffect(
    () =>
      onFeedbackRequested(() => {
        if (/^\/privacy\/?$/.test(window.location.pathname)) navigate('/');
        setFeedbackRequest((value) => value + 1);
      }),
    [],
  );
  return (
    <>
      {desktopSettingsAvailable() && <div className="desktop-titlebar" aria-hidden="true" />}
      {updating ? (
        <SetupProgress title="Actualizando Rous ✨…" description="Rous ✨ se abre de nuevo cuando termina." />
      ) : /^\/privacy\/?$/.test(path) ? (
        <Privacy />
      ) : /^\/planes\/?$/.test(path) ? (
        <Planes />
      ) : /^\/contacto\/?$/.test(path) ? (
        <ContactoPublico />
      ) : path === '/app' &&
        sessionState.loading &&
        sessionState.resolution === 'unknown' ? (
        <RousBoot />
      ) : path === '/app' &&
        !sessionState.session?.user &&
        !sessionState.error &&
        sessionState.resolution === 'anonymous' ? (
        <ServerAccess onConnected={sessionState.refresh} />
      ) : path === '/' &&
        sessionState.loading &&
        sessionState.resolution === 'unknown' ? (
        <RousBoot />
      ) : path === '/' &&
        !sessionState.session?.user &&
        !sessionState.error &&
        sessionState.resolution === 'anonymous' ? (
        <Landing />
      ) : (
        <AccountApp
          sessionState={sessionState}
          path={path}
          setPath={setPath}
          feedbackRequest={feedbackRequest}
          onFeedbackHandled={() => setFeedbackRequest(0)}
        />
      )}
      {desktopSettingsAvailable() && !updating && <DesktopUpdateToast />}
    </>
  );
}
