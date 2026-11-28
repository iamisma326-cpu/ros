import { type Ref, useEffect, useRef, useState, useSyncExternalStore } from 'react';
import { LayoutGrid, Moon, Search, Settings, Sun } from './icons';
import { BrandMark } from './brand';
import { Tooltip } from './tooltip';
import { desktopSettingsAvailable } from '../lib/desktop';
import type { AccountControls } from './account-menu';
import { currentTheme, setTheme, subscribeTheme } from '../lib/theme';
import {
  isEditingTarget,
  navigationShortcut,
  destinoActivo,
  shortcutLabel,
  sidebarGroups,
  sidebarGroupsClasicos,
  sidebarItems,
  sidebarItemsClasicos,
} from '../lib/navigation';

export function Sidebar({
  path,
  unreadCount = 0,
  unreadPending = false,
  inboxUnread = 0,
  presence,
  onToggle,
  onNavigate,
  onBuscar,
  account,
  actionsRef,
  crmSuite = true,
}: {
  path: string;
  unreadCount?: number;
  unreadPending?: boolean;
  inboxUnread?: number;
  presence?: 'working' | 'waiting';
  onToggle(): void;
  onNavigate(path: string): void;
  onBuscar?(): void;
  account?: AccountControls;
  actionsRef?: Ref<HTMLDivElement>;
  crmSuite?: boolean;
}) {
  const [hints, setHints] = useState(false);
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false);
  const grupos = crmSuite ? sidebarGroups : sidebarGroupsClasicos;
  const secciones = crmSuite ? sidebarItems : sidebarItemsClasicos;
  const unreadLabel =
    unreadCount > 99
      ? 'Más de 99 mensajes sin leer'
      : unreadPending
        ? unreadCount
          ? `${unreadCount} o más mensajes sin leer`
          : 'Comprobando mensajes sin leer'
        : `${unreadCount} ${unreadCount === 1 ? 'mensaje sin leer' : 'mensajes sin leer'}`;
  const chatLabel = [
    'Chat',
    unreadCount || unreadPending ? unreadLabel : null,
    presence === 'waiting' ? 'esperando por ti' : presence === 'working' ? 'Rous ✨ está trabajando' : null,
  ]
    .filter(Boolean)
    .join(', ');
  const unreadBadge =
    unreadCount || unreadPending ? (
      <span className="chat-unread-badge" aria-hidden="true">
        {unreadCount > 99
          ? '99+'
          : unreadPending
            ? unreadCount
              ? `${unreadCount}+`
              : '…'
            : unreadCount}
      </span>
    ) : null;
  const statusDot = presence ? (
    <span className="chat-status-dot" data-state={presence} aria-hidden="true" />
  ) : null;
  const inboxBadge = inboxUnread ? (
    <span className="chat-unread-badge inbox-unread-badge" aria-hidden="true">
      {inboxUnread > 99 ? '99+' : inboxUnread}
    </span>
  ) : null;
  const inboxLabel = `Bandeja, ${inboxUnread} ${inboxUnread === 1 ? 'conversación sin leer' : 'conversaciones sin leer'}`;
  const labelFor = (itemPath: string, label: string) =>
    itemPath === '/' ? chatLabel : itemPath === '/inbox' && inboxUnread ? inboxLabel : label;
  const mobileTrigger = useRef<HTMLButtonElement>(null);
  const mobileSheet = useRef<HTMLDialogElement>(null);
  const theme = useSyncExternalStore(subscribeTheme, currentTheme, () => 'light');
  const ThemeIcon = theme === 'dark' ? Sun : Moon;
  const themeLabel = theme === 'dark' ? 'Cambiar a tema claro' : 'Cambiar a tema oscuro';
  const toggleTheme = () => setTheme(theme === 'dark' ? 'light' : 'dark');
  const mac = /Mac|iPhone|iPad/.test(navigator.platform);
  const desktop = desktopSettingsAvailable();
  const navigate = useRef(onNavigate);
  navigate.current = onNavigate;
  const toggles = useRef({ onToggle, account });
  toggles.current = { onToggle, account };
  const closeMobileMenu = () => {
    setMobileMenuOpen(false);
    (window.innerWidth <= 640
      ? mobileTrigger.current
      : document.getElementById('workspace')
    )?.focus();
  };
  useEffect(() => {
    const sheet = mobileSheet.current;
    if (!sheet) return;
    if (mobileMenuOpen && !sheet.open) {
      sheet.showModal();
      sheet.querySelector<HTMLElement>('.mobile-sheet-body')?.focus();
    }
    if (!mobileMenuOpen && sheet.open) sheet.close();
  }, [mobileMenuOpen]);
  useEffect(() => {
    setMobileMenuOpen(false);
  }, [path]);
  useEffect(() => {
    const resize = () => {
      if (window.innerWidth > 640) setMobileMenuOpen(false);
    };
    window.addEventListener('resize', resize);
    return () => window.removeEventListener('resize', resize);
  }, []);
  useEffect(() => {
    if (!desktop) return;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let focusFrame: number | undefined;
    const clear = () => {
      clearTimeout(timer);
      timer = undefined;
      setHints(false);
    };
    const hintsBlocked = () =>
      document.hidden ||
      window.innerWidth <= 640 ||
      isEditingTarget(document.activeElement) ||
      Boolean(
        document.querySelector(
          '[role="dialog"], [role="alertdialog"], dialog[open], [role="menu"], [role="listbox"]',
        ),
      );
    const down = (event: KeyboardEvent) => {
      const eventPath = event.composedPath();
      const action = navigationShortcut(event, mac, crmSuite);
      const composerNavigation =
        action?.type === 'navigate' &&
        event.target instanceof Element &&
        event.target.closest('.composer .composer-editor[contenteditable="true"]') ===
          document.activeElement;
      if (
        event.defaultPrevented ||
        event.isComposing ||
        ((eventPath.some(isEditingTarget) || isEditingTarget(document.activeElement)) &&
          !composerNavigation) ||
        eventPath.some(
          (target) => target instanceof Element && Boolean(target.closest('[role="dialog"]')),
        )
      ) {
        clear();
        return;
      }
      if (
        event.key === (mac ? 'Meta' : 'Control') &&
        !event.altKey &&
        !event.shiftKey &&
        !(mac ? event.ctrlKey : event.metaKey)
      ) {
        if (!event.repeat && !timer)
          timer = setTimeout(() => {
            if (!hintsBlocked()) setHints(true);
          }, 650);
        return;
      }
      clear();
      if (!action) return;
      event.preventDefault();
      event.stopPropagation();
      if (action.type === 'sidebar') {
        if (window.innerWidth <= 640) setMobileMenuOpen((open) => !open);
        else toggles.current.onToggle();
        return;
      }
      navigate.current(action.path);
      if (focusFrame !== undefined) window.cancelAnimationFrame(focusFrame);
      focusFrame = window.requestAnimationFrame(() => {
        focusFrame = undefined;
        const target =
          action.path === '/'
            ? document.querySelector<HTMLElement>('.composer-editor[contenteditable="true"]')
            : document.getElementById('workspace');
        target?.focus();
      });
    };
    const up = (event: KeyboardEvent) => {
      if (!(mac ? event.metaKey : event.ctrlKey)) clear();
    };
    const focus = () => {
      if (hintsBlocked()) clear();
    };
    window.addEventListener('keydown', down);
    window.addEventListener('keyup', up);
    window.addEventListener('blur', clear);
    window.addEventListener('pointerdown', clear, true);
    window.addEventListener('resize', clear);
    document.addEventListener('focusin', focus);
    document.addEventListener('scroll', clear, true);
    document.addEventListener('visibilitychange', clear);
    return () => {
      clearTimeout(timer);
      if (focusFrame !== undefined) window.cancelAnimationFrame(focusFrame);
      window.removeEventListener('keydown', down);
      window.removeEventListener('keyup', up);
      window.removeEventListener('blur', clear);
      window.removeEventListener('pointerdown', clear, true);
      window.removeEventListener('resize', clear);
      document.removeEventListener('focusin', focus);
      document.removeEventListener('scroll', clear, true);
      document.removeEventListener('visibilitychange', clear);
    };
  }, [mac, desktop]);
  return (
    <aside className="sidebar" aria-label="Barra lateral">
      <div className="sidebar-header">
        <a
          href="/"
          className="brand"
          aria-label="Rous ✨"
          onClick={(event) => {
            if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
            event.preventDefault();
            onNavigate('/');
          }}
        >
          <BrandMark />
          <span>Rous ✨</span>
        </a>
        {onBuscar && (
          <Tooltip content="Buscar en Rous" side="right" forceOpen={hints}>
            <button
              type="button"
              className="sidebar-buscar"
              aria-label="Buscar en Rous"
              aria-keyshortcuts={desktop ? `${mac ? 'Meta' : 'Control'}+K` : undefined}
              onClick={onBuscar}
            >
              <Search size={17} aria-hidden="true" />
              <span className="nav-label">Buscar</span>
            </button>
          </Tooltip>
        )}
      </div>
      <nav
        className="main-nav"
        aria-label="Navegación principal"
        id="sidebar-navigation"
        onKeyDown={(event) => {
          if (event.metaKey || event.ctrlKey || event.altKey || event.shiftKey) return;
          const links = Array.from(event.currentTarget.querySelectorAll('a'));
          const index = links.indexOf(document.activeElement as HTMLAnchorElement);
          const next =
            event.key === 'Home'
              ? 0
              : event.key === 'End'
                ? links.length - 1
                : event.key === 'ArrowDown' || event.key === 'ArrowRight'
                  ? (index + 1) % links.length
                  : event.key === 'ArrowUp' || event.key === 'ArrowLeft'
                    ? (index - 1 + links.length) % links.length
                    : -1;
          if (next < 0) return;
          event.preventDefault();
          links[next]?.focus();
        }}
      >
        {grupos.map((group) => (
          <div className="nav-group" key={group.label || 'principal'}>
            {group.label && <p className="nav-group-label">{group.label}</p>}
            <ul>
              {group.items.map((item) => {
                const Icon = item.icon;
                const label = desktop ? shortcutLabel(item.key, mac) : undefined;
                const active = destinoActivo(path, item);
                return (
                  <li key={item.path}>
                    <Tooltip
                      content={labelFor(item.path, item.label)}
                      shortcut={label}
                      side="right"
                      forceOpen={hints}
                    >
                      <a
                        href={item.path}
                        aria-label={labelFor(item.path, item.label)}
                        aria-current={active ? 'page' : undefined}
                        aria-keyshortcuts={
                          desktop ? `${mac ? 'Meta' : 'Control'}+${item.key}` : undefined
                        }
                        className={`nav-link ${active ? 'nav-link-active' : ''}`}
                        onClick={(event) => {
                          if (
                            event.metaKey ||
                            event.ctrlKey ||
                            event.shiftKey ||
                            event.altKey ||
                            event.button !== 0
                          )
                            return;
                          event.preventDefault();
                          onNavigate(item.path);
                        }}
                      >
                        <span className="nav-icon">
                          <Icon size={20} solid={active} aria-hidden="true" />
                          {item.path === '/' && unreadBadge}
                          {item.path === '/' && statusDot}
                          {item.path === '/inbox' && inboxBadge}
                        </span>
                        <span className="nav-label">{item.label}</span>
                      </a>
                    </Tooltip>
                  </li>
                );
              })}
            </ul>
          </div>
        ))}
      </nav>
      <div className="mobile-top-bar">
        <a
          href="/"
          className="mobile-chat-link"
          aria-label={chatLabel}
          aria-current={path === '/' ? 'page' : undefined}
          onClick={(event) => {
            if (
              event.metaKey ||
              event.ctrlKey ||
              event.shiftKey ||
              event.altKey ||
              event.button !== 0
            )
              return;
            event.preventDefault();
            setMobileMenuOpen(false);
            onNavigate('/');
          }}
        >
          <span className="nav-icon">
            <BrandMark />
            {unreadBadge}
            {statusDot}
          </span>
        </a>
        <div className="mobile-toolbar-actions" ref={actionsRef} />
        <button
          type="button"
          ref={mobileTrigger}
          className="mobile-menu-trigger"
          aria-label="Menú de navegación"
          aria-haspopup="dialog"
          aria-expanded={mobileMenuOpen}
          onClick={() => setMobileMenuOpen(true)}
        >
          <LayoutGrid size={24} aria-hidden="true" />
        </button>
        <dialog
          ref={mobileSheet}
          className="mobile-sheet"
          aria-label="Menú de navegación"
          onClose={closeMobileMenu}
          onClick={(event) => {
            if (event.target === event.currentTarget) closeMobileMenu();
          }}
        >
          <div className="mobile-sheet-body" tabIndex={-1}>
            <nav className="mobile-sections" aria-label="Secciones">
              {secciones.map((item) => {
                const Icon = item.icon;
                const active = destinoActivo(path, item);
                return (
                  <a
                    key={item.path}
                    href={item.path}
                    className={`mobile-section ${active ? 'mobile-section-active' : ''}`}
                    aria-label={labelFor(item.path, item.label)}
                    aria-current={active ? 'page' : undefined}
                    onClick={(event) => {
                      if (
                        event.metaKey ||
                        event.ctrlKey ||
                        event.shiftKey ||
                        event.altKey ||
                        event.button !== 0
                      )
                        return;
                      event.preventDefault();
                      closeMobileMenu();
                      onNavigate(item.path);
                    }}
                  >
                    <span className="nav-icon">
                      <Icon size={20} solid={active} aria-hidden="true" />
                    </span>
                    <span>{item.label}</span>
                    {item.path === '/' && unreadBadge}
                    {item.path === '/inbox' && inboxBadge}
                  </a>
                );
              })}
            </nav>
            {account && (
              <div className="mobile-sheet-actions">
                {onBuscar && (
                  <button
                    type="button"
                    onClick={() => {
                      closeMobileMenu();
                      queueMicrotask(() => onBuscar());
                    }}
                  >
                    <Search size={20} aria-hidden="true" />
                    <span>Buscar</span>
                  </button>
                )}
                <button
                  type="button"
                  onClick={() => {
                    closeMobileMenu();
                    queueMicrotask(() =>
                      account.onSettings('General', mobileTrigger.current ?? undefined),
                    );
                  }}
                >
                  <Settings size={20} aria-hidden="true" />
                  <span>Ajustes</span>
                </button>
              </div>
            )}
          </div>
        </dialog>
      </div>
      <div className="sidebar-bottom">
        {!account && (
          <Tooltip content={themeLabel} side="right">
            <button
              type="button"
              className="nav-link theme-toggle"
              aria-label={themeLabel}
              onClick={toggleTheme}
            >
              <ThemeIcon size={20} aria-hidden="true" />
              <span className="nav-label">{theme === 'dark' ? 'Tema claro' : 'Tema oscuro'}</span>
            </button>
          </Tooltip>
        )}
        {account && (
          <Tooltip
            content="Ajustes"
            shortcut={desktop ? shortcutLabel(',', mac) : undefined}
            side="right"
            forceOpen={hints}
          >
            <button
              type="button"
              className={`nav-link ${path.startsWith('/settings') ? 'nav-link-active' : ''}`}
              aria-label="Ajustes"
              aria-current={path.startsWith('/settings') ? 'page' : undefined}
              aria-keyshortcuts={desktop ? `${mac ? 'Meta' : 'Control'}+,` : undefined}
              onClick={(event) => account.onSettings('General', event.currentTarget)}
            >
              <Settings size={20} solid={path.startsWith('/settings')} aria-hidden="true" />
              <span className="nav-label">Ajustes</span>
            </button>
          </Tooltip>
        )}
      </div>
    </aside>
  );
}
