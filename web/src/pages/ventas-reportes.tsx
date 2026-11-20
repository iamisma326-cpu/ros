import { useCallback, useEffect, useMemo, useState } from 'react';
import { ArrowLeft, ChartColumn, Download } from '../components/icons';
import { Button, Field, Input, Loading, Notice } from '../components/ui';
import { api, apiResponse, errorMessage } from '../lib/api';
import { navigate } from '../lib/navigation';
import { money } from '../lib/money';
import { dinero } from '../shared/ventas';
import {
  duracion,
  porcentaje,
  type EmbudoReporte,
  type EtapaDelReporte,
  type PerdidasReporte,
  type ResumenReporte,
  type SerieDeMoneda,
  type SerieReporte,
} from '../shared/reportes';

// La pantalla de reportes.
//
// Todo lo que se ve aqui viene calculado del backend: esta pantalla no suma
// nada. Si sumara por su cuenta, tendria su propia version de la verdad y el dia
// que no cuadrara con la base nadie sabria cual creer.
//
// Los "sin datos" se escriben "—". Un cero donde no hay informacion es una
// mentira pequena que se descubre tarde.

type Preset = '7d' | '30d' | 'mes' | 'mes-pasado';

const PRESETS: { clave: Preset; etiqueta: string }[] = [
  { clave: '7d', etiqueta: 'Últimos 7 días' },
  { clave: '30d', etiqueta: 'Últimos 30 días' },
  { clave: 'mes', etiqueta: 'Este mes' },
  { clave: 'mes-pasado', etiqueta: 'Mes pasado' },
];

function iso(fecha: Date): string {
  const anio = fecha.getFullYear();
  const mes = String(fecha.getMonth() + 1).padStart(2, '0');
  const dia = String(fecha.getDate()).padStart(2, '0');
  return `${anio}-${mes}-${dia}`;
}

function rangoDelPreset(preset: Preset): { desde: string; hasta: string } {
  const hoy = new Date();
  switch (preset) {
    case '7d': {
      const desde = new Date(hoy);
      desde.setDate(desde.getDate() - 6);
      return { desde: iso(desde), hasta: iso(hoy) };
    }
    case 'mes': {
      // el primer dia del mes y hoy: pedir el mes entero incluiria dias que
      // todavia no pasaron
      return { desde: iso(new Date(hoy.getFullYear(), hoy.getMonth(), 1)), hasta: iso(hoy) };
    }
    case 'mes-pasado': {
      const primero = new Date(hoy.getFullYear(), hoy.getMonth() - 1, 1);
      const ultimo = new Date(hoy.getFullYear(), hoy.getMonth(), 0);
      return { desde: iso(primero), hasta: iso(ultimo) };
    }
    default: {
      const desde = new Date(hoy);
      desde.setDate(desde.getDate() - 29);
      return { desde: iso(desde), hasta: iso(hoy) };
    }
  }
}

