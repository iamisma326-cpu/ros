/**
 * Las guías de Rous ✨, con su nombre en castellano.
 *
 * Abajo, cada guía tiene un identificador en inglés (`business-finance`,
 * `crm-bandeja`): es el nombre con el que el agente la pide y con el que
 * viene en la documentación, así que no se cambia. Pero al dueño no le sirve
 * de nada: en pantalla se ve «Finanzas del negocio».
 */

const TITULOS: Record<string, string> = {
  artifacts: 'Documentos y archivos',
  'business-finance': 'Finanzas del negocio',
  calendar: 'Agenda y reuniones',
  'connected-apps': 'Tus aplicaciones',
  'crm-bandeja': 'La bandeja de WhatsApp',
  'customer-support': 'Atención al cliente',
  'data-and-spreadsheets': 'Datos y hojas de cálculo',
  'documents-and-forms': 'Documentos y formularios',
  'ecommerce-operations': 'Tienda en línea',
  'events-and-leisure': 'Eventos y planes',
  'family-admin': 'Casa y familia',
  'files-and-knowledge': 'Archivos y lo que sabe',
  'food-and-groceries': 'Comida y despensa',
  'health-admin': 'Salud',
  'hiring-and-career': 'Trabajo y contratación',
  'home-services': 'Servicios del hogar',
  inbox: 'Correo electrónico',
  'learning-and-study': 'Estudio y aprendizaje',
  'personal-finance': 'Finanzas personales',
  'privacy-and-accounts': 'Privacidad y cuentas',
  'project-operations': 'Proyectos',
  research: 'Investigación',
  'sales-and-crm': 'Ventas y clientes',
  'schedules-and-watches': 'Recordatorios y avisos',
  shopping: 'Compras',
  'software-and-websites': 'Software y sitios web',
  'subscriptions-and-bills': 'Suscripciones y facturas',
  travel: 'Viajes',
  'visual-replies': 'Respuestas para WhatsApp',
  'writing-and-content': 'Escritura y contenido',
};

/** El nombre de la guía tal como lo entiende el dueño. */
export function tituloDeGuia(nombre: string): string {
  return TITULOS[nombre] ?? nombre.replaceAll('-', ' ');
}

/**
 * La descripción de una guía, como se lee en la pantalla.
 *
 * Abajo está escrita para el modelo («Úsala para…», «Usa `personal-finance`
 * para…»). Al dueño se le muestra sin comillas de código y con el nombre de
 * las otras guías en castellano, que es lo que de verdad le sirve.
 */
export function descripcionDeGuia(descripcion: string): string {
  let texto = descripcion;
  for (const [nombre, titulo] of Object.entries(TITULOS)) {
    texto = texto.replaceAll(`\`${nombre}\``, `«${titulo}»`);
  }
  // Los nombres que quedan (acciones de aplicaciones) van sin comillas de
  // código: al dueño no le dicen nada.
  texto = texto.replace(/`([^`]+)`/g, '$1');
  texto = texto.replace(/Úsala/g, 'Sirve');
  return texto;
}
