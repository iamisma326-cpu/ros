/**
 * El índice del buscador.
 *
 * Cada entrada es un lugar de la aplicación con su nombre, el apartado al
 * que pertenece, una línea que explica qué se hace ahí y las palabras que
 * usaría alguien que no sabe cómo se llama la pantalla («plantilla»,
 * «etiqueta», «gasto»…).
 *
 * El buscador es lo que permite que la barra tenga pocos apartados sin que
 * nada se pierda: lo que no está en la barra se busca por su nombre o por lo
 * que uno quiere hacer.
 */
export interface EntradaDelBuscador {
  path: string;
  titulo: string;
  area: string;
  descripcion: string;
  palabras: string[];
}

export const entradasDelBuscador: EntradaDelBuscador[] = [
  {
    path: '/',
    titulo: 'Chat',
    area: 'Rous',
    descripcion: 'La conversación con Rous: pregúntale lo que sea.',
    palabras: ['rous', 'preguntar', 'preguntarle', 'asistente', 'ia', 'chat'],
  },
  {
    path: '/inbox',
    titulo: 'Bandeja',
    area: 'WhatsApp',
    descripcion: 'Las conversaciones con tus clientes.',
    palabras: ['whatsapp', 'mensajes', 'conversaciones', 'chats', 'sin leer'],
  },
  {
    path: '/crm/contactos',
    titulo: 'Contactos',
    area: 'Clientes',
    descripcion: 'Las personas con las que hablas.',
    palabras: ['clientes', 'personas', 'directorio', 'numeros', 'telefono'],
  },
  {
    path: '/crm/empresas',
    titulo: 'Empresas',
    area: 'Clientes',
    descripcion: 'Las empresas a las que pertenecen tus contactos.',
    palabras: ['empresas', 'companias', 'clientes', 'negocios'],
  },
  {
    path: '/crm/embudo',
    titulo: 'Embudo',
    area: 'Clientes',
    descripcion: 'En qué punto está cada venta.',
    palabras: ['ventas', 'pipeline', 'oportunidades', 'negocios', 'etapas'],
  },
  {
    path: '/crm/secuencias',
    titulo: 'Seguimiento',
    area: 'Clientes',
    descripcion: 'Lo que toca volver a escribirle a alguien.',
    palabras: ['seguimiento', 'recordatorios', 'secuencias', 'pendientes'],
  },
  {
    path: '/channels/plantillas',
    titulo: 'Plantillas',
    area: 'Clientes',
    descripcion: 'Los mensajes que ya tenías escritos, para enviar sin escribir.',
    palabras: ['plantillas', 'plantilla', 'mensajes', 'respuestas', 'meta', '24 horas'],
  },
  {
    path: '/crm/campanas',
    titulo: 'Campañas',
    area: 'Clientes',
    descripcion: 'Mandar lo mismo a mucha gente de una vez.',
    palabras: ['campañas', 'campana', 'difusion', 'envio masivo', 'mensajes'],
  },
  {
    path: '/agentes',
    titulo: 'El agente',
    area: 'El agente',
    descripcion: 'Cómo está configurado el que responde en tu lugar.',
    palabras: ['agente', 'ia', 'rous', 'configuracion', 'instrucciones', 'prompt'],
  },
  {
    path: '/agentes/conocimiento',
    titulo: 'Lo que sabe',
    area: 'El agente',
    descripcion: 'Los documentos que el agente puede citar.',
    palabras: ['conocimiento', 'documentos', 'manuales', 'pdf', 'preguntas frecuentes'],
  },
  {
    path: '/agentes/reglas',
    titulo: 'Reglas',
    area: 'El agente',
    descripcion: 'Si el cliente escribe esto, haz lo otro. No gastan tokens.',
    palabras: ['reglas', 'automatizaciones', 'etiquetas', 'si escribe', 'disparadores'],
  },
  {
    path: '/agentes/enrutadores',
    titulo: 'A quién responde',
    area: 'El agente',
    descripcion: 'Qué agente atiende cada conversación y en qué horario.',
    palabras: ['enrutadores', 'horario', 'turno', 'derivar', 'agente'],
  },
  {
    path: '/agentes/casos',
    titulo: 'Pendientes',
    area: 'El agente',
    descripcion: 'Lo que la IA dejó para una persona.',
    palabras: ['casos', 'pendientes', 'persona', 'handoff', 'escalar', 'resolver'],
  },
  {
    path: '/panel',
    titulo: 'Resumen',
    area: 'Panel',
    descripcion: 'Los números del negocio: mensajes, turnos y gasto.',
    palabras: ['panel', 'resumen', 'numeros', 'metricas', 'dashboard'],
  },
  {
    path: '/panel/ventas',
    titulo: 'Ventas',
    area: 'Panel',
    descripcion: 'Los reportes de ventas.',
    palabras: ['reportes', 'ventas', 'informes', 'estadisticas'],
  },
  {
    path: '/usage',
    titulo: 'Gasto',
    area: 'Panel',
    descripcion: 'Cuánto ha costado el mes y qué modelo se usó.',
    palabras: ['gasto', 'consumo', 'tokens', 'modelo', 'precio', 'factura'],
  },
  {
    path: '/tasks',
    titulo: 'Agenda',
    area: 'Agenda',
    descripcion: 'Tus pendientes y los recordatorios que pusiste.',
    palabras: ['agenda', 'tareas', 'recordatorios', 'programados', 'pendientes'],
  },
  {
    path: '/channels',
    titulo: 'WhatsApp y Telegram',
    area: 'Ajustes',
    descripcion: 'Conectar el número por el que te escriben.',
    palabras: ['canales', 'whatsapp', 'telegram', 'qr', 'conectar', 'bot', 'meta'],
  },
  {
    path: '/channels/cuentas',
    titulo: 'Cuentas conectadas',
    area: 'Ajustes',
    descripcion: 'Ver y reconectar cada número enlazado.',
    palabras: ['cuentas', 'numeros', 'reconectar', 'whatsapp'],
  },
  {
    path: '/apps',
    titulo: 'Apps',
    area: 'Ajustes',
    descripcion: 'Google, Notion, Linear y tus propias herramientas.',
    palabras: ['apps', 'integraciones', 'google', 'notion', 'linear', 'mcp', 'mcp'],
  },
  {
    path: '/skills',
    titulo: 'Guías',
    area: 'Ajustes',
    descripcion: 'Las instrucciones que el agente puede leer.',
    palabras: ['habilidades', 'guias', 'skills', 'instrucciones', 'ayuda'],
  },
  {
    path: '/webhooks',
    titulo: 'Avisos a otros sistemas',
    area: 'Ajustes',
    descripcion: 'Averiguar cuando llega un mensaje o se abre un caso.',
    palabras: ['webhooks', 'avisos', 'integracion', 'http', 'api'],
  },
  {
    path: '/settings',
    titulo: 'Ajustes',
    area: 'Ajustes',
    descripcion: 'Preferencias de la cuenta.',
    palabras: ['ajustes', 'preferencias', 'configuracion'],
  },
  {
    path: '/settings/models',
    titulo: 'Modelos',
    area: 'Ajustes',
    descripcion: 'Con qué modelo contesta Rous y con qué clave.',
    palabras: ['modelos', 'clave', 'api', 'proveedor', 'nvidia', 'openai'],
  },
  {
    path: '/settings/memory',
    titulo: 'Memoria',
    area: 'Ajustes',
    descripcion: 'Lo que Rous recuerda de ti.',
    palabras: ['memoria', 'recordar', 'notas', 'olvidar'],
  },
  {
    path: '/settings/notifications',
    titulo: 'Notificaciones',
    area: 'Ajustes',
    descripcion: 'Cuándo te avisa el navegador.',
    palabras: ['notificaciones', 'avisos', 'avisarme', 'alertas'],
  },
  {
    path: '/settings/privacy',
    titulo: 'Privacidad y datos',
    area: 'Ajustes',
    descripcion: 'Qué se guarda, dónde y cómo se borra.',
    palabras: ['privacidad', 'datos', 'borrar', 'gdpr', 'lgpd'],
  },
];

