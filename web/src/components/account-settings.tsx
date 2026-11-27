import { useCallback, useEffect, useId, useLayoutEffect, useRef, useState } from 'react';
import {
  ArrowLeft,
  ArrowUpRight,
  Bell,
  Blocks,
  Brain,
  Ellipsis,
  KeyRound,
  Link2,
  MessageSquareText,
  Mic,
  PawPrint,
  Power,
  Send,
  Settings,
  ShieldCheck,
  Sparkles,
  Webhook,
} from './icons';
import type { AccountControls, AccountTab } from './account-menu';
import {
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
  Notice,
  Switch,
} from './ui';
import { DataSharing } from './data-sharing';
import { LocalFilesKeepOut } from './local-files-keep-out';
import { ModelSettings } from './models';
import { VoiceSettings } from './voice-settings';
import { Memory, type MemoryNavigationState } from '../pages/memory';
import { GeneralPreferences, QuietHours } from './settings-preferences';
import { PetSettingsSection } from './pet/pet-settings';
import { SettingsDraftContext, useSettingsDrafts } from './settings-drafts';
import { ActionMenu, ActionMenuItem } from './action-menu';
import { BrowserNotificationSettings } from './browser-notifications';
import { useDesktopSettings } from './desktop-settings';
import {
  desktopRuntimeAvailable,
  desktopSettingsAvailable,
  removeDesktopData,
} from '../lib/desktop';
import { guardNavigation, navigate } from '../lib/navigation';
import { captureAnalytics, type AnalyticsProperties } from '../lib/analytics';
import { errorMessage } from '../lib/api';

const sectionNames: Record<string, string> = {
  conexiones: 'Cuentas y conexiones',
  general: 'General',
  pet: 'Mascota',
  notifications: 'Notificaciones',
  models: 'Modelos',
  voice: 'Voz y audio',
  memory: 'Memoria',
  privacy: 'Privacidad y datos',
  session: 'Sesión',
};

export const settingsSections = [
  {
    id: 'conexiones',
    label: 'Cuentas y conexiones',
    path: '/settings/conexiones',
    icon: Link2,
  },
  { id: 'general', label: 'General', path: '/settings', icon: Settings },
  { id: 'pet', label: 'Pet', path: '/settings/pet', icon: PawPrint },
  { id: 'notifications', label: 'Notifications', path: '/settings/notifications', icon: Bell },
  { id: 'models', label: 'Models', path: '/settings/models', icon: KeyRound },
  { id: 'voice', label: 'Voice & audio', path: '/settings/voice', icon: Mic },
  { id: 'memory', label: 'Memory', path: '/settings/memory', icon: Brain },
  { id: 'privacy', label: 'Privacy & data', path: '/settings/privacy', icon: ShieldCheck },
  { id: 'session', label: 'Session', path: '/settings/session', icon: Power },
] as const;

export function isSettingsPage(path: string) {
  return settingsSections.some((section) => section.path === path);
}

