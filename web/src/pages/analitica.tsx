import { useEffect, useState } from 'react';
import { ChartColumn, MessageCircle, Bot, Briefcase } from '../components/icons';
import { Loading, Notice } from '../components/ui';
import { PageTitle } from '../components/page-title';
import { api, errorMessage } from '../lib/api';
import './analitica.css';

// La analítica: lo que el negocio hizo en los últimos días.
//
// Las gráficas son barras de divs, no una librería: son dos series y un
// tooltip, y una librería de gráficas pesa más que la página entera para
// dibujar veinte rectángulos.

interface DiaDeAnalitica {
  dia: string;
  entrantes: number;
  salientes: number;
  turnos: number;
  fallidos: number;
  coste: number;
}

interface AgenteDeAnalitica {
  nombre: string;
  turnos: number;
  fallidos: number;
  coste: number;
}

interface Resumen {
  dias: DiaDeAnalitica[];
  conversaciones: number;
  conAgente: number;
  pausadas: number;
  casosAbiertos: number;
  casosResueltos: number;
  turnos: number;
  turnosFallidos: number;
  coste: number;
  contactos: number;
  porAgente: AgenteDeAnalitica[] | null;
}

function diaCorto(iso: string): string {
  const [, mes, dia] = iso.split('-');
  return `${dia}/${mes}`;
}

export function Analitica() {
  const [dias, setDias] = useState(14);
  const [resumen, setResumen] = useState<Resumen | null>(null);
  const [cargando, setCargando] = useState(true);
  const [error, setError] = useState('');

  useEffect(() => {
    let vivo = true;
    setCargando(true);
    api<Resumen>(`/api/analitica?dias=${dias}`)
      .then((datos) => {
        if (!vivo) return;
        setResumen(datos);
        setError('');
      })
      .catch((fallo) => {
        if (vivo) setError(errorMessage(fallo));
      })
      .finally(() => {
        if (vivo) setCargando(false);
      });
    return () => {
      vivo = false;
    };
  }, [dias]);

  const maximo = Math.max(
    1,
    ...(resumen?.dias ?? []).map((dia) => Math.max(dia.entrantes, dia.salientes)),
  );

  return (
    <section className="content-page secondary-page pagina analitica">
      <header className="page-heading secondary-heading">
        <PageTitle path="/panel" />
      </header>
      <div className="analitica-cabecera">
        <p className="pagina-bajada">
          Lo que pasó, sin preguntarle al modelo: mensajes, respuestas, pendientes y gasto.
        </p>
        <div className="analitica-rango">
          {[7, 14, 30].map((valor) => (
            <button
              key={valor}
              type="button"
              className={valor === dias ? 'activo' : ''}
              onClick={() => setDias(valor)}
            >
              {valor} días
            </button>
          ))}
        </div>
      </div>

      {error && <Notice kind="error">{error}</Notice>}

      {cargando && !resumen ? (
        <Loading />
      ) : resumen ? (
        <>
          <div className="analitica-tarjetas">
            <article>
              <MessageCircle size={16} aria-hidden="true" />
              <strong>{resumen.conversaciones}</strong>
              <span>
                conversaciones · {resumen.conAgente} con agente · {resumen.pausadas} en pausa
              </span>
            </article>
            <article>
              <Bot size={16} aria-hidden="true" />
              <strong>{resumen.turnos}</strong>
              <span>
                respuestas · {resumen.turnosFallidos} fallidas · {resumen.coste.toFixed(2)} USD
              </span>
            </article>
            <article>
              <Briefcase size={16} aria-hidden="true" />
              <strong>{resumen.casosAbiertos}</strong>
              <span>
                pendientes abiertos · {resumen.casosResueltos} resueltos
              </span>
            </article>
            <article>
              <ChartColumn size={16} aria-hidden="true" />
              <strong>{resumen.contactos}</strong>
              <span>clientes con ficha</span>
            </article>
          </div>

          <article className="analitica-grafica">
            <header>
              <h2>Mensajes por día</h2>
              <span className="analitica-leyenda">
                <i className="entrante" /> entrantes
                <i className="saliente" /> salientes
              </span>
            </header>
            <div className="analitica-barras">
              {resumen.dias.map((dia) => (
                <div key={dia.dia} className="analitica-dia">
                  <div className="analitica-par">
                    <div
                      className="analitica-barra entrante"
                      style={{ height: `${(dia.entrantes / maximo) * 100}%` }}
                      title={`${dia.entrantes} entrantes`}
                    />
                    <div
                      className="analitica-barra saliente"
                      style={{ height: `${(dia.salientes / maximo) * 100}%` }}
                      title={`${dia.salientes} salientes`}
                    />
                  </div>
                  <span>{diaCorto(dia.dia)}</span>
                </div>
              ))}
            </div>
            <p className="analitica-pie">
              Los días sin mensajes aparecen en cero a propósito: si desaparecieran, la gráfica
              sugeriría actividad donde no la hubo.
            </p>
          </article>

          <article className="analitica-grafica">
            <header>
              <h2>Respuestas y gasto por agente</h2>
            </header>
            {(resumen.porAgente ?? []).length === 0 ? (
              <p className="pista">Todavía no hay respuestas en este periodo.</p>
            ) : (
              <table className="analitica-tabla">
                <thead>
                  <tr>
                    <th>Agente</th>
                    <th>Respuestas</th>
                    <th>Sin respuesta</th>
                    <th>Gasto</th>
                  </tr>
                </thead>
                <tbody>
                  {(resumen.porAgente ?? []).map((agente) => (
                    <tr key={agente.nombre}>
                      <td>{agente.nombre}</td>
                      <td>{agente.turnos}</td>
                      <td>{agente.fallidos}</td>
                      <td>{agente.coste.toFixed(2)} USD</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            <p className="analitica-pie">
              Las pruebas del editor no cuentan: no son clientes.
            </p>
          </article>
        </>
      ) : null}
    </section>
  );
}
