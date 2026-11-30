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
  /** Atajo de teclado: ⌘/Ctrl + letra. */
  key: string;
  icon: IconComponent;
  /** Una línea que explica el apartado, para quien no lo conoce. */
  descripcion?: string;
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
  descripcion: 'Pregúntale a Rous',
};

/**
 * La bandeja: las conversaciones de WhatsApp.
 *
 * Es su propio apartado y lleva su propia pantalla completa, sin pestañas
 * arriba: es la pantalla que se abre cien veces al día y cualquier cosa que
 * se le ponga encima la estorba. También es la que tiene el contador de
 * mensajes sin leer, y ese contador tiene que estar en un solo sitio.
 */
const bandeja: DestinoDeNavegacion = {
  path: '/inbox',
  label: 'Bandeja',
  key: '2',
  icon: MessageSquareText,
  descripcion: 'Las conversaciones de WhatsApp',
};

/**
 * Clientes: los datos de la gente con la que hablas.
 *
 * Una entrada con cinco pestañas, no cinco iconos: las personas y las
 * empresas con las que trabajas, en qué punto está cada venta, el
 * seguimiento y las campañas. Las plantillas de WhatsApp dejaron de ser
 * pestaña: se usan desde la Bandeja al enviar, y la pantalla sigue
 * alcanzable por enlace directo (por eso su ruta sigue aquí).
 */
const clientes: DestinoDeNavegacion = {
  path: '/crm/contactos',
  label: 'Clientes',
  key: 'c',
  icon: Users,
  descripcion: 'Contactos, empresas y ventas',
  prefijos: ['/crm', '/channels/plantillas'],
  secciones: [
    { path: '/crm/contactos', label: 'Contactos', icon: Users },
    { path: '/crm/empresas', label: 'Empresas', icon: Briefcase },
    { path: '/crm/embudo', label: 'Embudo', icon: Filter },
    { path: '/crm/secuencias', label: 'Seguimiento', icon: ListOrdered },
    { path: '/crm/campanas', label: 'Campañas', icon: Megaphone },
  ],
};

/**
 * El agente: cómo trabaja por ti.
 *
 * Lo que sabe, qué reglas obeyece, a quién responde y lo que se quedó a
 * medias. Es configuración: se toca una vez y se olvida. Por eso es un
 * apartado y no cuatro entradas sueltas en la barra.
 */
const agente: DestinoDeNavegacion = {
  path: '/agentes',
  label: 'El agente',
  key: 'a',
  icon: Bot,
  descripcion: 'Cómo trabaja por ti',
  prefijos: ['/agentes'],
  secciones: [
    { path: '/agentes', label: 'El agente', icon: Bot },
    { path: '/agentes/conocimiento', label: 'Lo que sabe', icon: FileText },
    { path: '/agentes/reglas', label: 'Reglas', icon: Workflow },
    { path: '/agentes/enrutadores', label: 'A quién responde', icon: Route },
    { path: '/agentes/casos', label: 'Pendientes', icon: CircleCheck },
  ],
};

const panel: DestinoDeNavegacion = {
  path: '/panel',
  label: 'Panel',
  key: 'p',
  icon: ChartColumn,
  descripcion: 'Los números',
  prefijos: ['/panel'],
  secciones: [
    { path: '/panel', label: 'Resumen', icon: ChartColumn },
    { path: '/panel/ventas', label: 'Ventas', icon: FileSpreadsheet },
    // «Gasto» ya no es una pestaña del Panel: el Resumen ya enseña lo que
    // costó. La pantalla sigue existiendo en `/usage` (la necesitan el aviso
    // del límite mensual y el registro de lo que respondió Rous), pero ya no
    // se ofrece como un apartado más.
  ],
};

/**
 * Canales: por dónde te escriben los clientes.
 *
 * Es una entrada de la barra (no una pantalla escondida en Ajustes) porque
 * es la primera pregunta que hace cualquiera: «¿ya está conectado mi
 * WhatsApp?». Aquí se conecta Telegram o WhatsApp con un código QR.
 */
const canales: DestinoDeNavegacion = {
  path: '/channels',
  label: 'Canales',
  key: '4',
  icon: Send,
  descripcion: 'Conectar WhatsApp o Telegram',
};

/**
 * Apps: las herramientas de fuera que el agente puede usar
 * (Google, Notion, Linear y las tuyas).
 */
const apps: DestinoDeNavegacion = {
  path: '/apps',
  label: 'Apps',
  key: '5',
  icon: Blocks,
  descripcion: 'Herramientas que puede usar el agente',
};

const agenda: DestinoDeNavegacion = {
  path: '/tasks',
  label: 'Agenda',
  key: '3',
  icon: CalendarClock,
  descripcion: 'Tus pendientes y recordatorios',
};

/**
 * La barra, en ocho entradas.
 *
 * Antes hubo diecinueve iconos, luego diez, luego seis. Ocho es el número que
 * se lee de un vistazo sin dejar de sitio lo que se usa todos los días: hablar
 * con Rous, la bandeja, los clientes, los canales por los que te escriben,
 * las apps que el agente puede usar, el agente, los números y la agenda.
 *
 * **Canales y Apps están en la barra y no escondidas en Ajustes**: conectarte
 * tu WhatsApp o ver las herramientas del agente es de las primeras cosas que
 * se buscan, y si están escondidas parece que no existen. Lo que sí es cosa
 * de una vez (las preferencias, las guías, los avisos) sigue en Ajustes.
 */
export const sidebarGroups: { label: string; items: DestinoDeNavegacion[] }[] = [
  { label: '', items: [chat, bandeja, clientes, canales, apps, agente, panel, agenda] },
];

export const sidebarItems: DestinoDeNavegacion[] = [
  chat,
  bandeja,
  clientes,
  canales,
  apps,
  agente,
  panel,
  agenda,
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
  '/panel/ventas': 'Ventas',
  '/usage': 'Gasto',
  '/crm/contactos': 'Contactos',
  '/crm/empresas': 'Empresas',
  '/crm/embudo': 'Embudo',
  '/crm/secuencias': 'Seguimiento',
  '/crm/campanas': 'Campañas',
  '/ventas': 'Embudo',
  '/agentes': 'El agente',
  '/agentes/conocimiento': 'Lo que sabe',
  '/agentes/reglas': 'Reglas',
  '/agentes/enrutadores': 'A quién responde',
  '/agentes/casos': 'Pendientes',
  '/channels': 'Canales',
  '/channels/cuentas': 'Canales',
  '/channels/plantillas': 'Plantillas de WhatsApp',
  '/inbox': 'Conversaciones',
  '/tasks': 'Agenda',
  '/apps': 'Apps',
  '/skills': 'Skills',
  '/webhooks': 'Avisos a otros sistemas',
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
  '/cuentas': '/channels',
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
  '/canales': '/channels',
  '/canales/plantillas': '/channels/plantillas',
  '/agentes/ia': '/agentes',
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
  '/channels/cuentas',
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
