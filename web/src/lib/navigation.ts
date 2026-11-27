import {
  Blocks,
  Bot,
  Briefcase,
  CalendarClock,
  ChartColumn,
  Gauge,
  Megaphone,
  MessageCircle,
  CircleCheck,
  FileText,
  Webhook,
  MessageSquareText,
  Route,
  Send,
  Sparkles,
  Users,
  Workflow,
} from '../components/icons';

const chat = { path: '/', label: 'Chat', key: '1', icon: MessageCircle } as const;
const inbox = { path: '/inbox', label: 'Bandeja', key: '2', icon: MessageSquareText } as const;
const tasks = { path: '/tasks', label: 'Agenda', key: '3', icon: CalendarClock } as const;
const channels = { path: '/channels', label: 'Canales', key: '4', icon: Send } as const;
const apps = { path: '/apps', label: 'Apps', key: '5', icon: Blocks } as const;
const skills = { path: '/skills', label: 'Habilidades', key: '6', icon: Sparkles } as const;
const usage = { path: '/usage', label: 'Uso', key: '7', icon: Gauge } as const;
const crm = { path: '/crm', label: 'CRM', key: '8', icon: Briefcase } as const;
const campanas = { path: '/campanas', label: 'Campañas', key: '9', icon: Megaphone } as const;
const analitica = { path: '/analitica', label: 'Analítica', key: '0', icon: ChartColumn } as const;
const ventas = { path: '/ventas', label: 'Ventas', key: '8', icon: ChartColumn } as const;
const agentes = { path: '/agentes', label: 'Agentes IA', key: 'a', icon: Bot } as const;
const enrutadores = { path: '/enrutadores', label: 'Enrutadores', key: 'e', icon: Route } as const;
const casos = { path: '/casos', label: 'Casos', key: 'c', icon: CircleCheck } as const;
const conocimiento = { path: '/conocimiento', label: 'Conocimiento', key: 'k', icon: FileText } as const;
const cuentas = { path: '/cuentas', label: 'Cuentas', key: 'y', icon: Users } as const;
const automatizaciones = {
  path: '/automatizaciones',
  label: 'Automatizaciones',
  key: 'u',
  icon: Workflow,
} as const;
const webhooks = { path: '/webhooks', label: 'Webhooks', key: 'h', icon: Webhook } as const;
const panel = { path: '/panel', label: 'Panel', key: 'p', icon: ChartColumn } as const;
const plantillas = { path: '/plantillas', label: 'Plantillas WA', key: 'w', icon: MessageSquareText } as const;

export const sidebarGroups = [
  { label: 'Atender', items: [panel, chat, inbox, plantillas, tasks] },
  { label: 'Vender', items: [crm, campanas, analitica] },
  { label: 'Automatizar', items: [agentes, enrutadores, automatizaciones, casos, conocimiento] },
  { label: 'Configurar', items: [channels, cuentas, apps, skills, webhooks, usage] },
] as const;

export const sidebarItems = [
  panel,
  chat,
  inbox,
  tasks,
  crm,
  campanas,
  analitica,
  agentes,
  enrutadores,
  casos,
  conocimiento,
  automatizaciones,
  plantillas,
  webhooks,
  cuentas,
  channels,
  apps,
  skills,
  usage,
] as const;

// Navegación anterior, solo para el rollback de CRM_SUITE. Mantiene Ventas
// visible y conserva sus atajos mientras la bandeja nueva no esté publicada.
export const sidebarGroupsClasicos = [{ label: '', items: [chat, tasks, apps, channels, usage, ventas, skills] }] as const;
export const sidebarItemsClasicos = [chat, tasks, apps, channels, usage, ventas, skills] as const;
export const sidebarItemsTodos = [
  chat,
  inbox,
  tasks,
  crm,
  campanas,
  analitica,
  channels,
  apps,
  skills,
  usage,
  ventas,
] as const;

// Rutas que existen aunque no tengan su propio botón en la barra: las
// secciones del CRM y las pantallas viejas de ventas.
const rutasSecundarias = [
  '/crm',
  '/crm/contactos',
  '/crm/empresas',
  '/crm/embudo',
  '/analitica',
  '/campanas',
  '/secuencias',
];

export function esRutaDeNavegacion(path: string) {
  return sidebarItemsTodos.some((item) => item.path === path) || rutasSecundarias.includes(path);
}

export function navigationActive(path: string, itemPath: string) {
  return path === itemPath || (itemPath !== '/' && path.startsWith(itemPath + '/'));
}

type NavigationGuard = (path: string, proceed: () => void) => boolean;
let navigationGuard: NavigationGuard | null = null;
let committedNavigation = false;
const historyObservers = new WeakMap<History, { listeners: Set<() => void>; stop(): void }>();

export function guardNavigation(guard: NavigationGuard) {
  navigationGuard = guard;
  return () => {
    if (navigationGuard === guard) navigationGuard = null;
  };
}

function navigationIndex() {
  return typeof window.history.state?.rosNavigationIndex === 'number'
    ? (window.history.state.rosNavigationIndex as number)
    : 0;
}

