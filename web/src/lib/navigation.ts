import {
  Blocks,
  Bot,
  Briefcase,
  CalendarClock,
  ChartColumn,
  CircleCheck,
  FileSpreadsheet,
  FileText,
  Filter,
  Gauge,
  ListOrdered,
  Megaphone,
  MessageCircle,
  MessageSquareText,
  Route,
  Send,
  Sparkles,
  Users,
  Webhook,
  Workflow,
  type IconComponent,
} from '../components/icons';

/**
 * La navegación: pocas entradas, cada una con pestañas.
 *
 * Antes de esto la barra tenía diecinueve destinos sueltos —uno por lo que se
 * puede pantallas— y todo lo nuevo (agentes, reglas, enrutadores, casos,
 * conocimiento, plantillas, cuentas) llegó como una fila de iconos más. Una
 * barra con trece elementos de la misma altura deja de ser un mapa: pasa a
 * ser una lista de la que hay que acordarse.
 *
 * Ahora cada ÁREA es una entrada y las pantallas que la componen son pestañas
 * dentro de ella. El cansancio estaba en el número de iconos, no en el número
 * de cosas que se pueden hacer: eso no ha cambiado, pero la barra se lee.
 *
 * `path` es la primera pestaña (a dónde se entra) y `secciones` son las demás.
 * Cada sección tiene su propia dirección: la pestaña activa se puede compartir
 * por enlace y el botón de atrás del navegador funciona.
 */
export interface SeccionDeNavegacion {
  path: string;
  label: string;
  icon?: IconComponent;
}

export interface DestinoDeNavegacion {
  path: string;
  label: string;
  /** Atajo de teclado:⌘/Ctrl + letra. */
  key: string;
  icon: IconComponent;
  /** Prefijos con los que la entrada se marca activa (los hubs tienen varias rutas). */
  prefijos?: string[];
  /** Las pestañas del hub. */
  secciones?: SeccionDeNavegacion[];
}

const chat: DestinoDeNavegacion = {
  path: '/',
  label: 'Chat',
  key: '1',
  icon: MessageCircle,
};

const inbox: DestinoDeNavegacion = {
  path: '/inbox',
  label: 'Bandeja',
  key: '2',
  icon: MessageSquareText,
};

const tasks: DestinoDeNavegacion = {
  path: '/tasks',
  label: 'Agenda',
  key: '3',
  icon: CalendarClock,
};

const panel: DestinoDeNavegacion = {
  path: '/panel',
  label: 'Panel',
  key: 'p',
  icon: ChartColumn,
  prefijos: ['/panel'],
  secciones: [
    { path: '/panel', label: 'Resumen', icon: ChartColumn },
    { path: '/panel/ventas', label: 'Reportes de ventas', icon: FileSpreadsheet },
    // `/usage` conserva su dirección de siempre: hay mensajes guardados y
    // enlaces sueltos que la apuntan, y renombrarla rompía los dos.
    { path: '/usage', label: 'Consumo', icon: Gauge },
  ],
};

const crm: DestinoDeNavegacion = {
  path: '/crm/contactos',
  label: 'CRM',
  key: '8',
  icon: Briefcase,
  prefijos: ['/crm'],
  secciones: [
    { path: '/crm/contactos', label: 'Contactos', icon: Users },
    { path: '/crm/empresas', label: 'Empresas', icon: Briefcase },
    { path: '/crm/embudo', label: 'Embudo', icon: Filter },
    { path: '/crm/secuencias', label: 'Seguimiento', icon: ListOrdered },
    { path: '/crm/campanas', label: 'Campañas', icon: Megaphone },
  ],
};

const agentes: DestinoDeNavegacion = {
  path: '/agentes',
  label: 'Agentes',
  key: 'a',
  icon: Bot,
  prefijos: ['/agentes'],
  secciones: [
    { path: '/agentes', label: 'Agentes', icon: Bot },
    { path: '/agentes/conocimiento', label: 'Conocimiento', icon: FileText },
    { path: '/agentes/reglas', label: 'Reglas', icon: Workflow },
    { path: '/agentes/enrutadores', label: 'Enrutadores', icon: Route },
    { path: '/agentes/casos', label: 'Casos', icon: CircleCheck },
  ],
};

