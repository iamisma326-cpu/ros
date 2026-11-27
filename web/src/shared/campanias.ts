// Las campanias: un texto que sale a muchos.
//
// Lo que la pantalla necesita saber esta aqui y no en el backend repetido: el
// estado se traduce a una frase, los contadores se leen juntos, y los motivos de
// exclusion tienen su nombre en castellano. Un motivo que llega como
// "sin_telefono" y se pinta crudo es un motivo que el dueno no entiende.

export type EstadoDeCampania =
  | 'borrador'
  | 'listo'
  | 'programado'
  | 'en_curso'
  | 'pausado'
  | 'terminado'
  | 'cancelado';

export interface FiltrosDeCampania {
  etapas?: number[];
  dias?: number;
  contactos?: string[];
}

export interface CuentasDeCampania {
  total: number;
  pendientes: number;
  enviados: number;
  excluidos: number;
  fallidos: number;
}

export interface Campania {
  id: string;
  nombre: string;
  estado: EstadoDeCampania;
  plantilla: string;
  /** Plantilla aprobada por Meta, si la campaña usa una. */
  plantillaWaId?: number | null;
  plantillaWaNombre?: string;
  variablesWa?: string[];
  filtros: FiltrosDeCampania;
  porMinuto: number;
  programadoPara: string | null;
  motivoPausa: string;
  cuentas: CuentasDeCampania;
  creado: string;
  actualizado: string;
}

export type EstadoDeDestinatario =
  | 'pendiente'
  | 'enviado'
  | 'entregado'
  | 'leido'
  | 'fallido'
  | 'excluido';

export interface DestinatarioDeCampania {
  jid: string;
  nombre: string;
  estado: EstadoDeDestinatario;
  motivoExclusion: string;
  msgId: string;
  error: string;
  enviadoEn: string | null;
}

export interface MuestraDeExcluido {
  nombre: string;
  jid: string;
  motivo: string;
}

export interface PreviaDeCampania {
  entran: number;
  excluidos: number;
  porMotivo: Record<string, number>;
  muestra: MuestraDeExcluido[];
  faltantes: string[];
  minutos: number;
  truncado: boolean;
}

// estadoDeLaCampania traduce el estado a lo que se lee en la tarjeta.
//
// El tono no es decorativo: "enviando" tiene que verse distinto de "terminada"
// porque una se puede parar y la otra ya no.
export function estadoDeLaCampania(campania: Campania): {
  texto: string;
  // el tono reusa el vocabulario de las secuencias (neutro / bien / alerta):
  // "enviando" tiene que verse distinto de "terminada" porque una se puede
  // parar y la otra ya no
  tono: 'neutro' | 'bien' | 'alerta';
} {
  switch (campania.estado) {
    case 'borrador':
      return { texto: 'borrador', tono: 'neutro' };
    case 'listo':
      return { texto: 'lista para arrancar', tono: 'neutro' };
    case 'programado':
      return { texto: 'programada', tono: 'neutro' };
    case 'en_curso':
      return { texto: 'enviando', tono: 'alerta' };
    case 'pausado':
      return { texto: 'en pausa', tono: 'alerta' };
    case 'terminado':
      return { texto: 'terminada', tono: 'bien' };
    case 'cancelado':
      return { texto: 'cancelada', tono: 'neutro' };
  }
}

// motivoLegible es el nombre del motivo tal como lo lee una persona. Los codigos
// son los del backend y no se inventan aqui.
export function motivoLegible(motivo: string): string {
  switch (motivo) {
    case 'optout':
      return 'pidió no recibir mensajes';
    case 'bloqueado':
      return 'está bloqueado';
    case 'sin_telefono':
      return 'sin teléfono internacional';
    case 'duplicado':
      return 'teléfono repetido';
    case 'grupo':
      return 'no es una persona';
    case 'cancelado':
      return 'quedó sin enviar';
    default:
      return motivo || '—';
  }
}

export function estadoDelDestinatario(destinatario: DestinatarioDeCampania): string {
  switch (destinatario.estado) {
    case 'pendiente':
      return 'pendiente';
    case 'enviado':
      return 'enviado';
    case 'entregado':
      return 'entregado';
    case 'leido':
      return 'leído';
    case 'fallido':
      return destinatario.error ? `falló: ${destinatario.error}` : 'falló';
    case 'excluido':
      return motivoLegible(destinatario.motivoExclusion);
  }
}

// avanceDeLaCampania es la fraccion que ya no queda pendiente. Se calcula sobre
// el total de la audiencia congelada, no sobre los enviados: una campania en la
// que la mitad se excluyo esta terminada aunque no haya mandado la mitad.
export function avanceDeLaCampania(campania: Campania): number {
  const { total, pendientes } = campania.cuentas;
  if (total === 0) return 0;
  return (total - pendientes) / total;
}

// laDuracion dice cuanto tarda a ese ritmo, redondeando hacia arriba: "0
// minutos" para 6 personas a 6 por minuto seria mentir.
export function duracionDeLaCampania(entran: number, porMinuto: number): string {
  if (porMinuto <= 0 || entran <= 0) return '—';
  const minutos = Math.ceil(entran / porMinuto);
  if (minutos < 60) return `${minutos} min`;
  const horas = Math.floor(minutos / 60);
  const resto = minutos % 60;
  return resto === 0 ? `${horas} h` : `${horas} h ${resto} min`;
}

// marcadoresDeUnaPlantilla encuentra los {{...}} del texto, para avisar antes de
// mandar en vez de que el cliente reciba las llaves.
export function marcadoresDeUnaPlantilla(plantilla: string): string[] {
  const salida: string[] = [];
  const patron = /\{\{([^}]*)\}\}/g;
  let encontrado = patron.exec(plantilla);
  while (encontrado) {
    salida.push(encontrado[1].trim());
    encontrado = patron.exec(plantilla);
  }
  return salida;
}