function observeHistory(listener: () => void) {
  const history = window.history;
  let observers = historyObservers.get(history);
  if (!observers) {
    const listeners = new Set<() => void>();
    const pushState = history.pushState;
    const replaceState = history.replaceState;
    const push: History['pushState'] = (state, unused, url) => {
      pushState.call(history, { ...state, rosNavigationIndex: navigationIndex() + 1 }, unused, url);
      for (const observer of listeners) observer();
    };
    const replace: History['replaceState'] = (state, unused, url) => {
      replaceState.call(
        history,
        {
          ...state,
          rosNavigationIndex:
            typeof state?.rosNavigationIndex === 'number'
              ? state.rosNavigationIndex
              : navigationIndex(),
        },
        unused,
        url,
      );
      for (const observer of listeners) observer();
    };
    history.pushState = push;
    history.replaceState = replace;
    observers = {
      listeners,
      stop() {
        if (history.pushState === push) history.pushState = pushState;
        if (history.replaceState === replace) history.replaceState = replaceState;
        historyObservers.delete(history);
      },
    };
    historyObservers.set(history, observers);
  }
  observers.listeners.add(listener);
  return () => {
    if (!observers.listeners.delete(listener)) return;
    if (!observers.listeners.size) observers.stop();
  };
}

export function replaceNavigation(path: string) {
  window.history.replaceState(
    { ...window.history.state, rosNavigationIndex: navigationIndex() },
    '',
    path,
  );
  committedNavigation = true;
  window.dispatchEvent(new PopStateEvent('popstate'));
  committedNavigation = false;
}

export function subscribeNavigation(listener: () => void) {
  let index = navigationIndex();
  let restoring = false;
  let accepted = false;
  let current = window.location.pathname + window.location.search + window.location.hash;
  window.history.replaceState({ ...window.history.state, rosNavigationIndex: index }, '');
  const stopObserving = observeHistory(() => {
    index = navigationIndex();
    current = window.location.pathname + window.location.search + window.location.hash;
  });
  const update = () => {
    const next = window.location.pathname + window.location.search + window.location.hash;
    const nextIndex = navigationIndex();
    if (restoring) {
      restoring = false;
      return;
    }
    if (!accepted && !committedNavigation && next !== current && navigationGuard) {
      const distance = nextIndex - index;
      const proceed = () => {
        accepted = true;
        if (distance) window.history.go(distance);
        else replaceNavigation(next);
      };
      if (!navigationGuard(next, proceed)) {
        if (distance) {
          restoring = true;
          window.history.go(-distance);
        } else {
          window.history.replaceState(
            { ...window.history.state, rosNavigationIndex: index },
            '',
            current,
          );
        }
        return;
      }
    }
    accepted = false;
    index = nextIndex;
    current = next;
    listener();
  };
  window.addEventListener('popstate', update);
  return () => {
    window.removeEventListener('popstate', update);
    stopObserving();
  };
}

export function navigate(path: string) {
  if (window.location.pathname + window.location.search + window.location.hash === path) return;
  const proceed = () => {
    window.history.pushState({ rosNavigationIndex: navigationIndex() + 1 }, '', path);
    committedNavigation = true;
    window.dispatchEvent(new PopStateEvent('popstate'));
    committedNavigation = false;
  };
  if (!navigationGuard || navigationGuard(path, proceed)) proceed();
}

export function isEditingTarget(target: EventTarget | null): boolean {
  return (
    target instanceof Element &&
    (Boolean(
      target.closest(
        'input, textarea, select, [contenteditable]:not([contenteditable="false"]), [role="textbox"], [role="searchbox"], [role="combobox"]',
      ),
    ) ||
      isEditingTarget(target.shadowRoot?.activeElement ?? null))
  );
}

export function isPrimaryModifier(
  event: Pick<KeyboardEvent, 'metaKey' | 'ctrlKey'>,
  mac = /Mac|iPhone|iPad/.test(navigator.platform),
) {
  return mac ? event.metaKey && !event.ctrlKey : event.ctrlKey && !event.metaKey;
}

export function navigationShortcut(
  event: Pick<
    KeyboardEvent,
    'metaKey' | 'ctrlKey' | 'shiftKey' | 'altKey' | 'key' | 'repeat' | 'isComposing'
  >,
  mac = /Mac|iPhone|iPad/.test(navigator.platform),
  crmSuite = true,
) {
  if (
    !isPrimaryModifier(event, mac) ||
    event.shiftKey ||
    event.altKey ||
    event.repeat ||
    event.isComposing
  )
    return null;
  const key = event.key.toLowerCase();
  if (key === 'b') return { type: 'sidebar' } as const;
  const item = (crmSuite ? sidebarItems : sidebarItemsClasicos).find((entry) => entry.key === key);
  return item ? ({ type: 'navigate', path: item.path } as const) : null;
}

export function shortcutLabel(key: string, mac = /Mac|iPhone|iPad/.test(navigator.platform)) {
  return `${mac ? '⌘' : 'Ctrl+'}${key.toUpperCase()}`;
}

export function returnToChat(
  event?: Pick<
    MouseEvent,
    'button' | 'metaKey' | 'ctrlKey' | 'shiftKey' | 'altKey' | 'preventDefault'
  >,
) {
  if (event && (event.button || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey))
    return;
  let canClose = false;
  try {
    if (
      window.opener &&
      !window.opener.closed &&
      window.opener.location.origin === window.location.origin
    ) {
      window.opener.focus();
      canClose = true;
    }
  } catch {}
  if (!canClose) {
    if (!event) window.location.replace('/');
    return;
  }
  event?.preventDefault();
  try {
    window.close();
  } catch {}
  window.setTimeout(() => {
    if (!window.closed) window.location.replace('/');
  }, 0);
}