const canales: DestinoDeNavegacion = {
  path: '/channels',
  label: 'Canales',
  key: '4',
  icon: Send,
  prefijos: ['/channels'],
  secciones: [
    { path: '/channels', label: 'Conexiones', icon: Send },
    { path: '/channels/cuentas', label: 'Cuentas', icon: Users },
    { path: '/channels/plantillas', label: 'Plantillas', icon: MessageSquareText },
  ],
};

const apps: DestinoDeNavegacion = {
  path: '/apps',
  label: 'Apps',
  key: '5',
  icon: Blocks,
};

const skills: DestinoDeNavegacion = {
  path: '/skills',
  label: 'Habilidades',
  key: '6',
  icon: Sparkles,
};

const webhooks: DestinoDeNavegacion = {
  path: '/webhooks',
  label: 'Webhooks',
  key: 'h',
  icon: Webhook,
};

export const sidebarGroups: { label: string; items: DestinoDeNavegacion[] }[] = [
  { label: 'Atender', items: [chat, inbox, tasks] },
  { label: 'Vender', items: [panel, crm] },
  { label: 'Automatizar', items: [agentes] },
  { label: 'Conectar', items: [canales, apps, skills, webhooks] },
];

export const sidebarItems: DestinoDeNavegacion[] = [
  chat,
  inbox,
  tasks,
  panel,
  crm,
  agentes,
  canales,
  apps,
  skills,
  webhooks,
];

/**
 * Las direcciones de las pestañas de cada hub, en el orden en que se ven.
 *
 * Las usan la barra (para saber cuál está activa) y las páginas (para
 * dibujar su propia barra de pestañas sin volver a escribir la lista).
 */
export const seccionesPorDestino = new Map<string, SeccionDeNavegacion[]>(
  sidebarItems
    .filter((destino) => destino.secciones?.length)
    .map((destino) => [destino.path, destino.secciones!]),
);

/**
 * Títulos de pantalla.
 *
 * El título ya no sale del destino de la barra: una entrada de la barra es un
 * área, y el área tiene cinco pestañas que son cinco pantallas distintas. El
 * título es de la PESTAÑA, y por eso vive aquí y no en `page-title.tsx`.
 */
export const titulosDePantalla: Record<string, string> = {
  '/panel': 'Resumen del negocio',
  '/panel/ventas': 'Reportes de ventas',
  '/usage': 'Consumo',
  '/crm/contactos': 'Contactos',
  '/crm/empresas': 'Empresas',
  '/crm/embudo': 'Embudo',
  '/crm/secuencias': 'Seguimiento',
  '/crm/campanas': 'Campañas',
  '/ventas': 'Embudo',
  '/agentes': 'Agentes',
  '/agentes/conocimiento': 'Conocimiento',
  '/agentes/reglas': 'Reglas',
  '/agentes/enrutadores': 'Enrutadores',
  '/agentes/casos': 'Casos',
  '/channels': 'Conexiones',
  '/channels/cuentas': 'Cuentas',
  '/channels/plantillas': 'Plantillas de WhatsApp',
  '/inbox': 'Bandeja',
  '/tasks': 'Agenda',
  '/apps': 'Apps',
  '/skills': 'Habilidades',
  '/webhooks': 'Webhooks',
  '/contactos': 'Contacto',
};

/**
 * Las direcciones viejas, y a dónde van.
 *
 * Cada pantalla que se movió dentro de un área deja esta dirección detrás.
 * No es una cortesía: hay enlaces guardados en chats, en documentación
 * escrita a mano y en el `README` de la gente. Quien tiene la dirección
 * escrita llega a la pantalla; quien no, ni nota que existió.
 */