export function AccountSettings({
  account,
  open,
  initialTab,
  openRequest,
  onOpenChange,
  onReplayOnboarding,
  onTabChange,
  onOpenSource,
}: {
  account: AccountControls;
  open: boolean;
  initialTab: AccountTab;
  openRequest: number;
  onOpenChange(open: boolean): void;
  onReplayOnboarding?(): void;
  onTabChange?(tab: AccountTab, replace?: boolean): void;
  onOpenSource?(messageId: string): void;
}) {
  const id = useId();
  const desktop = desktopSettingsAvailable();
  const native = useDesktopSettings(desktop && open);
  const { drafts, register } = useSettingsDrafts();
  const selected =
    settingsSections.find((section) => section.label === initialTab) ?? settingsSections[0];
  const [section, setSection] = useState<string>(selected.id);
  const [voiceBusy, setVoiceBusy] = useState(false);
  const [saving, setSaving] = useState(false);
  const [review, setReview] = useState(false);
  const [error, setError] = useState('');
  const [privacyError, setPrivacyError] = useState('');
  const [removing, setRemoving] = useState(false);
  const [loggingOut, setLoggingOut] = useState(false);
  const [sessionError, setSessionError] = useState('');
  const content = useRef<HTMLDivElement>(null);
  const jumped = useRef<{ target: string; top: number } | null>(null);
  const title = useRef<HTMLHeadingElement>(null);
  const reviewTitle = useRef<HTMLHeadingElement>(null);
  const exitAction = useRef<(() => void) | null>(null);
  const memorySourceView = useRef<{ ownerId: string; view: MemoryNavigationState } | null>(null);
  const allowExit = useRef(false);
  const active = useRef(true);
  const current = useRef({ drafts, busy: false });
  const busy =
    saving ||
    voiceBusy ||
    native.busy ||
    account.saving ||
    removing ||
    drafts.some((draft) => draft.busy);
  current.current = { drafts, busy };
  const changed = drafts.filter((draft) => draft.changes.length);
  const changes = changed.flatMap((draft) => draft.changes);
  const recorded = useRef('');
  const runExit = useCallback((action: () => void) => {
    allowExit.current = true;
    action();
    queueMicrotask(() => {
      allowExit.current = false;
    });
  }, []);
  const requestExit = useCallback(
    (action: () => void) => {
      if (current.current.busy) {
        setError('Espera a que termine el cambio actual.');
        return false;
      }
      if (current.current.drafts.some((draft) => draft.changes.length)) {
        exitAction.current = action;
        setReview(true);
        return false;
      }
      runExit(action);
      return true;
    },
    [runExit],
  );
  useEffect(() => {
    active.current = true;
    return () => {
      active.current = false;
    };
  }, []);
  useEffect(() => {
    if (!open) return;
    return guardNavigation((path, proceed) => {
      if (allowExit.current || isSettingsPage(path.split(/[?#]/, 1)[0])) return true;
      if (!current.current.busy && !current.current.drafts.some((draft) => draft.changes.length))
        return true;
      requestExit(proceed);
      return false;
    });
  }, [open, requestExit]);
  useEffect(() => {
    const unload = (event: BeforeUnloadEvent) => {
      if (
        open &&
        (current.current.busy || current.current.drafts.some((draft) => draft.changes.length))
      )
        event.preventDefault();
    };
    window.addEventListener('beforeunload', unload);
    return () => window.removeEventListener('beforeunload', unload);
  }, [open]);
  useEffect(() => {
    if (!open) return;
    const escape = (event: KeyboardEvent) => {
      if (
        event.key !== 'Escape' ||
        event.defaultPrevented ||
        event.isComposing ||
        event.repeat ||
        event.altKey ||
        event.ctrlKey ||
        event.metaKey ||
        event.shiftKey
      )
        return;
      const overlays = document.querySelectorAll<HTMLElement>(
        '[role="dialog"], [role="alertdialog"], [role="menu"], [role="listbox"], [role="combobox"][aria-expanded="true"], dialog[open]',
      );
      if (
        [...overlays].some(
          (overlay) =>
            !overlay.closest('[hidden], [inert]') &&
            overlay.dataset.state !== 'closed' &&
            overlay.getClientRects().length &&
            getComputedStyle(overlay).visibility !== 'hidden',
        )
      )
        return;
      event.preventDefault();
      requestExit(() => onOpenChange(false));
    };
    window.addEventListener('keydown', escape);
    return () => window.removeEventListener('keydown', escape);
  }, [open, onOpenChange, requestExit]);
  function jump(target: string, smooth = false, focus = true) {
    const scroller = content.current;
    const heading = document.getElementById(`${id}-${target}`);
    if (!scroller || !heading) return;
    const top = Math.max(
      0,
      Math.min(
        heading.getBoundingClientRect().top -
          scroller.getBoundingClientRect().top +
          scroller.scrollTop -
          32,
        scroller.scrollHeight - scroller.clientHeight,
      ),
    );
    jumped.current = { target, top };
    scroller.scrollTo({
      top,
      behavior:
        smooth && !window.matchMedia('(prefers-reduced-motion: reduce)').matches
          ? 'smooth'
          : 'instant',
    });
    setSection(target);
    if (focus) heading.focus({ preventScroll: true });
  }
  useLayoutEffect(() => {
    if (!open) {
      setReview(false);
      exitAction.current = null;
      return;
    }
    setError('');
    memorySourceView.current = null;
    const frame = requestAnimationFrame(() => jump(selected.id));
    return () => cancelAnimationFrame(frame);
  }, [open, selected.id, openRequest]);
  useEffect(() => {
    const scroller = content.current;
    if (!open || !scroller) return;
    const release = () => {
      jumped.current = null;
    };
    const resized =
      typeof ResizeObserver === 'undefined'
        ? undefined
        : new ResizeObserver(() => {
            if (jumped.current) jump(jumped.current.target, false, false);
          });
    for (const child of scroller.children) resized?.observe(child);
    const settings = scroller.closest('.account-settings') ?? scroller;
    const events = ['wheel', 'touchstart', 'pointerdown', 'keydown'] as const;
    for (const name of events)
      settings.addEventListener(name, release, { passive: true, capture: true });
    return () => {
      resized?.disconnect();
      for (const name of events) settings.removeEventListener(name, release, { capture: true });
    };
  }, [open]);
  useEffect(() => {
    if (!open) return;
    const key = `${openRequest}:${section}`;
    if (recorded.current === key) return;
    recorded.current = key;
    captureAnalytics('settings_viewed', {
      tab: section as AnalyticsProperties<'settings_viewed'>['tab'],
    });
  }, [open, openRequest, section]);
  function trackScroll() {
    const scroller = content.current;
    if (!scroller) return;
    if (jumped.current && Math.abs(scroller.scrollTop - jumped.current.top) < 2)
      return setSection(jumped.current.target);
    const top = scroller.getBoundingClientRect().top;
    const reached = settingsSections.filter((candidate) => {
      const heading = document.getElementById(`${id}-${candidate.id}`);
      return heading && heading.getBoundingClientRect().top <= top + 108;
    });
    const atEnd = scroller.scrollHeight - scroller.clientHeight - scroller.scrollTop < 4;
    setSection(atEnd ? (settingsSections.at(-1)?.id ?? 'general') : (reached.at(-1)?.id ?? 'general'));
  }
  async function saveAll(leave: boolean) {
    if (current.current.busy) return;
    const pending = current.current.drafts.filter((draft) => draft.changes.length);
    setSaving(true);
    setError('');
    let success = true;
    for (const draft of pending) {
      const latest = current.current.drafts.find((entry) => entry.id === draft.id);
      if (!latest || latest.revision !== draft.revision) {
        if (latest?.changes.length) success = false;
        continue;
      }
      try {
        if (!(await draft.save())) success = false;
      } catch (cause) {
        success = false;
        if (active.current) setError(errorMessage(cause));
      }
    }
    await new Promise<void>((resolve) => requestAnimationFrame(() => resolve()));
    if (!active.current) return;
    setSaving(false);
    if (!success || current.current.drafts.some((draft) => draft.changes.length)) {
      setError('Algunos cambios necesitan atención. Tus ediciones se conservan.');
      return;
    }
    setReview(false);
    if (leave && exitAction.current) {
      const action = exitAction.current;
      exitAction.current = null;
      runExit(action);
    }
  }
  function discardAll(leave: boolean) {
    if (current.current.busy) return;
    for (const draft of current.current.drafts) draft.discard();
    setError('');
    setReview(false);
    if (leave && exitAction.current) {
      const action = exitAction.current;
      exitAction.current = null;
      runExit(action);
    }
  }
  const source = (messageId: string, view: MemoryNavigationState) =>
    requestExit(() => {
      memorySourceView.current = { ownerId: account.user.id, view };
      if (onOpenSource) onOpenSource(messageId);
      else window.dispatchEvent(new CustomEvent('ros:focus-message', { detail: { messageId } }));
    });
  return (
    <SettingsDraftContext.Provider value={register}>
      <section
        className="account-settings settings-page"
        hidden={!open}
        aria-labelledby={`${id}-heading`}
      >
        {open && (
          <>
            <aside className="settings-sidebar">
              <header>
                <h1 id={`${id}-heading`} ref={title} tabIndex={-1}>
                  Ajustes
                </h1>
                {onReplayOnboarding && (
                  <ActionMenu
                    label="Opciones de ajustes"
                    trigger={
                      <Button variant="ghost" size="icon" title="Opciones de ajustes">
                        <Ellipsis size={18} />
                      </Button>
                    }
                    contentClassName="action-menu-compact"
                  >
                    {(close) => (
                      <ActionMenuItem
                        onClick={() => {
                          close();
                          requestExit(onReplayOnboarding);
                        }}
                      >
                        Repetir la introducción
                      </ActionMenuItem>
                    )}
                  </ActionMenu>
                )}
              </header>
              <nav aria-label="Secciones de ajustes">
                {settingsSections.map(({ id: key, label, icon: Icon }) => (
                  <button
                    key={key}
                    type="button"
                    className="settings-nav-item"
                    aria-current={section === key ? 'location' : undefined}
                    onClick={() => {
                      jump(key, true);
                      onTabChange?.(label);
                    }}
                  >
                    <Icon size={20} aria-hidden="true" />
                    <span>{sectionNames[key] ?? label}</span>
                    {changed.some((draft) => draft.id.toLowerCase().startsWith(key)) && (
                      <span className="settings-dirty-dot" aria-label="Cambios sin guardar" />
                    )}
                  </button>
                ))}
              </nav>
              <Button
                className="settings-back"
                variant="ghost"
                onClick={() => requestExit(() => onOpenChange(false))}
                title="Volver"
                shortcut="Esc"
              >
                <ArrowLeft size={18} aria-hidden="true" />
                Volver
              </Button>
            </aside>
            <div className="settings-main">
              <div className="settings-scroll" ref={content} onScroll={trackScroll}>
                <div className="account-settings-body">
                  {native.error && (
                    <Notice>
                      {native.error}
                      {!native.settings && (
                        <Button variant="ghost" size="sm" onClick={() => void native.refresh()}>
                          Reintentar
                        </Button>
                      )}
                    </Notice>
                  )}
                  <section className="settings-category" aria-labelledby={`${id}-conexiones`}>
                    <h2 id={`${id}-conexiones`} tabIndex={-1}>
                      Cuentas y conexiones
                    </h2>
                    <p className="settings-categoria-bajada">
                      Lo que se conecta una vez y se olvida: dónde entran los mensajes, qué
                      herramientas tiene el agente y a quién se le avisa.
                    </p>
                    <ul className="settings-conexiones">
                      {[
                        {
                          path: '/channels',
                          icon: Send,
                          titulo: 'WhatsApp y Telegram',
                          texto: 'Conectar el número por el que te escriben los clientes.',
                        },
                        {
                          path: '/channels/cuentas',
                          icon: MessageSquareText,
                          titulo: 'Cuentas conectadas',
                          texto: 'Ver y reconectar cada número que tienes enlazado.',
                        },
                        {
                          path: '/apps',
                          icon: Blocks,
                          titulo: 'Apps',
                          texto: 'Google, Notion, Linear y tus propias herramientas.',
                        },
                        {
                          path: '/skills',
                          icon: Sparkles,
                          titulo: 'Guías',
                          texto: 'Las instrucciones que puede leer el agente.',
                        },
                        {
                          path: '/webhooks',
                          icon: Webhook,
                          titulo: 'Avisos a otros sistemas',
                          texto: 'Avisar a otro sistema cuando llega un mensaje o se abre un pendiente.',
                        },
                      ].map((item) => {
                        const Icon = item.icon;
                        return (
                          <li key={item.path}>
                            <Icon size={18} aria-hidden="true" />
                            <span className="settings-conexiones-texto">
                              <strong>{item.titulo}</strong>
                              <small>{item.texto}</small>
                            </span>
                            <Button
                              variant="secondary"
                              size="sm"
                              onClick={() => {
                                requestExit(() => {
                                  onOpenChange(false);
                                  navigate(item.path);
                                });
                              }}
                            >
                              Abrir
                              <ArrowUpRight size={14} aria-hidden="true" />
                            </Button>
                          </li>
                        );
                      })}
                    </ul>
                  </section>
                  <section className="settings-category" aria-labelledby={`${id}-general`}>
                    <h2 id={`${id}-general`} tabIndex={-1}>
                      General
                    </h2>
                    <GeneralPreferences account={account} native={native} desktop={desktop} />
                  </section>
                  <section className="settings-category" aria-labelledby={`${id}-pet`}>
                    <h2 id={`${id}-pet`} tabIndex={-1}>
                      Mascota
                    </h2>
                    <PetSettingsSection ownerId={account.user.id} />
                  </section>
                  <section className="settings-category" aria-labelledby={`${id}-notifications`}>
                    <h2 id={`${id}-notifications`} tabIndex={-1}>
                      Notificaciones
                    </h2>
                    {desktop ? (
                      <section className="account-region">
                        <div className="account-preference-row">
                          <span>Notificaciones</span>
                          <Switch
                            checked={native.settings?.notifications ?? false}
                            disabled={native.busy || !native.settings}
                            aria-label="Notificaciones"
                            onCheckedChange={(notifications) =>
                              void native.save({ notifications }).catch(() => {})
                            }
                          />
                        </div>
                        <p className="field-hint">
                          Si no aparecen, revisa las notificaciones y el modo Concentración de tu
                          ordenador.
                        </p>
                      </section>
                    ) : (
                      <BrowserNotificationSettings ownerId={account.user.id} />
                    )}
                    <QuietHours />
                  </section>
                  <section className="settings-category" aria-labelledby={`${id}-models`}>
                    <h2 id={`${id}-models`} tabIndex={-1}>
                      Modelos
                    </h2>
                    <ModelSettings />
                  </section>
                  <section className="settings-category" aria-labelledby={`${id}-voice`}>
                    <h2 id={`${id}-voice`} tabIndex={-1}>
                      Voz y audio
                    </h2>
                    <VoiceSettings onBusyChange={setVoiceBusy} />
                  </section>
                  <section
                    className="settings-category settings-memory"
                    aria-labelledby={`${id}-memory`}
                  >
                    <h2 id={`${id}-memory`} tabIndex={-1}>
                      Memoria
                    </h2>
                    <Memory
                      onDone={() => requestExit(() => onOpenChange(false))}
                      onOpenSource={source}
                      initialView={
                        memorySourceView.current?.ownerId === account.user.id
                          ? memorySourceView.current.view
                          : undefined
                      }
                    />
                  </section>
                  <section
                    className="settings-category settings-privacy"
                    aria-labelledby={`${id}-privacy`}
                  >
                    <h2 id={`${id}-privacy`} tabIndex={-1}>
                      Privacidad y datos
                    </h2>
                    <DataSharing
                      className="settings-data-sharing"
                      usage={account.usageData}
                      traces={account.traces}
                    />
                    <section className="account-region">
                      <div className="account-preference-row">
                        <span>Compartir datos de uso</span>
                        <Switch
                          checked={account.usageData}
                          disabled={account.saving}
                          aria-label="Compartir datos de uso"
                          onCheckedChange={(usageData) => {
                            setPrivacyError('');
                            void account.onUsageData(usageData).catch((cause) => {
                              if (active.current) setPrivacyError(errorMessage(cause));
                            });
                          }}
                        />
                      </div>
                      <p className="field-hint">
                        Comparte cómo usas Rous ✨, incluidas tus respuestas de la introducción y tu correo
                        si lo diste, sin tus mensajes ni tus grabaciones de pantalla.
                      </p>
                    </section>
                    {account.traces !== undefined && (
                      <section className="account-region">
                        <div className="account-preference-row">
                          <span>Compartir trazas de conversación</span>
                          <Switch
                            checked={account.traces}
                            disabled={account.saving}
                            aria-label="Compartir trazas de conversación"
                            onCheckedChange={(traces) => {
                              setPrivacyError('');
                              void account.onTraces(traces).catch((cause) => {
                                if (active.current) setPrivacyError(errorMessage(cause));
                              });
                            }}
                          />
                        </div>
                        <p className="field-hint">Ayuda a mejorar las respuestas.</p>
                        <p className="field-hint">
                          Se guardan 14 días. Nunca se usan para entrenar modelos de IA.
                        </p>
                      </section>
                    )}
                    <LocalFilesKeepOut />
                    {desktopRuntimeAvailable() && (
                      <section className="account-region">
                        <div className="account-preference-row">
                          <span>Borrar todos los datos</span>
                          <Button
                            variant="destructive"
                            disabled={busy}
                            onClick={() =>
                              requestExit(() => {
                                setRemoving(true);
                                setPrivacyError('');
                                void removeDesktopData()
                                  .catch((cause) => {
                                    if (active.current) setPrivacyError(errorMessage(cause));
                                  })
                                  .finally(() => {
                                    if (active.current) setRemoving(false);
                                  });
                              })
                            }
                          >
                            Borrar todos los datos
                          </Button>
                        </div>
                        <p className="field-hint">
                          Borra los datos de este ordenador y vuelve a empezar la configuración.
                        </p>
                      </section>
                    )}
                    {privacyError && <Notice>{privacyError}</Notice>}
                  </section>
                  <section
                    className="settings-category settings-session"
                    aria-labelledby={`${id}-session`}
                  >
                    <h2 id={`${id}-session`} tabIndex={-1}>
                      Sesión
                    </h2>
                    <section className="account-region">
                      <div className="account-preference-row">
                        <span>Cerrar sesión</span>
                        <Button
                          variant="outline"
                          disabled={busy || loggingOut}
                          onClick={() =>
                            requestExit(() => {
                              setSessionError('');
                              setLoggingOut(true);
                              void account.onLogout().catch((cause) => {
                                if (!active.current) return;
                                setSessionError(errorMessage(cause));
                                setLoggingOut(false);
                              });
                            })
                          }
                        >
                          <Power size={16} />
                          {loggingOut ? 'Cerrando…' : 'Cerrar sesión'}
                        </Button>
                      </div>
                      <p className="field-hint">
                        Vuelves a la pantalla del token de acceso. Tus conversaciones, archivos y
                        apps conectadas siguen guardadas en tu espacio.
                      </p>
                    </section>
                    {sessionError && <Notice>{sessionError}</Notice>}
                  </section>
                </div>
              </div>
              {(changes.length > 0 || error) && (
                <footer className="settings-save-bar">
                  <div>
                    {error ? (
                      <p className="settings-save-error" role="alert">
                        {error}
                      </p>
                    ) : (
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => {
                          exitAction.current = null;
                          setReview(true);
                        }}
                      >
                        {changes.length} unsaved {changes.length === 1 ? 'change' : 'changes'}
                      </Button>
                    )}
                  </div>
                  {changes.length > 0 && (
                    <div className="settings-save-actions">
                      <Button variant="ghost" disabled={busy} onClick={() => discardAll(false)}>
                        Discard
                      </Button>
                      <Button disabled={busy} onClick={() => void saveAll(false)}>
                        {saving ? 'Guardando…' : 'Guardar cambios'}
                      </Button>
                    </div>
                  )}
                </footer>
              )}
            </div>
          </>
        )}
      </section>
      <Dialog
        open={open && review}
        onOpenChange={(next) => {
          if (!saving) {
            setReview(next);
            if (!next) exitAction.current = null;
          }
        }}
      >
        <DialogContent
          className="settings-review-dialog"
          onOpenAutoFocus={(event) => {
            event.preventDefault();
            reviewTitle.current?.focus();
          }}
        >
          <DialogTitle ref={reviewTitle} tabIndex={-1}>
            {exitAction.current ? '¿Guardar los cambios?' : 'Cambios sin guardar'}
          </DialogTitle>
          <DialogDescription>
            {exitAction.current
              ? 'Revisa tus cambios antes de salir de Ajustes.'
              : 'Estos cambios no se han guardado.'}
          </DialogDescription>
          <dl className="settings-change-list">
            {changes.map((change, index) => (
              <div key={`${change.label}-${index}`}>
                <dt>{change.label}</dt>
                <dd>
                  <span>{change.before || 'Sin definir'}</span>
                  <ArrowUpRight size={14} aria-hidden="true" />
                  <strong>{change.after || 'Sin definir'}</strong>
                </dd>
              </div>
            ))}
          </dl>
          {error && <Notice>{error}</Notice>}
          <div className="dialog-actions">
            <Button
              variant="ghost"
              disabled={busy}
              onClick={() => {
                setReview(false);
                exitAction.current = null;
              }}
            >
              Seguir editando
            </Button>
            <Button
              variant="secondary"
              disabled={busy}
              onClick={() => discardAll(Boolean(exitAction.current))}
            >
              Discard
            </Button>
            <Button disabled={busy} onClick={() => void saveAll(Boolean(exitAction.current))}>
              {saving ? 'Guardando…' : exitAction.current ? 'Guardar y continuar' : 'Guardar cambios'}
            </Button>
          </div>
        </DialogContent>
      </Dialog>
    </SettingsDraftContext.Provider>
  );
}
