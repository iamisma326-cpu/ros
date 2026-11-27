// Los agentes de IA: lo que la interfaz necesita saber de ellos.
//
// Las versiones son inmutables: el editor nunca edita una versión, crea una
// nueva. Publicar mueve un puntero; volver atrás es publicar una vieja.

export type EstadoAgente = 'activo' | 'pausado' | 'archivado';
export type EstadoVersion = 'borrador' | 'publicada' | 'archivada';

export interface VersionAgente {
  id: number;
  numero: number;
  estado: EstadoVersion;
  prompt: string;
  proveedor: string;
  modelo: string;
  temperatura: number;
  maxPasos: number;
  topeTokens: number;
  topeCosto: number;
  herramientas: string[];
  habilidades: string[];
  disparadores: Record<string, unknown>;
  handoff: Record<string, unknown>;
  /** Fuentes de conocimiento que esta versión puede citar. */
  conocimiento: number[];
  creado: string;
  publicado: string;
}

export interface Agente {
  id: number;
  uuid: string;
  nombre: string;
  descripcion: string;
  color: string;
  estado: EstadoAgente;
  esDefecto: boolean;
  /** Desempata cuando dos agentes se activan con el mismo disparador. */
  prioridad: number;
  /** En la lista es un numero; en el detalle es la lista de versiones. */
  totalVersiones?: number;
  versiones?: VersionAgente[];
  asignadas: number;
  turnos: number;
  costeUSD: number;
  costeMesUSD: number;
  ultimoUso: string | null;
  creado: string;
  versionPublicada: VersionAgente | null;
  versionesLista?: VersionAgente[];
}

export interface HerramientaCatalogo {
  nombre: string;
  descripcion: string;
}

export interface RunAgente {
  id: number;
  conversacion: string;
  estado: string;
  instruccion: string;
  respuesta: string;
  error: string;
  tokensEntrada: number;
  tokensSalida: number;
  costeUSD: number;
  latenciaMs: number;
  canal: string;
  /** «prueba» = la lanzó el panel; no cuenta como gasto. */
  origen: string;
  creado: string;
  terminado: string | null;
  herramientas: string[];
  version: number;
}

export interface ConsumoAgente {
  turnos: number;
  tokens: number;
  costeUSD: number;
  turnosFallidos: number;
  latenciaMs: number;
  desde: string;
  hasta: string;
}

export interface PruebaAgente {
  respuesta: string;
  herramientas: string[];
  tokensEntrada: number;
  tokensSalida: number;
  costeUSD: number;
  vueltas: number;
  /** La prueba ya guardada, para poder compararla con otra versión. */
  turnoId: number;
}

// Los disparadores y el handoff son mapas libres: se guardan tal cual en la
// versión. Estos son los campos que la interfaz entiende por ahora.
export interface DisparadoresAgente {
  palabrasClave?: string[];
  etiquetas?: string[];
}

export interface HandoffAgente {
  palabrasClave?: string[];
  mensaje?: string;
  pausarIA?: boolean;
}
