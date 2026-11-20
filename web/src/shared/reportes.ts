// Tipos de los reportes, tal como los devuelve /api/ventas/reportes/*.
//
// `null` no es cero en ninguno de estos tipos: una tasa sin datos, un ticket sin
// ventas y una mediana sin casos son null, y la pantalla escribe "—". Poner 0
// afirmaria "pasaron y ninguno cerro", que es lo contrario de no saber.

export interface PeriodoReporte {
  desde: string;
  hasta: string;
}

export interface LineaDeMoneda {
  moneda: string;
  centavos: number;
  negocios: number;
}

export interface ResumenReporte {
  periodo: PeriodoReporte;
  ventas: {
    negocios: number;
    centavos: number;
    moneda: string;
    porMoneda: LineaDeMoneda[];
  };
  negociosSinValor: number;
  excluidos: {
    sinFechaDeCierre: number;
    otraMoneda: number;
  };
  ticketPromedio: number | null;
  truncado: boolean;
}

export interface EtapaDelReporte {
  etapaId: number;
  nombre: string;
  posicion: number;
  tipo: 'normal' | 'ganado' | 'perdido';
  entraron: number;
  pasaron: number;
  tasa: number | null;
  salidasSinEntrada: number;
  medianaHoras: number | null;
}

export interface EmbudoReporte {
  periodo: PeriodoReporte;
  etapas: EtapaDelReporte[];
  truncado: boolean;
}

export interface ConteoDePerdida {
  clave: string;
  negocios: number;
  porMoneda: Record<string, number>;
}

export interface PerdidasReporte {
  periodo: PeriodoReporte;
  total: number;
  sinMotivo: number;
  porMotivo: ConteoDePerdida[];
  porEtapa: ConteoDePerdida[];
  truncado: boolean;
}

export interface PuntoDeSerie {
  inicio: string;
  centavos: number;
  negocios: number;
}

export interface SerieDeMoneda {
  moneda: string;
  puntos: PuntoDeSerie[];
}

export interface SerieReporte {
  periodo: PeriodoReporte;
  granularidad: 'dia' | 'semana' | 'mes';
  monedas: SerieDeMoneda[];
  truncado: boolean;
}

// porcentaje escribe una tasa 0..1. null -> "—", porque no hay dato.
export function porcentaje(tasa: number | null): string {
  if (tasa === null) return '—';
  return `${Math.round(tasa * 100)}%`;
}

// duracion pasa horas a algo que se lee: "3 h", "2 d 4 h", "45 min".
export function duracion(horas: number | null): string {
  if (horas === null) return '—';
  if (horas < 1) return `${Math.round(horas * 60)} min`;
  if (horas < 48) return `${Math.round(horas)} h`;
  const dias = Math.floor(horas / 24);
  const resto = Math.round(horas - dias * 24);
  return resto === 0 ? `${dias} d` : `${dias} d ${resto} h`;
}