/** Normaliza para comparar sin tildes ni mayúsculas. */
export function normalizar(texto: string) {
  return texto
    .toLowerCase()
    .normalize('NFD')
    .replace(/[̀-ͯ]/g, '');
}

/**
 * Busca en el índice.
 *
 * Primero lo que empieza por lo que se escribió, luego lo que lo contiene,
 * y al final lo que lo menciona en las palabras clave. Devuelve las diez
 * mejores: una lista de once ya es una lista de once.
 */
export function buscar(consulta: string, limite = 10): EntradaDelBuscador[] {
  const limpio = normalizar(consulta.trim());
  if (!limpio) {
    return entradasDelBuscador.slice(0, limite);
  }
  const palabras = limpio.split(/\s+/).filter(Boolean);
  const puntajes: { entrada: EntradaDelBuscador; puntos: number }[] = [];
  for (const entrada of entradasDelBuscador) {
    const titulo = normalizar(entrada.titulo);
    const area = normalizar(entrada.area);
    const descripcion = normalizar(entrada.descripcion);
    const claves = normalizar(entrada.palabras.join(' '));
    let puntos = 0;
    for (const palabra of palabras) {
      if (titulo.startsWith(palabra)) puntos += 12;
      else if (titulo.includes(palabra)) puntos += 8;
      else if (claves.includes(palabra)) puntos += 5;
      else if (area.includes(palabra)) puntos += 3;
      else if (descripcion.includes(palabra)) puntos += 2;
      else puntos = -1;
      if (puntos < 0) break;
    }
    if (puntos > 0) puntajes.push({ entrada, puntos });
  }
  return puntajes
    .sort((a, b) => b.puntos - a.puntos || a.entrada.titulo.localeCompare(b.entrada.titulo))
    .slice(0, limite)
    .map((item) => item.entrada);
}
