// Tipos del seguimiento tal como los devuelve el backend, y las dos funciones
// que convierten una fecha en algo que se lee de un vistazo.

export interface PasoSecuencia {
  orden: number;
  esperaHoras: number;
  texto: string;
  etapas: number[];
}

export interface Secuencia {
  id: number;
  nombre: string;
  embudoId: number | null;
  activa: boolean;
  huso: string;
  dias: string[];
  horaInicio: string;
  horaFin: string;
  pasos: PasoSecuencia[];
  actualizado: string;
}

export type EstadoSeguimiento = 'activa' | 'pausada' | 'terminada' | 'cancelada';

export interface Seguimiento {
  id: number;
  secuenciaId: number;
  negocioId: number;
  contactoJid: string;
  pasoActual: number;
  estado: EstadoSeguimiento;
  proximoEnvio: string | null;
  motivoFin: string;
  intentos: number;
  ultimoError: string;
  creado: string;
  // los que vienen de la lista completa; en la respuesta de una accion no estan
  secuencia?: { id: number; nombre: string };
  negocio?: { id: string; titulo: string; estado: string; etapa: string };
  contacto?: { jid: string; nombre: string };
  pasosTotal?: number;
}

// pasoQueToca devuelve el paso que va a salir, o null si ya no queda ninguno.
// Se busca por numero y no por indice: en el backend el paso se identifica por
// su `orden`, y con un indice la pantalla diria "paso 2" de algo que ya salio.
export function pasoQueToca(secuencia: Secuencia, pasoActual: number): PasoSecuencia | null {
  for (const paso of secuencia.pasos) {
    if (paso.orden > pasoActual) return paso;
  }
  return null;
}

export function ventanaLegible(secuencia: Pick<Secuencia, 'dias' | 'horaInicio' | 'horaFin'>): string {
  const dias =
    secuencia.dias.length === 7
      ? 'todos los días'
      : secuencia.dias.length === 5 &&
          ['lun', 'mar', 'mie', 'jue', 'vie'].every((d) => secuencia.dias.includes(d))
        ? 'de lunes a viernes'
        : secuencia.dias.join(', ');
  // las horas llegan como "09:00:00" del tipo time de Postgres
  const corta = (hora: string) => hora.slice(0, 5);
  return `${dias} de ${corta(secuencia.horaInicio)} a ${corta(secuencia.horaFin)}`;
}

// estadoDelSeguimiento es la etiqueta y el tono con el que se pinta. El motivo
// importa: "terminado" a secas no distingue entre el cliente que contesto y el
// que pidió la baja, y esas dos cosas se leen distinto.
export function estadoDelSeguimiento(seguimiento: {
  estado: EstadoSeguimiento;
  motivoFin: string;
}): { texto: string; tono: string } {
  switch (seguimiento.estado) {
    case 'pausada':
      return { texto: 'pausado', tono: 'tenue' };
    case 'cancelada':
      return { texto: 'cancelado', tono: 'tenue' };
    case 'terminada':
      switch (seguimiento.motivoFin) {
        case 'respondio':
          return { texto: 'frenado: contestó', tono: 'bien' };
        case 'agotada':
          return { texto: 'terminado', tono: 'tenue' };
        case 'cerrado':
          return { texto: 'frenado: el negocio cerró', tono: 'tenue' };
        case 'sin_etapa':
          return { texto: 'frenado: cambió de etapa', tono: 'tenue' };
        case 'optout':
          return { texto: 'frenado: pidió no recibir', tono: 'alerta' };
        case 'fallido':
          return { texto: 'falló el envío', tono: 'alerta' };
        default:
          return { texto: 'terminado', tono: 'tenue' };
      }
    default:
      return { texto: 'en curso', tono: 'bien' };
  }
}

// proximoLegible dice cuando toca el siguiente paso con el dia de la semana,
// que es lo que hace falta para saber si "mañana" es un dia que se escribe.
//
// El huso se pasa desde la secuencia: la fecha viene en UTC y leerla con el
// huso del navegador pondria "lunes 02:00" para un envio del domingo a las
// 21:00 en Lima, que es justo el dia que no se escribe.
export function proximoLegible(iso: string | null, huso?: string): string {
  if (!iso) return 'sin fecha';
  const fecha = new Date(iso);
  if (Number.isNaN(fecha.getTime())) return 'sin fecha';
  return fecha.toLocaleString('es-PE', {
    weekday: 'short',
    day: '2-digit',
    month: 'short',
    hour: '2-digit',
    minute: '2-digit',
    ...(huso ? { timeZone: huso } : {}),
  });
}

// esperaTexto traduce las horas del paso. Se usa en el editor.
export function esperaTexto(horas: number): string {
  if (horas <= 0) return 'al inscribir';
  if (horas === 1) return '1 hora después';
  if (horas < 24) return `${horas} horas después`;
  if (horas % 24 === 0) {
    const dias = horas / 24;
    return dias === 1 ? 'al día siguiente' : `${dias} días después`;
  }
  return `${Math.floor(horas / 24)} días y ${horas % 24} h después`;
}
