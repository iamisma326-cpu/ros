import { money } from '../lib/money';

// Tipos del embudo de ventas tal como los devuelve el backend.
// Dinero SIEMPRE en centavos y con su moneda al lado: sumar dos monedas da un
// numero que no existe, y el cliente no puede inventarse una conversion.

export type TipoDeEtapa = 'normal' | 'ganado' | 'perdido';
export type EstadoDeNegocio = 'abierto' | 'ganado' | 'perdido';

export interface EtapaVentas {
  id: number;
  embudoId: number;
  nombre: string;
  posicion: number;
  tipo: TipoDeEtapa;
  archivada: boolean;
}

export interface EmbudoVentas {
  id: number;
  nombre: string;
  porDefecto: boolean;
  archivado: boolean;
  moneda: string;
  ajustes: {
    agente_etapas?: number[];
    [clave: string]: unknown;
  };
  etapas?: EtapaVentas[];
}

export interface NegocioVentas {
  id: string;
  // idInterno es el número con el que las tareas apuntan al negocio: lo
  // necesita la agenda para filtrar por cliente.
  idInterno?: number;
  embudoId: number;
  etapaId: number;
  contactoJid: string;
  titulo: string;
  valorCentavos: number | null;
  moneda: string;
  estado: EstadoDeNegocio;
  motivoPerdida: string;
  posicion: number;
  campos: Record<string, unknown>;
  origen: string;
  cerradoEn: string | null;
  creado: string;
  actualizado: string;
}

export interface ColumnaVentas {
  etapa: EtapaVentas;
  negocios: NegocioVentas[];
  abiertos: number;
  totales: Record<string, number>;
  sinValor: number;
}

export interface TableroVentas {
  embudo: EmbudoVentas;
  columnas: ColumnaVentas[];
  abiertos: number;
  // negocios abiertos en etapas archivadas: no se pintan, y la pantalla lo dice
  ocultos: number;
}

export interface ActividadVentas {
  id: number;
  tipo: string;
  nombre: string;
  payload: Record<string, unknown>;
  autor: string;
  cuando: string;
}

// TareaDeVenta es una tarea del CRM vista desde la ficha. `vence` en null es
// "sin fecha", que no es lo mismo que "vence hoy".
export interface TareaDeVenta {
  id: number;
  titulo: string;
  detalle: string;
  estado: 'pendiente' | 'en-curso' | 'hecha' | 'cancelada';
  origen: string;
  vence: string | null;
  cerrada: string | null;
  creada: string;
  negocioId: number | null;
  recurrencia: 'ninguna' | 'diaria' | 'semanal' | 'mensual';
  recordada: string | null;
}

// SeguimientoDeVenta es una inscripcion vista desde la ficha del negocio. Los
// tipos completos viven en shared/secuencias.ts; aqui solo lo que la ficha pinta.
export interface SeguimientoDeVenta {
  id: number;
  secuenciaId: number;
  pasoActual: number;
  estado: 'activa' | 'pausada' | 'terminada' | 'cancelada';
  proximoEnvio: string | null;
  motivoFin: string;
  ultimoError: string;
  secuencia?: { id: number; nombre: string };
  pasosTotal?: number;
}

export interface FichaVentas {
  negocio: NegocioVentas;
  etapa: EtapaVentas;
  embudo: EmbudoVentas;
  contacto: { jid: string; numero: string; nombre: string; alias: string };
  actividades: ActividadVentas[];
  tareas: TareaDeVenta[];
  seguimientos: SeguimientoDeVenta[];
}

// estadoDeLaTarea dice si una tarea abierta esta vencida. Se compara por dia y
// no por instante: una tarea que vence hoy a las 18:00 no esta vencida a las 9.
export function tareaVencida(tarea: TareaDeVenta, ahora = new Date()): boolean {
  if (!tarea.vence) return false;
  if (tarea.estado === 'hecha' || tarea.estado === 'cancelada') return false;
  const fin = new Date(tarea.vence);
  const dia = new Date(fin.getFullYear(), fin.getMonth(), fin.getDate(), 23, 59, 59);
  return dia.getTime() < ahora.getTime();
}

// enlaceDeWhatsApp arma el enlace al chat real a partir del telefono E.164.
// Devuelve null si no hay telefono valido: un enlace a "wa.me/" no abre nada y
// es peor que no ofrecer el boton.
export function enlaceDeWhatsApp(numero: string): string | null {
  if (!/^\+\d{8,15}$/.test(numero || '')) return null;
  return `https://wa.me/${numero.slice(1)}`;
}

export interface EmbudosRespuesta {
  embudos: EmbudoVentas[];
}

// dinero formatea centavos en la moneda del negocio. `null` NO es cero: quien
// llama decide si escribe "sin valor" o una cifra. Delega en money() para que
// haya un solo formateador en toda la aplicacion.
/**
 * El nombre de una moneda, como lo diría el dueño.
 *
 * La base guarda el código (PEN, USD). En pantalla eso solo no dice nada: lo
 * que se ve es «1 negocio abierto · PEN». Con el nombre, se lee «en soles».
 */
export function nombreDeMoneda(moneda: string): string {
  switch ((moneda || 'PEN').toUpperCase()) {
    case 'PEN':
      return 'soles';
    case 'USD':
      return 'dólares';
    case 'EUR':
      return 'euros';
    case 'ARS':
      return 'pesos argentinos';
    case 'MXN':
      return 'pesos mexicanos';
    case 'COP':
      return 'pesos colombianos';
    case 'CLP':
      return 'pesos chilenos';
    default:
      return (moneda || 'PEN').toUpperCase();
  }
}

export function dinero(centavos: number | null, moneda: string): string {
  if (centavos === null) return 'sin valor';
  return money(centavos / 100, moneda || 'PEN');
}

// totalesDeColumnas devuelve una linea por moneda. Nunca un total mezclado.
export function totalesDeColumnas(totales: Record<string, number>): string[] {
  return Object.entries(totales)
    .filter(([, centavos]) => centavos !== 0)
    .map(([moneda, centavos]) => dinero(centavos, moneda));
}

/**
 * El estado de un negocio, como lo entiende el dueño.
 *
 * Por dentro se guarda «abierto», «ganado» o «perdido». En pantalla: «En
 * curso», «Ganado» o «Perdido».
 */
export function estadoDeVenta(estado: string): string {
  if (estado === 'ganado') return 'Ganado';
  if (estado === 'perdido') return 'Perdido';
  return 'En curso';
}

/**
 * De dónde salió el negocio, en palabras del dueño.
 *
 * Por dentro se guarda "manual", "bandeja", "programado"… Al dueño le sirve
 * saber si lo escribió él, si salió de un chat o si quedó programmed.
 */
export function origenDeNegocio(origen?: string | null): string {
  if (origen === 'bandeja') return 'desde la bandeja';
  if (origen === 'programado' || origen === 'programada') return 'programado';
  if (origen && origen.startsWith('automat')) return 'automático';
  if (origen === 'mensaje') return 'desde un mensaje';
  return 'a mano';
}

/** El estado de una tarea, sin la palabra de la base de datos. */
export function estadoDeTarea(estado: string): string {
  if (estado === 'hecha') return 'Hecha';
  if (estado === 'cancelada') return 'Cancelada';
  if (estado === 'en-curso') return 'En curso';
  return 'Pendiente';
}

/** Quién hizo una cosa. "sistema" es Ros moviéndose solo. */
export function autorDe(autor?: string | null): string {
  if (!autor || autor === 'sistema') return 'Ros';
  if (autor === 'dueno' || autor === 'dueño') return 'tú';
  return autor;
}