export function VentasReportes() {
  const [preset, setPreset] = useState<Preset>('30d');
  const inicial = useMemo(() => rangoDelPreset('30d'), []);
  const [desde, setDesde] = useState(inicial.desde);
  const [hasta, setHasta] = useState(inicial.hasta);

  const [resumen, setResumen] = useState<ResumenReporte | null>(null);
  const [embudo, setEmbudo] = useState<EmbudoReporte | null>(null);
  const [perdidas, setPerdidas] = useState<PerdidasReporte | null>(null);
  const [serie, setSerie] = useState<SerieReporte | null>(null);
  const [cargando, setCargando] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const consulta = `desde=${desde}&hasta=${hasta}`;

  const cargar = useCallback(async () => {
    setCargando(true);
    try {
      const [r, e, p, s] = await Promise.all([
        api<ResumenReporte>(`/api/ventas/reportes/resumen?${consulta}`),
        api<EmbudoReporte>(`/api/ventas/reportes/embudo?${consulta}`),
        api<PerdidasReporte>(`/api/ventas/reportes/perdidas?${consulta}`),
        api<SerieReporte>(`/api/ventas/reportes/serie?${consulta}&granularidad=dia`),
      ]);
      setResumen(r);
      setEmbudo(e);
      setPerdidas(p);
      setSerie(s);
      setError(null);
    } catch (fallo) {
      setError(errorMessage(fallo));
    } finally {
      setCargando(false);
    }
  }, [consulta]);

  useEffect(() => {
    void cargar();
  }, [cargar]);

  const elegirPreset = (clave: Preset) => {
    setPreset(clave);
    const rango = rangoDelPreset(clave);
    setDesde(rango.desde);
    setHasta(rango.hasta);
  };

  const descargar = async () => {
    setError(null);
    try {
      const respuesta = await apiResponse(`/api/ventas/reportes/ventas.csv?${consulta}`);
      if (!respuesta.ok) throw new Error(await respuesta.text());
      const blob = await respuesta.blob();
      const url = URL.createObjectURL(blob);
      const enlace = document.createElement('a');
      enlace.href = url;
      enlace.download = `ventas-${desde}_${hasta}.csv`;
      enlace.click();
      URL.revokeObjectURL(url);
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  };

  const moneda = resumen?.ventas.moneda ?? 'PEN';
  const serieAMostrar = serie?.monedas.find((linea) => linea.moneda === moneda) ?? serie?.monedas[0];

  return (
    <section className="content-page secondary-page reportes-page">
      <div className="reportes-cabecera">
        <div>
          <h1 className="page-title">Reportes</h1>
          <p className="reportes-resumen">
            {resumen ? `${resumen.periodo.desde.slice(0, 10)} → ${finInclusivo(resumen.periodo.hasta)}` : ''}
          </p>
        </div>
        <div className="reportes-acciones">
          <Button variant="ghost" onClick={() => navigate('/ventas')}>
            <ArrowLeft size={16} aria-hidden="true" /> Tablero
          </Button>
          <Button variant="ghost" onClick={() => void descargar()}>
            <Download size={16} aria-hidden="true" /> CSV
          </Button>
        </div>
      </div>

      <div className="reportes-filtros">
        {PRESETS.map((opcion) => (
          <button
            key={opcion.clave}
            type="button"
            className="reportes-preset"
            data-activo={preset === opcion.clave}
            onClick={() => elegirPreset(opcion.clave)}
          >
            {opcion.etiqueta}
          </button>
        ))}
        <div className="reportes-fechas">
          <Field label="Desde">
            <Input
              type="date"
              value={desde}
              onChange={(evento) => {
                setPreset('30d');
                setDesde(evento.target.value);
              }}
            />
          </Field>
          <Field label="Hasta">
            <Input
              type="date"
              value={hasta}
              onChange={(evento) => {
                setPreset('30d');
                setHasta(evento.target.value);
              }}
            />
          </Field>
        </div>
      </div>

      {error && <Notice kind="error">{error}</Notice>}

      {cargando && !resumen ? (
        <Loading label="Calculando los reportes" />
      ) : !resumen ? (
        <Notice kind="info">Todavía no hay datos para este periodo.</Notice>
      ) : (
        <>
          <div className="reportes-kpis">
            <Kpi
              titulo="Vendido"
              valor={dinero(resumen.ventas.centavos, moneda)}
              pie={`${resumen.ventas.negocios} ${resumen.ventas.negocios === 1 ? 'venta' : 'ventas'}`}
            />
            <Kpi
              titulo="Ticket promedio"
              valor={resumen.ticketPromedio === null ? '—' : dinero(resumen.ticketPromedio, moneda)}
              pie={resumen.ticketPromedio === null ? 'sin ventas con precio' : 'solo las que tienen precio'}
            />
            <Kpi
              titulo="Sin precio"
              valor={String(resumen.negociosSinValor)}
              pie={resumen.negociosSinValor === 1 ? 'negocio ganado sin valor' : 'negocios ganados sin valor'}
            />
            <Kpi
              titulo="Perdidas"
              valor={String(perdidas?.total ?? 0)}
              pie={perdidas && perdidas.sinMotivo > 0 ? `${perdidas.sinMotivo} sin motivo` : 'todas con motivo'}
            />
          </div>

          {resumen.ventas.porMoneda.length > 1 && (
            <section className="reportes-bloque">
              <h2>Por moneda</h2>
              <p className="reportes-nota">
                Cada moneda va en su línea. Sumarlas daría un número que no existe en ninguna.
              </p>
              <ul className="reportes-lista">
                {resumen.ventas.porMoneda.map((linea) => (
                  <li key={linea.moneda}>
                    <span>{linea.moneda}</span>
                    <strong>{dinero(linea.centavos, linea.moneda)}</strong>
                    <span className="reportes-tenue">{linea.negocios} negocios</span>
                  </li>
                ))}
              </ul>
            </section>
          )}

          <Declaraciones resumen={resumen} />

          <section className="reportes-bloque">
            <h2>
              <ChartColumn size={16} aria-hidden="true" /> Ventas por día
            </h2>
            {!serieAMostrar ? (
              <p className="reportes-vacio">No se cerró ninguna venta en el periodo.</p>
            ) : (
              <GraficoDeSerie linea={serieAMostrar} />
            )}
          </section>

          <section className="reportes-bloque">
            <h2>Embudo</h2>
            <p className="reportes-nota">
              «Entraron» son los que llegaron a la etapa en el periodo. «Pasaron» son los que
              después avanzaron. La tasa nunca pasa de 100% porque el numerador sale del
              denominador.
            </p>
            <table className="reportes-tabla">
              <thead>
                <tr>
                  <th>Etapa</th>
                  <th>Entraron</th>
                  <th>Pasaron</th>
                  <th>Tasa</th>
                  <th>Tiempo típico</th>
                  <th>Salieron sin entrar en el periodo</th>
                </tr>
              </thead>
              <tbody>
                {embudo?.etapas.map((etapa) => (
                  <FilaDelEmbudo key={etapa.etapaId} etapa={etapa} maximo={maximoDe(embudo.etapas)} />
                ))}
              </tbody>
            </table>
          </section>

          <section className="reportes-bloque">
            <h2>Por qué se perdió</h2>
            {!perdidas || perdidas.total === 0 ? (
              <p className="reportes-vacio">No se perdió ningún negocio en el periodo.</p>
            ) : (
              <div className="reportes-dos-columnas">
                <div>
                  <h3>Motivo</h3>
                  <ul className="reportes-lista">
                    {perdidas.porMotivo.map((conteo) => (
                      <li key={conteo.clave}>
                        <span>{conteo.clave}</span>
                        <strong>{conteo.negocios}</strong>
                        <span className="reportes-tenue">{montosDe(conteo.porMoneda)}</span>
                      </li>
                    ))}
                  </ul>
                </div>
                <div>
                  <h3>Etapa de salida</h3>
                  <ul className="reportes-lista">
                    {perdidas.porEtapa.map((conteo) => (
                      <li key={conteo.clave}>
                        <span>{conteo.clave}</span>
                        <strong>{conteo.negocios}</strong>
                        <span className="reportes-tenue">{montosDe(conteo.porMoneda)}</span>
                      </li>
                    ))}
                  </ul>
                </div>
              </div>
            )}
          </section>
        </>
      )}
    </section>
  );
}

function finInclusivo(hasta: string): string {
  // el intervalo es semiabierto: se resta un segundo (no un día) para mostrar el
  // último día que de verdad puede tener datos
  return iso(new Date(new Date(hasta).getTime() - 1000));
}

function Kpi({ titulo, valor, pie }: { titulo: string; valor: string; pie: string }) {
  return (
    <div className="reportes-kpi">
      <span className="reportes-kpi-titulo">{titulo}</span>
      <strong className="reportes-kpi-valor">{valor}</strong>
      <span className="reportes-kpi-pie">{pie}</span>
    </div>
  );
}

function Declaraciones({ resumen }: { resumen: ResumenReporte }) {
  const lineas: string[] = [];
  if (resumen.excluidos.sinFechaDeCierre > 0) {
    lineas.push(
      `${resumen.excluidos.sinFechaDeCierre} ${resumen.excluidos.sinFechaDeCierre === 1 ? 'negocio ganado quedó fuera' : 'negocios ganados quedaron fuera'} por no tener fecha de cierre.`,
    );
  }
  if (resumen.excluidos.otraMoneda > 0) {
    lineas.push(
      `${resumen.excluidos.otraMoneda} en otra moneda: no se sumaron a ${resumen.ventas.moneda}.`,
    );
  }
  if (resumen.truncado) {
    lineas.push('Hay más negocios de los que se pudieron leer: los totales son un piso, no el total.');
  }
  if (lineas.length === 0) return null;
  return (
    <Notice kind="info">
      {lineas.map((linea) => (
        <span key={linea} className="reportes-declaracion">
          {linea}
        </span>
      ))}
    </Notice>
  );
}

function maximoDe(etapas: EtapaDelReporte[]): number {
  return etapas.reduce((maximo, etapa) => Math.max(maximo, etapa.entraron), 0);
}

function FilaDelEmbudo({ etapa, maximo }: { etapa: EtapaDelReporte; maximo: number }) {
  const ancho = maximo > 0 ? Math.round((etapa.entraron / maximo) * 100) : 0;
  return (
    <tr data-tipo={etapa.tipo}>
      <td>
        <span className="reportes-etapa">
          <span className="reportes-etapa-barra" style={{ width: `${ancho}%` }} aria-hidden="true" />
          <span className="reportes-etapa-nombre">{etapa.nombre}</span>
        </span>
      </td>
      <td>{etapa.entraron}</td>
      <td>{etapa.pasaron}</td>
      <td>{etapa.tipo === 'normal' ? porcentaje(etapa.tasa) : '—'}</td>
      <td>{duracion(etapa.medianaHoras)}</td>
      <td className={etapa.salidasSinEntrada > 0 ? 'reportes-aviso' : undefined}>
        {etapa.salidasSinEntrada > 0 ? etapa.salidasSinEntrada : '—'}
      </td>
    </tr>
  );
}

function GraficoDeSerie({ linea }: { linea: SerieDeMoneda }) {
  const maximo = linea.puntos.reduce((max, punto) => Math.max(max, punto.centavos), 0);
  const ancho = 720;
  const alto = 140;
  const paso = linea.puntos.length > 0 ? ancho / linea.puntos.length : ancho;

  return (
    <div className="reportes-grafico">
      <svg viewBox={`0 0 ${ancho} ${alto}`} role="img" aria-label="Ventas por día">
        {linea.puntos.map((punto, indice) => {
          const proporcion = maximo > 0 ? punto.centavos / maximo : 0;
          const altura = Math.max(proporcion * (alto - 24), punto.centavos > 0 ? 3 : 1);
          return (
            <rect
              key={punto.inicio}
              x={indice * paso + paso * 0.15}
              y={alto - 18 - altura}
              width={Math.max(paso * 0.7, 1)}
              height={altura}
              className="reportes-barra"
              data-vacia={punto.centavos === 0}
            >
              <title>
                {punto.inicio.slice(0, 10)}: {money(punto.centavos / 100, linea.moneda)} (
                {punto.negocios})
              </title>
            </rect>
          );
        })}
      </svg>
      <p className="reportes-nota">
        Cada barra es un día, incluidos los que quedaron en cero: un gráfico que salta los días
        parados une dos puntos e inventa una tendencia.
      </p>
    </div>
  );
}

function montosDe(porMoneda: Record<string, number>): string {
  const lineas = Object.entries(porMoneda)
    .filter(([, centavos]) => centavos > 0)
    .map(([moneda, centavos]) => dinero(centavos, moneda));
  return lineas.length === 0 ? 'sin valor' : lineas.join(' · ');
}
