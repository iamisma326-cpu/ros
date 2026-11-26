import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  ChartColumn,
  Check,
  LayoutGrid,
  List,
  Megaphone,
  Plus,
  Send,
  Settings,
} from '../components/icons';
import { PageTitle } from '../components/page-title';
import { Button, Dialog, DialogContent, DialogTitle, Field, Input, Loading, Notice } from '../components/ui';
import { usePageData } from '../hooks/use-page-data';
import { api, errorMessage } from '../lib/api';
import { navigate } from '../lib/navigation';
import { formatDateTime } from '../lib/date-format';
import {
  dinero,
  totalesDeColumnas,
  type ActividadVentas,
  type EtapaVentas,
  type FichaVentas,
  type NegocioVentas,
  type TableroVentas,
} from '../shared/ventas';

// El tablero de ventas. Arrastrar y soltar con el API del navegador: no hace
// falta una libreria para mover tarjetas entre columnas.
//
// Las columnas se ordenan por `posicion`, nunca por fecha: ordenar por "creado"
// hace que el tablero cambie cuando alguien reordena a mano.

export function Ventas() {
  const tablero = usePageData<TableroVentas>('/api/ventas/tablero');
  const [error, setError] = useState<string | null>(null);
  const [arrastrando, setArrastrando] = useState<string | null>(null);
  const [sobreEtapa, setSobreEtapa] = useState<number | null>(null);
  const [nuevoAbierto, setNuevoAbierto] = useState(false);
  const [detalle, setDetalle] = useState<string | null>(null);
  const [perder, setPerder] = useState<{ negocio: string; etapaId: number } | null>(null);
  const [ajustesAbiertos, setAjustesAbiertos] = useState(false);
  const [guardando, setGuardando] = useState(false);
  // El embudo se puede ver de dos formas: el tablero para mover tarjetas y la
  // lista para leer y comparar de un vistazo.
  const [vista, setVista] = useState<'tablero' | 'lista'>('tablero');
  const [etapaFiltro, setEtapaFiltro] = useState('');

  const datos = tablero.data;

  const mover = useCallback(
    async (negocio: string, etapa: EtapaVentas) => {
      // perder exige motivo: no se mueve "a ciegas" a la columna de perdidos.
      if (etapa.tipo === 'perdido') {
        setPerder({ negocio, etapaId: etapa.id });
        return;
      }
      setGuardando(true);
      setError(null);
      try {
        await api(`/api/ventas/negocios/${negocio}/mover`, {
          method: 'POST',
          body: JSON.stringify({ etapaId: etapa.id }),
        });
        await tablero.refresh();
      } catch (fallo) {
        setError(errorMessage(fallo));
      } finally {
        setGuardando(false);
      }
    },
    [tablero],
  );

  if (tablero.error) {
    return (
      <section className="content-page secondary-page ventas-page">
        <PageTitle path="/ventas" />
        <Notice kind="error">No se pudo cargar el embudo de ventas.</Notice>
      </section>
    );
  }

  if (!datos) {
    return (
      <section className="content-page secondary-page ventas-page">
        <PageTitle path="/ventas" />
        <Loading label="Cargando el embudo" />
      </section>
    );
  }

  return (
    <section className="content-page secondary-page ventas-page">
      <div className="ventas-cabecera">
        <div>
          <PageTitle path="/ventas" />
          <p className="ventas-resumen">
            {datos.embudo.nombre} · {datos.abiertos} {datos.abiertos === 1 ? 'negocio abierto' : 'negocios abiertos'} ·{' '}
            {datos.embudo.moneda}
          </p>
        </div>
        <div className="ventas-acciones">
          <div className="ventas-vista" role="group" aria-label="Forma de ver el embudo">
            <button
              type="button"
              className={`ventas-vista-boton ${vista === 'tablero' ? 'is-active' : ''}`}
              aria-pressed={vista === 'tablero'}
              onClick={() => setVista('tablero')}
            >
              <LayoutGrid size={16} aria-hidden="true" /> Tablero
            </button>
            <button
              type="button"
              className={`ventas-vista-boton ${vista === 'lista' ? 'is-active' : ''}`}
              aria-pressed={vista === 'lista'}
              onClick={() => setVista('lista')}
            >
              <List size={16} aria-hidden="true" /> Lista
            </button>
          </div>
          <Button onClick={() => setAjustesAbiertos(true)} variant="ghost">
            <Settings size={16} aria-hidden="true" /> Etapas
          </Button>
          <Button variant="ghost" onClick={() => navigate('/ventas/secuencias')}>
            <Send size={16} aria-hidden="true" /> Seguimiento
          </Button>
          <Button variant="ghost" onClick={() => navigate('/ventas/campanias')}>
            <Megaphone size={16} aria-hidden="true" /> Campañas
          </Button>
          <Button variant="ghost" onClick={() => navigate('/ventas/reportes')}>
            <ChartColumn size={16} aria-hidden="true" /> Reportes
          </Button>
          <Button onClick={() => setNuevoAbierto(true)}>
            <Plus size={16} aria-hidden="true" /> Nuevo negocio
          </Button>
        </div>
      </div>

      {error && <Notice kind="error">{error}</Notice>}

      {datos.ocultos > 0 && (
        <Notice kind="info">
          Hay {datos.ocultos} {datos.ocultos === 1 ? 'negocio abierto' : 'negocios abiertos'} en
          etapas archivadas: no se ven en el tablero, pero siguen contando.
        </Notice>
      )}

      {vista === 'lista' && (
        <section className="ventas-lista-zona">
          <div className="ventas-lista-filtros">
            <label className="ventas-lista-filtro">
              <span className="sr-only">Filtrar por etapa</span>
              <select
                className="input"
                value={etapaFiltro}
                onChange={(evento) => setEtapaFiltro(evento.target.value)}
              >
                <option value="">Todas las etapas</option>
                {datos.columnas.map((columna) => (
                  <option key={columna.etapa.id} value={columna.etapa.id}>
                    {columna.etapa.nombre}
                  </option>
                ))}
              </select>
            </label>
          </div>
          <table className="ventas-lista">
            <thead>
              <tr>
                <th scope="col">Negocio</th>
                <th scope="col">Etapa</th>
                <th scope="col">Cliente</th>
                <th scope="col">Monto</th>
                <th scope="col">Estado</th>
              </tr>
            </thead>
            <tbody>
              {datos.columnas
                .flatMap((columna) =>
                  columna.negocios.map((negocio) => ({ negocio, etapa: columna.etapa })),
                )
                .filter((fila) => !etapaFiltro || String(fila.etapa.id) === etapaFiltro)
                .map((fila) => (
                  <tr key={fila.negocio.id}>
                    <td>
                      <button
                        type="button"
                        className="ventas-lista-titulo"
                        onClick={() => setDetalle(fila.negocio.id)}
                      >
                        {fila.negocio.titulo}
                      </button>
                    </td>
                    <td>
                      <span className="ventas-lista-etapa" data-tipo={fila.etapa.tipo}>
                        {fila.etapa.nombre}
                      </span>
                    </td>
                    <td className="ventas-lista-contacto">{fila.negocio.contactoJid}</td>
                    <td className="ventas-lista-monto">
                      {dinero(fila.negocio.valorCentavos, fila.negocio.moneda)}
                    </td>
                    <td className="ventas-lista-estado">{fila.negocio.estado}</td>
                  </tr>
                ))}
            </tbody>
          </table>
          {datos.columnas.every((columna) => !columna.negocios.length) && (
            <p className="muted">No hay negocios en el embudo todavía.</p>
          )}
        </section>
      )}

      {vista === 'tablero' && (
      <div className="ventas-tablero" role="list" aria-label="Negocios por etapa">
        {datos.columnas.map((columna) => (
          <section
            key={columna.etapa.id}
            role="listitem"
            className="ventas-columna"
            data-activa={sobreEtapa === columna.etapa.id}
            data-tipo={columna.etapa.tipo}
            onDragOver={(evento) => {
              evento.preventDefault();
              setSobreEtapa(columna.etapa.id);
            }}
            onDragLeave={() => setSobreEtapa((actual) => (actual === columna.etapa.id ? null : actual))}
            onDrop={(evento) => {
              evento.preventDefault();
              const negocio = evento.dataTransfer.getData('text/plain');
              setSobreEtapa(null);
              setArrastrando(null);
              if (negocio) void mover(negocio, columna.etapa);
            }}
          >
            <header className="ventas-columna-cabecera">
              <h2>
                {columna.etapa.nombre}
                <span className="ventas-cuenta">{columna.abiertos}</span>
              </h2>
              {totalesDeColumnas(columna.totales).map((total) => (
                <span key={total} className="ventas-total">
                  {total}
                </span>
              ))}
            </header>

            <div className="ventas-tarjetas">
              {columna.negocios.map((negocio) => (
                <article
                  key={negocio.id}
                  className="ventas-tarjeta"
                  data-arrastrando={arrastrando === negocio.id}
                  draggable
                  onDragStart={(evento) => {
                    evento.dataTransfer.setData('text/plain', negocio.id);
                    evento.dataTransfer.effectAllowed = 'move';
                    setArrastrando(negocio.id);
                  }}
                  onDragEnd={() => setArrastrando(null)}
                >
                  <button
                    type="button"
                    className="ventas-tarjeta-titulo"
                    onClick={() => setDetalle(negocio.id)}
                  >
                    {negocio.titulo || 'Sin titulo'}
                  </button>
                  <span className="ventas-tarjeta-valor">
                    {negocio.valorCentavos === null
                      ? 'Sin valor'
                      : dinero(negocio.valorCentavos, negocio.moneda)}
                  </span>
                  {negocio.contactoJid && (
                    <span className="ventas-tarjeta-contacto">{nombreCorto(negocio.contactoJid)}</span>
                  )}
                </article>
              ))}
              {columna.abiertos === 0 && <p className="ventas-vacia">Vacia</p>}
            </div>
          </section>
        ))}
      </div>
      )}

      <NuevoNegocioDialog
        abierto={nuevoAbierto}
        moneda={datos.embudo.moneda}
        etapas={datos.columnas.map((columna) => columna.etapa)}
        alCerrar={() => setNuevoAbierto(false)}
        alCrear={async () => {
          setNuevoAbierto(false);
          await tablero.refresh();
        }}
      />

      <DetalleNegocioDialog
        negocio={detalle}
        alCerrar={() => setDetalle(null)}
        alCambiar={async () => {
          await tablero.refresh();
        }}
      />

      <PerderDialog
        datos={perder}
        alCerrar={() => setPerder(null)}
        alGuardar={async (motivo) => {
          if (!perder) return;
          setGuardando(true);
          setError(null);
          try {
            await api(`/api/ventas/negocios/${perder.negocio}/cerrar`, {
              method: 'POST',
              body: JSON.stringify({ resultado: 'perdido', motivo }),
            });
            setPerder(null);
            await tablero.refresh();
          } catch (fallo) {
            setError(errorMessage(fallo));
          } finally {
            setGuardando(false);
          }
        }}
        guardando={guardando}
      />

      <EtapasDialog
        abierto={ajustesAbiertos}
        tablero={datos}
        alCerrar={() => setAjustesAbiertos(false)}
        alGuardar={async () => {
          setAjustesAbiertos(false);
          await tablero.refresh();
        }}
      />
    </section>
  );
}

