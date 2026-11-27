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
  '/panel': 'Panel',
  '/panel/ventas': 'Panel > Reportes de ventas',
  '/usage': 'Consumo',
  '/crm': 'CRM',
  '/crm/contactos': 'CRM > Contactos',
  '/crm/empresas': 'CRM > Empresas',
  '/crm/embudo': 'CRM > Embudo',
  '/crm/secuencias': 'CRM > Seguimiento',
  '/crm/campanas': 'CRM > Campañas',
  '/agentes': 'Agentes',
  '/agentes/conocimiento': 'Agentes > Conocimiento',
  '/agentes/reglas': 'Agentes > Reglas',
  '/agentes/enrutadores': 'Agentes > Enrutadores',
  '/agentes/casos': 'Agentes > Casos',
  '/channels': 'Canales',
  '/channels/cuentas': 'Canales > Cuentas',
  '/channels/plantillas': 'Canales > Plantillas',
  '/webhooks': 'Webhooks',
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