export const rutasViejas: Record<string, string> = {
  '/plantillas': '/channels/plantillas',
  '/cuentas': '/channels/cuentas',
  '/casos': '/agentes/casos',
  '/conocimiento': '/agentes/conocimiento',
  '/automatizaciones': '/agentes/reglas',
  '/enrutadores': '/agentes/enrutadores',
  '/analitica': '/panel/ventas',
  '/campanas': '/crm/campanas',
  '/secuencias': '/crm/secuencias',
  '/crm': '/crm/contactos',
  '/ventas': '/crm/embudo',
  '/ventas/reportes': '/panel/ventas',
  '/ventas/campanias': '/crm/campanas',
  '/ventas/secuencias': '/crm/secuencias',
};

/**
 * Todas las direcciones que dibujan una pantalla.
 *
 * Antes esta lista era una copia de la barra y se quedó corta: las pantallas
 * nuevas no estaban, y por eso `/plantillas` pintaba la pantalla de plantillas
 * Y ADEMÁS el «esta página no existe» encima. La lista sale ahora de los
 * propios destinos, así que añadir una pantalla nueva es añadirla a la lista.
 */
const rutasDePantalla: string[] = [
  ...sidebarItems.map((destino) => destino.path),
  ...sidebarItems.flatMap((destino) => (destino.secciones ?? []).map((seccion) => seccion.path)),
  ...Object.keys(rutasViejas),
  '/crm',
  '/inbox',
  '/tasks',
  '/apps',
  '/channels',
  '/skills',
  '/usage',
  '/webhooks',
  '/contactos',
];

export function esRutaDeNavegacion(path: string) {
  return rutasDePantalla.includes(path) || path.startsWith('/inbox/') || path.startsWith('/contactos/');
}

/**
 * Si un destino de la barra está activo en esta ruta.
 *
 * Un hub está activo en CUALQUIERA de sus pestañas, y también en las
 * direcciones viejas que llevan a una de ellas (la redirección es un
 * `replaceState`, hay un instante en que la barra puede pintar la vieja).
 */
export function destinoActivo(path: string, destino: DestinoDeNavegacion): boolean {
  if (path === destino.path) return true;
  if (destino.prefijos?.some((prefijo) => path === prefijo || path.startsWith(`${prefijo}/`)))
    return true;
  return destino.secciones?.some((seccion) => seccion.path === path) ?? false;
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
          ...(state as Record<string, unknown>),
          rosNavigationIndex:
            typeof (state as { rosNavigationIndex?: unknown })?.rosNavigationIndex === 'number'
              ? (state as { rosNavigationIndex: number }).rosNavigationIndex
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
    if (observers.listeners.size) observers.stop();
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
  event: Pick<MouseEvent, 'metaKey' | 'ctrlKey'>,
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

// Navegación anterior, solo para el rollback de CRM_SUITE. Mantiene Ventas
// visible y conserva sus atajos mientras la bandeja nueva no esté publicada.
const chatClasico: DestinoDeNavegacion = { path: '/', label: 'Chat', key: '1', icon: MessageCircle };
const tasksClasico: DestinoDeNavegacion = {
  path: '/tasks',
  label: 'Agenda',
  key: '3',
  icon: CalendarClock,
};
const appsClasico: DestinoDeNavegacion = { path: '/apps', label: 'Apps', key: '5', icon: Blocks };
const channelsClasico: DestinoDeNavegacion = {
  path: '/channels',
  label: 'Canales',
  key: '4',
  icon: Send,
};
const usageClasico: DestinoDeNavegacion = { path: '/usage', label: 'Uso', key: '7', icon: Gauge };
const ventasClasico: DestinoDeNavegacion = {
  path: '/ventas',
  label: 'Ventas',
  key: '8',
  icon: ChartColumn,
};
const skillsClasico: DestinoDeNavegacion = {
  path: '/skills',
  label: 'Habilidades',
  key: '6',
  icon: Sparkles,
};

export const sidebarGroupsClasicos: { label: string; items: DestinoDeNavegacion[] }[] = [
  {
    label: '',
    items: [
      chatClasico,
      tasksClasico,
      appsClasico,
      channelsClasico,
      usageClasico,
      ventasClasico,
      skillsClasico,
    ],
  },
];
export const sidebarItemsClasicos: DestinoDeNavegacion[] = [
  chatClasico,
  tasksClasico,
  appsClasico,
  channelsClasico,
  usageClasico,
  ventasClasico,
  skillsClasico,
];
