import appPages from './app-pages.json' with { type: 'json' };

export { appPages };

/**
 * Pantallas que la web añadió después de escribirse `app-pages.json`.
 *
 * El registro original es el de la aplicación de escritorio, y por eso solo
 * tiene las páginas que aquella sabe abrir. La web tiene más: las áreas con
 * pestañas (Panel, CRM, Agentes, Canales) y las que se crearon en la tanda
 * de WhatsApp. Un enlace a una de esas pantallas dentro de un mensaje se
 * descartaba por no estar en el registro, y el mensaje se quedaba con el
 * texto plano.
 */
export const paginasNuevas: Record<string, string> = {
  '/panel': 'Panel > Resumen',
  '/panel/ventas': 'Panel > Ventas',
  '/usage': 'Panel > Gasto',
  '/crm': 'Clientes > Contactos',
  '/crm/contactos': 'Clientes > Contactos',
  '/crm/empresas': 'Clientes > Empresas',
  '/crm/embudo': 'Clientes > Embudo',
  '/crm/secuencias': 'Clientes > Seguimiento',
  '/crm/campanas': 'Clientes > Campañas',
  '/agentes': 'El agente',
  '/agentes/conocimiento': 'El agente > Lo que sabe',
  '/agentes/reglas': 'El agente > Reglas',
  '/agentes/enrutadores': 'El agente > A quién responde',
  '/agentes/casos': 'El agente > Pendientes',
  '/channels': 'Ajustes > Cuentas y conexiones',
  '/channels/cuentas': 'Ajustes > Cuentas y conexiones',
  '/channels/plantillas': 'Clientes > Plantillas',
  '/webhooks': 'Ajustes > Avisos a otros sistemas',
  '/skills': 'Ajustes > Guías',
};

export function appPagePath(path: string): string | null {
  if (path === '/trust') return '/usage';
  if (path === '/memory') return '/settings/memory';
  if (Object.hasOwn(appPages, path)) return path;
  if (Object.hasOwn(paginasNuevas, path)) return path;
  return null;
}

export const appPageLinks = [...Object.entries(appPages), ...Object.entries(paginasNuevas)]
  .map(([path, label]) => `[${label}](${path})`)
  .join(', ');