function nombreCorto(jid: string): string {
  const corte = jid.indexOf('@');
  return corte > 0 ? jid.slice(0, corte) : jid;
}

function NuevoNegocioDialog({
  abierto,
  moneda,
  etapas,
  alCerrar,
  alCrear,
}: {
  abierto: boolean;
  moneda: string;
  etapas: EtapaVentas[];
  alCerrar: () => void;
  alCrear: () => Promise<void>;
}) {
  const [titulo, setTitulo] = useState('');
  const [contacto, setContacto] = useState('');
  const [valor, setValor] = useState('');
  const [etapaId, setEtapaId] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [guardando, setGuardando] = useState(false);

  useEffect(() => {
    if (!abierto) return;
    setTitulo('');
    setContacto('');
    setValor('');
    setEtapaId('');
    setError(null);
  }, [abierto]);

  const enviar = async () => {
    setGuardando(true);
    setError(null);
    try {
      const numero = Number.parseFloat(valor.replace(',', '.'));
      await api('/api/ventas/negocios', {
        method: 'POST',
        body: JSON.stringify({
          titulo,
          contactoJid: contacto.trim(),
          etapaId: etapaId ? Number(etapaId) : 0,
          moneda,
          valorCentavos: Number.isFinite(numero) ? Math.round(numero * 100) : null,
        }),
      });
      await alCrear();
    } catch (fallo) {
      setError(errorMessage(fallo));
    } finally {
      setGuardando(false);
    }
  };

  return (
    <Dialog open={abierto} onOpenChange={(nuevo) => !nuevo && alCerrar()}>
      <DialogContent className="ventas-dialogo">
        <DialogTitle>Nuevo negocio</DialogTitle>
        <form
          className="ventas-formulario"
          onSubmit={(evento) => {
            evento.preventDefault();
            void enviar();
          }}
        >
          <Field label="De que va">
            <Input
              autoFocus
              value={titulo}
              maxLength={200}
              onChange={(evento) => setTitulo(evento.target.value)}
              placeholder="Instalacion de camaras, cotizacion de pintura…"
              required
            />
          </Field>
          <Field label="Contacto" hint="Opcional. El jid del chat: 51987654321@s.whatsapp.net">
            <Input value={contacto} onChange={(evento) => setContacto(evento.target.value)} />
          </Field>
          <div className="ventas-fila">
            <Field label={`Valor (${moneda})`} hint="Vacio = sin valor, que no es lo mismo que cero">
              <Input
                inputMode="decimal"
                value={valor}
                onChange={(evento) => setValor(evento.target.value)}
                placeholder="0.00"
              />
            </Field>
            <Field label="Etapa">
              <select className="input" value={etapaId} onChange={(evento) => setEtapaId(evento.target.value)}>
                <option value="">Entrada (la primera)</option>
                {etapas
                  .filter((etapa) => etapa.tipo !== 'perdido')
                  .map((etapa) => (
                    <option key={etapa.id} value={etapa.id}>
                      {etapa.nombre}
                    </option>
                  ))}
              </select>
            </Field>
          </div>
          {error && <Notice kind="error">{error}</Notice>}

          <div className="ventas-dialogo-acciones">
            <Button type="button" variant="ghost" onClick={alCerrar}>
              Cancelar
            </Button>
            <Button type="submit" disabled={guardando || titulo.trim() === ''}>
              {guardando ? 'Creando…' : 'Crear'}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function DetalleNegocioDialog({
  negocio,
  alCerrar,
  alCambiar,
}: {
  negocio: string | null;
  alCerrar: () => void;
  alCambiar: () => Promise<void>;
}) {
  const [ficha, setFicha] = useState<FichaVentas | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [nota, setNota] = useState('');
  const [cargando, setCargando] = useState(false);

  const cargar = useCallback(async (id: string) => {
    setCargando(true);
    setError(null);
    try {
      setFicha(await api<FichaVentas>(`/api/ventas/negocios/${id}`));
    } catch (fallo) {
      setError(errorMessage(fallo));
    } finally {
      setCargando(false);
    }
  }, []);

  useEffect(() => {
    setFicha(null);
    setNota('');
    if (negocio) void cargar(negocio);
  }, [negocio, cargar]);

  const ejecutar = async (accion: () => Promise<unknown>) => {
    setError(null);
    try {
      await accion();
      if (negocio) await cargar(negocio);
      await alCambiar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  };

  return (
    <Dialog open={Boolean(negocio)} onOpenChange={(abierto) => !abierto && alCerrar()}>
      <DialogContent className="ventas-dialogo ventas-dialogo-ancho">
        <DialogTitle>{ficha?.negocio.titulo || 'Negocio'}</DialogTitle>
        {ficha && (
          <button
            type="button"
            className="ventas-enlace ventas-abrir-ficha"
            onClick={() => navigate(`/negocios/${encodeURIComponent(ficha.negocio.id)}`)}
          >
            Abrir ficha completa →
          </button>
        )}
        {cargando && !ficha ? (
          <Loading label="Cargando el negocio" />
        ) : !ficha ? (
          error && <Notice kind="error">{error}</Notice>
        ) : (
          <div className="ventas-ficha">
            <dl className="ventas-datos">
              <div>
                <dt>Etapa</dt>
                <dd>{ficha.etapa.nombre}</dd>
              </div>
              <div>
                <dt>Valor</dt>
                <dd>{dinero(ficha.negocio.valorCentavos, ficha.negocio.moneda)}</dd>
              </div>
              <div>
                <dt>Contacto</dt>
                <dd>
                  {ficha.contacto.jid ? (
                    <button
                      type="button"
                      className="ventas-enlace"
                      onClick={() => navigate(`/contactos/${encodeURIComponent(ficha.contacto.jid)}`)}
                    >
                      {ficha.contacto.nombre || nombreCorto(ficha.contacto.jid)}
                    </button>
                  ) : (
                    'sin vincular'
                  )}
                </dd>
              </div>
              <div>
                <dt>Creado</dt>
                <dd>{formatDateTime(ficha.negocio.creado)}</dd>
              </div>
            </dl>

            {ficha.negocio.estado === 'abierto' ? (
              <div className="ventas-ficha-acciones">
                <select
                  className="input"
                  aria-label="Mover a otra etapa"
                  value=""
                  onChange={(evento) => {
                    const destino = Number(evento.target.value);
                    if (!destino) return;
                    void ejecutar(() =>
                      api(`/api/ventas/negocios/${ficha.negocio.id}/mover`, {
                        method: 'POST',
                        body: JSON.stringify({ etapaId: destino }),
                      }),
                    );
                  }}
                >
                  <option value="">Mover a…</option>
                  {(ficha.embudo.etapas ?? [])
                    .filter((etapa) => !etapa.archivada && etapa.id !== ficha.etapa.id)
                    .map((etapa) => (
                      <option key={etapa.id} value={etapa.id}>
                        {etapa.nombre}
                      </option>
                    ))}
                </select>
                <Button
                  variant="ghost"
                  onClick={() =>
                    void ejecutar(() =>
                      api(`/api/ventas/negocios/${ficha.negocio.id}/cerrar`, {
                        method: 'POST',
                        body: JSON.stringify({ resultado: 'ganado' }),
                      }),
                    )
                  }
                >
                  <Check size={16} aria-hidden="true" /> Ganado
                </Button>
              </div>
            ) : (
              <p className="ventas-cerrado">
                {ficha.negocio.estado === 'ganado' ? 'Ganado' : 'Perdido'}
                {ficha.negocio.motivoPerdida ? ` · ${ficha.negocio.motivoPerdida}` : ''}
              </p>
            )}

            <form
              className="ventas-nota"
              onSubmit={(evento) => {
                evento.preventDefault();
                if (!nota.trim()) return;
                void ejecutar(async () => {
                  await api(`/api/ventas/negocios/${ficha.negocio.id}/nota`, {
                    method: 'POST',
                    body: JSON.stringify({ texto: nota }),
                  });
                  setNota('');
                });
              }}
            >
              <Input
                value={nota}
                onChange={(evento) => setNota(evento.target.value)}
                placeholder="Anotar algo en la linea de tiempo…"
              />
              <Button type="submit" variant="ghost" disabled={!nota.trim()}>
                Anotar
              </Button>
            </form>

            {error && <Notice kind="error">{error}</Notice>}


            <ol className="ventas-timeline">
              {ficha.actividades.length === 0 && <li className="ventas-vacia">Sin actividad.</li>}
              {ficha.actividades.map((actividad: ActividadVentas) => (
                <li key={actividad.id} data-autor={actividad.autor}>
                  <span className="ventas-timeline-cuando">{formatDateTime(actividad.cuando)}</span>
                  <span className="ventas-timeline-que">{actividad.nombre}</span>
                  {textoDeActividad(actividad) && (
                    <span className="ventas-timeline-detalle">{textoDeActividad(actividad)}</span>
                  )}
                </li>
              ))}
            </ol>
          </div>
        )}
      </DialogContent>
    </Dialog>
  );
}

function textoDeActividad(actividad: ActividadVentas): string {
  const texto = actividad.payload?.texto;
  if (typeof texto === 'string') return texto;
  const motivo = actividad.payload?.motivo;
  if (typeof motivo === 'string') return motivo;
  return '';
}

function PerderDialog({
  datos,
  alCerrar,
  alGuardar,
  guardando,
}: {
  datos: { negocio: string; etapaId: number } | null;
  alCerrar: () => void;
  alGuardar: (motivo: string) => Promise<void>;
  guardando: boolean;
}) {
  const [motivo, setMotivo] = useState('');

  useEffect(() => {
    if (datos) setMotivo('');
  }, [datos]);

  return (
    <Dialog open={Boolean(datos)} onOpenChange={(abierto) => !abierto && alCerrar()}>
      <DialogContent className="ventas-dialogo">
        <DialogTitle>Por que se perdio</DialogTitle>
        <p className="ventas-hint">
          Sin motivo, el reporte de perdidas no sirve: no se puede saber si se perdio por precio
          o por falta de perfil.
        </p>
        <form
          className="ventas-formulario"
          onSubmit={(evento) => {
            evento.preventDefault();
            if (!motivo.trim()) return;
            void alGuardar(motivo.trim());
          }}
        >
          <Field label="Motivo">
            <Input
              autoFocus
              value={motivo}
              onChange={(evento) => setMotivo(evento.target.value)}
              placeholder="Precio, plazo, se fue con la competencia…"
              required
            />
          </Field>
          <div className="ventas-dialogo-acciones">
            <Button type="button" variant="ghost" onClick={alCerrar}>
              Cancelar
            </Button>
            <Button type="submit" disabled={guardando || !motivo.trim()}>
              {guardando ? 'Guardando…' : 'Marcar perdido'}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function EtapasDialog({
  abierto,
  tablero,
  alCerrar,
  alGuardar,
}: {
  abierto: boolean;
  tablero: TableroVentas;
  alCerrar: () => void;
  alGuardar: () => Promise<void>;
}) {
  const etapas = useMemo(
    () => tablero.columnas.map((columna) => columna.etapa),
    [tablero.columnas],
  );
  const [habilitadas, setHabilitadas] = useState<number[]>([]);
  const [nuevaEtapa, setNuevaEtapa] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [guardando, setGuardando] = useState(false);

  useEffect(() => {
    if (!abierto) return;
    const guardadas = tablero.embudo.ajustes?.agente_etapas ?? [];
    setHabilitadas(Array.isArray(guardadas) ? guardadas.map(Number) : []);
    setNuevaEtapa('');
    setError(null);
  }, [abierto, tablero.embudo.ajustes]);

  const alternar = (id: number) => {
    setHabilitadas((actual) =>
      actual.includes(id) ? actual.filter((otra) => otra !== id) : [...actual, id],
    );
  };

  const crear = async () => {
    const nombre = nuevaEtapa.trim();
    if (!nombre) return;
    setGuardando(true);
    setError(null);
    try {
      await api(`/api/ventas/embudos/${tablero.embudo.id}/etapas`, {
        method: 'POST',
        body: JSON.stringify({ nombre }),
      });
      setNuevaEtapa('');
      await alGuardar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    } finally {
      setGuardando(false);
    }
  };

  const guardar = async () => {
    setGuardando(true);
    setError(null);
    try {
      await api(`/api/ventas/embudos/${tablero.embudo.id}`, {
        method: 'PATCH',
        body: JSON.stringify({ agenteEtapas: habilitadas }),
      });
      await alGuardar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    } finally {
      setGuardando(false);
    }
  };

  return (
    <Dialog open={abierto} onOpenChange={(nuevo) => !nuevo && alCerrar()}>
      <DialogContent className="ventas-dialogo">
        <DialogTitle>Etapas y permisos del agente</DialogTitle>
        <p className="ventas-hint">
          Marca en que etapas puede mover negocios Rous ✨. Sin ninguna marcada, puede leer y
          proponer, pero no mueve nada.
        </p>

        <ul className="ventas-etapas">
          {etapas.map((etapa) => (
            <li key={etapa.id}>
              <label>
                <input
                  type="checkbox"
                  checked={habilitadas.includes(etapa.id)}
                  onChange={() => alternar(etapa.id)}
                />
                <span>{etapa.nombre}</span>
                <span className="ventas-etapa-tipo">{etapa.tipo}</span>
              </label>
            </li>
          ))}
        </ul>

        <div className="ventas-fila">
          <Field label="Nueva etapa">
            <Input
              value={nuevaEtapa}
              onChange={(evento) => setNuevaEtapa(evento.target.value)}
              placeholder="Negociacion"
            />
          </Field>
          <Button
            type="button"
            variant="ghost"
            onClick={() => void crear()}
            disabled={guardando || !nuevaEtapa.trim()}
          >
            <Plus size={16} aria-hidden="true" /> Añadir
          </Button>
        </div>

        {error && <Notice kind="error">{error}</Notice>}


        <div className="ventas-dialogo-acciones">
          <Button type="button" variant="ghost" onClick={alCerrar}>
            Cerrar
          </Button>
          <Button type="button" onClick={() => void guardar()} disabled={guardando}>
            {guardando ? 'Guardando…' : 'Guardar permisos'}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}

// Un recordatorio para quien lea el archivo: las operaciones que cambian mucho
// (perder, archivar etapa, quitar permiso) siempre preguntan o dejan rastro en
// la linea de tiempo. Nada de "se perdio solo".
