import { useCallback, useEffect, useMemo, useState } from 'react';
import { ArrowLeft, Check, MessageCircle, Plus, Send, X } from '../components/icons';
import { Button, Dialog, DialogContent, DialogTitle, Field, Input, Loading, Notice, Switch } from '../components/ui';
import { api, errorMessage } from '../lib/api';
import { navigate } from '../lib/navigation';
import { formatDateTime } from '../lib/date-format';
import {
  autorDe,
  dinero,
  enlaceDeWhatsApp,
  estadoDeTarea,
  origenDeNegocio,
  tareaVencida,
  type FichaVentas,
  type NegocioVentas,
  type SeguimientoDeVenta,
  type TareaDeVenta,
} from '../shared/ventas';
import {
  estadoDelSeguimiento,
  pasoQueToca,
  proximoLegible,
  ventanaLegible,
  type Secuencia,
} from '../shared/secuencias';

// La ficha completa de un negocio.
//
// Es la pantalla donde uno se sienta a pensar en una venta: que paso, que falta
// y con quien se habla. Todo lo que se ve viene del backend en una sola
// llamada, y las acciones vuelven a pedir la ficha en vez de adivinar el estado
// nuevo: una pantalla que se cree lo que acaba de mandar miente en cuanto dos
// personas (o el agente y uno) tocan lo mismo.

export function NegocioFicha({ id }: { id: string }) {
  const [ficha, setFicha] = useState<FichaVentas | null>(null);
  const [cargando, setCargando] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [nuevaTarea, setNuevaTarea] = useState(false);
  const [perdiendo, setPerdiendo] = useState(false);

  const cargar = useCallback(async () => {
    try {
      const datos = await api<FichaVentas>(`/api/ventas/negocios/${encodeURIComponent(id)}`);
      setFicha(datos);
      setError(null);
    } catch (fallo) {
      setError(errorMessage(fallo));
    } finally {
      setCargando(false);
    }
  }, [id]);

  useEffect(() => {
    setCargando(true);
    void cargar();
  }, [cargar]);

  const negocio = ficha?.negocio;

  return (
    <section className="content-page secondary-page negocio-page">
      <div className="negocio-cabecera">
        <Button variant="ghost" onClick={() => navigate('/ventas')}>
          <ArrowLeft size={16} aria-hidden="true" /> Tablero
        </Button>
        {negocio && (
          <div className="negocio-acciones">
            {negocio.estado === 'abierto' ? (
              <>
                <Button
                  onClick={async () => {
                    await api(`/api/ventas/negocios/${id}/cerrar`, {
                      method: 'POST',
                      body: JSON.stringify({ resultado: 'ganado' }),
                    });
                    void cargar();
                  }}
                >
                  <Check size={16} aria-hidden="true" /> Ganado
                </Button>
                <Button variant="ghost" onClick={() => setPerdiendo(true)}>
                  <X size={16} aria-hidden="true" /> Perdido
                </Button>
              </>
            ) : (
              <span className="negocio-estado" data-estado={negocio.estado}>
                {negocio.estado === 'ganado' ? 'Ganado' : 'Perdido'}
                {negocio.cerradoEn ? ` · ${formatDateTime(negocio.cerradoEn)}` : ''}
              </span>
            )}
          </div>
        )}
      </div>

      {error && <Notice kind="error">{error}</Notice>}
      {cargando && !ficha && <Loading label="Abriendo la ficha" />}

      {ficha && negocio && (
        <>
          <header className="negocio-titulo">
            <h1 className="page-title">{negocio.titulo || 'Sin título'}</h1>
            <div className="negocio-meta">
              <span className="negocio-etapa">{ficha.etapa.nombre}</span>
              <strong>{dinero(negocio.valorCentavos, negocio.moneda)}</strong>
              <span className="negocio-tenue">
                En curso desde el {formatDateTime(negocio.creado)} · {origenDeNegocio(negocio.origen)}
              </span>
            </div>
          </header>

          <ContactoDelNegocio ficha={ficha} />

          <TareasDelNegocio
            tareas={ficha.tareas}
            negocioID={id}
            onCambio={cargar}
            onNueva={() => setNuevaTarea(true)}
          />

          <SeguimientoDelNegocio
            negocio={negocio}
            seguimientos={ficha.seguimientos ?? []}
            onCambio={cargar}
          />

          <section className="negocio-bloque">
            <h2>Qué pasó</h2>
            {ficha.actividades.length === 0 ? (
              <p className="negocio-vacio">Todavía no pasó nada en este negocio.</p>
            ) : (
              <ol className="negocio-timeline">
                {ficha.actividades.map((actividad) => (
                  <li key={actividad.id}>
                    <span className="negocio-timeline-punto" aria-hidden="true" />
                    <div>
                      <strong>{actividad.nombre}</strong>
                      {detalleDeActividad(actividad.payload) && (
                        <span className="negocio-tenue"> {detalleDeActividad(actividad.payload)}</span>
                      )}
                      <div className="negocio-tenue">
                        {formatDateTime(actividad.cuando)}
                        {actividad.autor ? ` · por ${autorDe(actividad.autor)}` : ''}
                      </div>
                    </div>
                  </li>
                ))}
              </ol>
            )}
          </section>

          <PerderDialog
            abierto={perdiendo}
            negocioID={id}
            alCerrar={() => setPerdiendo(false)}
            alPerder={() => {
              setPerdiendo(false);
              void cargar();
            }}
          />

          <NuevaTareaDialog
            abierto={nuevaTarea}
            negocioID={id}
            alCerrar={() => setNuevaTarea(false)}
            alCrear={() => {
              setNuevaTarea(false);
              void cargar();
            }}
          />
        </>
      )}
    </section>
  );
}

// Perder exige motivo. No es burocracia: sin motivo, el reporte de perdidas dice
// "no se sabe" y la proxima venta tropieza con lo mismo.
function PerderDialog({
  abierto,
  negocioID,
  alCerrar,
  alPerder,
}: {
  abierto: boolean;
  negocioID: string;
  alCerrar: () => void;
  alPerder: () => void;
}) {
  const [motivo, setMotivo] = useState('');
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (abierto) {
      setMotivo('');
      setError(null);
    }
  }, [abierto]);

  const perder = async () => {
    if (!motivo.trim()) {
      setError('Sin motivo no se puede cerrar: es lo unico que despues explica el reporte.');
      return;
    }
    try {
      await api(`/api/ventas/negocios/${negocioID}/cerrar`, {
        method: 'POST',
        body: JSON.stringify({ resultado: 'perdido', motivo }),
      });
      alPerder();
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  };

  return (
    <Dialog open={abierto} onOpenChange={(nuevo) => !nuevo && alCerrar()}>
      <DialogContent className="negocio-dialogo">
        <DialogTitle>¿Por qué se perdió?</DialogTitle>
        <Field label="Motivo">
          <Input value={motivo} onChange={(e) => setMotivo(e.target.value)} placeholder="Precio, plazo, se fue con otro…" />
        </Field>
        {error && <Notice kind="error">{error}</Notice>}
        <div className="negocio-dialogo-acciones">
          <Button variant="ghost" onClick={alCerrar}>
            Cancelar
          </Button>
          <Button onClick={() => void perder()} disabled={!motivo.trim()}>
            Cerrar como perdido
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}

function ContactoDelNegocio({ ficha }: { ficha: FichaVentas }) {
  const { contacto } = ficha;
  const enlace = enlaceDeWhatsApp(contacto.numero);
  const nombre = contacto.nombre || contacto.alias || contacto.numero || 'Sin contacto';

  return (
    <section className="negocio-bloque">
      <h2>Con quién</h2>
      {!contacto.jid ? (
        <p className="negocio-vacio">Sin contacto vinculado.</p>
      ) : (
        <>
          <div className="negocio-contacto">
            <div>
              <strong>{nombre}</strong>
              <span className="negocio-tenue">
                {contacto.numero || 'número todavía desconocido'}
              </span>
            </div>
            <div className="negocio-contacto-acciones">
              {enlace ? (
                <a className="negocio-boton" href={enlace} target="_blank" rel="noreferrer">
                  <MessageCircle size={16} aria-hidden="true" /> Abrir WhatsApp
                </a>
              ) : (
                // sin teléfono no hay a dónde saltar: se dice por qué en vez de
                // ofrecer un botón que no hace nada
                <span className="negocio-tenue" title="Ros todavía no conoce el número de este contacto">
                  Sin número para WhatsApp
                </span>
              )}
              <Button variant="ghost" onClick={() => navigate(`/contactos/${encodeURIComponent(contacto.jid)}`)}>
                Ver ficha y conversación
              </Button>
            </div>
          </div>
        </>
      )}
    </section>
  );
}

function TareasDelNegocio({
  tareas,
  negocioID,
  onCambio,
  onNueva,
}: {
  tareas: TareaDeVenta[];
  negocioID: string;
  onCambio: () => Promise<void>;
  onNueva: () => void;
}) {
  const [error, setError] = useState<string | null>(null);
  const abiertas = useMemo(
    () => tareas.filter((t) => t.estado === 'pendiente' || t.estado === 'en-curso'),
    [tareas],
  );
  const cerradas = useMemo(
    () => tareas.filter((t) => t.estado === 'hecha' || t.estado === 'cancelada'),
    [tareas],
  );
  const ahora = new Date();

  const terminar = async (tarea: TareaDeVenta) => {
    setError(null);
    try {
      await api(`/api/tareas/${tarea.id}/terminar`, { method: 'POST' });
      await onCambio();
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  };

  return (
    <section className="negocio-bloque">
      <div className="negocio-bloque-cabecera">
        <h2>Qué falta</h2>
        <Button variant="ghost" onClick={onNueva}>
          <Plus size={16} aria-hidden="true" /> Tarea
        </Button>
      </div>
      {error && <Notice kind="error">{error}</Notice>}

      {abiertas.length === 0 && cerradas.length === 0 && (
        <p className="negocio-vacio">Sin tareas. Si no hay próximo paso, la venta se enfría.</p>
      )}

      {abiertas.length > 0 && (
        <ul className="negocio-tareas">
          {abiertas.map((tarea) => (
            <li key={tarea.id} data-vencida={tareaVencida(tarea, ahora)}>
              <button
                type="button"
                className="negocio-tarea-check"
                onClick={() => void terminar(tarea)}
                aria-label={`Terminar ${tarea.titulo}`}
                title={tarea.recurrencia !== 'ninguna' ? 'Terminar y programar la siguiente' : 'Terminar'}
              >
                <Check size={14} aria-hidden="true" />
              </button>
              <div className="negocio-tarea-texto">
                <strong>{tarea.titulo}</strong>
                {tarea.detalle && <span className="negocio-tenue">{tarea.detalle}</span>}
                <span className="negocio-tenue">
                  {tarea.vence ? `vence ${formatDateTime(tarea.vence)}` : 'sin fecha'}
                  {tarea.recurrencia !== 'ninguna' ? ` · se repite ${tarea.recurrencia}` : ''}
                  {tareaVencida(tarea, ahora) ? ' · vencida' : ''}
                </span>
              </div>
            </li>
          ))}
        </ul>
      )}

      {cerradas.length > 0 && (
        <details className="negocio-cerradas">
          <summary>{cerradas.length} ya hechas</summary>
          <ul className="negocio-tareas">
            {cerradas.map((tarea) => (
              <li key={tarea.id} data-cerrada="true">
                <div className="negocio-tarea-texto">
                  <strong>{tarea.titulo}</strong>
                  <span className="negocio-tenue">
                    {estadoDeTarea(tarea.estado)}
                    {tarea.cerrada ? ` ${formatDateTime(tarea.cerrada)}` : ''}
                  </span>
                </div>
              </li>
            ))}
          </ul>
        </details>
      )}
    </section>
  );
}

// El seguimiento visto desde el negocio: si esta en uno, cuando le toca, y los
// tres botones que el dueno necesita (pausar, reanudar, cancelar). Inscribirlo
// es una eleccion: se pregunta que secuencia, no se elige la primera.
function SeguimientoDelNegocio({
  negocio,
  seguimientos,
  onCambio,
}: {
  negocio: NegocioVentas;
  seguimientos: SeguimientoDeVenta[];
  onCambio: () => Promise<void> | void;
}) {
  const [eligiendo, setEligiendo] = useState(false);
  const [secuencias, setSecuencias] = useState<Secuencia[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!eligiendo || secuencias) return;
    void (async () => {
      try {
        const datos = await api<{ secuencias: Secuencia[] }>('/api/ventas/secuencias');
        setSecuencias(datos.secuencias ?? []);
      } catch (fallo) {
        setError(errorMessage(fallo));
      }
    })();
  }, [eligiendo, secuencias]);

  const accion = async (seguimiento: SeguimientoDeVenta, cual: string) => {
    try {
      await api(`/api/ventas/seguimientos/${seguimiento.id}/${cual}`, { method: 'POST' });
      await onCambio();
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  };

  const inscribir = async (secuenciaID: number) => {
    try {
      await api('/api/ventas/seguimientos', {
        method: 'POST',
        body: JSON.stringify({ negocio: negocio.id, secuencia: secuenciaID }),
      });
      setEligiendo(false);
      await onCambio();
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  };

  const vivas = secuencias?.filter((s) => s.activa) ?? [];

  return (
    <section className="negocio-bloque">
      <div className="negocio-bloque-cabecera">
        <h2>Seguimiento</h2>
        {seguimientos.length === 0 && negocio.estado === 'abierto' && (
          <Button variant="ghost" onClick={() => setEligiendo(true)}>
            <Send size={16} aria-hidden="true" /> Iniciar
          </Button>
        )}
      </div>

      {error && <Notice kind="error">{error}</Notice>}

      {seguimientos.length === 0 ? (
        <p className="negocio-vacio">
          Sin seguimiento. Si el cliente deja de contestar, nadie le va a recordar que está aquí.
        </p>
      ) : (
        <ul className="negocio-seguimientos">
          {seguimientos.map((seguimiento) => {
            const estado = estadoDelSeguimiento(seguimiento);
            return (
              <li key={seguimiento.id}>
                <div>
                  <strong>{seguimiento.secuencia?.nombre ?? 'Seguimiento'}</strong>
                  <span className="negocio-tenue-inline"> · {estado.texto}</span>
                  <div className="negocio-tenue">
                    {seguimiento.estado === 'activa' && seguimiento.proximoEnvio
                      ? `próximo el ${proximoLegible(seguimiento.proximoEnvio)}`
                      : seguimiento.estado === 'pausada'
                        ? 'en pausa'
                        : 'detenido'}
                  </div>
                </div>
                <div className="negocio-acciones">
                  {seguimiento.estado === 'activa' && (
                    <Button variant="ghost" onClick={() => void accion(seguimiento, 'pausar')}>
                      Pausar
                    </Button>
                  )}
                  {seguimiento.estado === 'pausada' && (
                    <Button variant="ghost" onClick={() => void accion(seguimiento, 'reanudar')}>
                      Reanudar
                    </Button>
                  )}
                  <Button variant="ghost" onClick={() => void accion(seguimiento, 'cancelar')}>
                    <X size={14} aria-hidden="true" /> Quitar
                  </Button>
                </div>
              </li>
            );
          })}
        </ul>
      )}

      <Dialog open={eligiendo} onOpenChange={(abierto) => !abierto && setEligiendo(false)}>
        <DialogContent className="negocio-dialogo">
          <DialogTitle>Iniciar seguimiento</DialogTitle>
          {secuencias === null ? (
            <Loading label="Cargando secuencias" />
          ) : vivas.length === 0 ? (
            <Notice kind="info">
              No hay ninguna secuencia encendida. Se crean y se encienden en Clientes → Seguimiento.
            </Notice>
          ) : (
            <ul className="negocio-secuencias">
              {vivas.map((secuencia) => (
                <li key={secuencia.id}>
                  <div>
                    <strong>{secuencia.nombre}</strong>
                    <div className="negocio-tenue">
                      {secuencia.pasos.length} pasos · {ventanaLegible(secuencia)}
                    </div>
                    <div className="negocio-tenue">
                      {pasoQueToca(secuencia, 0)?.texto ?? 'sin pasos'}
                    </div>
                  </div>
                  <Button onClick={() => void inscribir(secuencia.id)}>Elegir</Button>
                </li>
              ))}
            </ul>
          )}
          <div className="negocio-dialogo-acciones">
            <Button variant="ghost" onClick={() => setEligiendo(false)}>
              Cancelar
            </Button>
          </div>
        </DialogContent>
      </Dialog>
    </section>
  );
}

function NuevaTareaDialog({
  abierto,
  negocioID,
  alCerrar,
  alCrear,
}: {
  abierto: boolean;
  negocioID: string;
  alCerrar: () => void;
  alCrear: () => void;
}) {
  const [titulo, setTitulo] = useState('');
  const [detalle, setDetalle] = useState('');
  const [vence, setVence] = useState(manana());
  const [repetir, setRepetir] = useState<'ninguna' | 'diaria' | 'semanal' | 'mensual'>('ninguna');
  const [error, setError] = useState<string | null>(null);
  const [guardando, setGuardando] = useState(false);

  useEffect(() => {
    if (!abierto) return;
    setTitulo('');
    setDetalle('');
    setVence(manana());
    setRepetir('ninguna');
    setError(null);
  }, [abierto]);

  const guardar = async () => {
    if (!titulo.trim()) {
      setError('La tarea necesita un título.');
      return;
    }
    setGuardando(true);
    try {
      await api('/api/tareas', {
        method: 'POST',
        body: JSON.stringify({
          titulo,
          detalle,
          vence,
          recurrencia: repetir,
          negocio: negocioID,
        }),
      });
      alCrear();
    } catch (fallo) {
      setError(errorMessage(fallo));
    } finally {
      setGuardando(false);
    }
  };

  return (
    <Dialog open={abierto} onOpenChange={(nuevo) => !nuevo && alCerrar()}>
      <DialogContent className="negocio-dialogo">
        <DialogTitle>Nueva tarea</DialogTitle>
        <Field label="Qué hay que hacer">
          <Input value={titulo} onChange={(e) => setTitulo(e.target.value)} placeholder="Llamar para cerrar el precio" />
        </Field>
        <Field label="Detalle" hint="opcional">
          <Input value={detalle} onChange={(e) => setDetalle(e.target.value)} />
        </Field>
        <Field label="Para cuándo" hint="se puede dejar vacío">
          <Input type="date" value={vence} onChange={(e) => setVence(e.target.value)} />
        </Field>
        <div className="negocio-dialogo-fila">
          {/* el switch no pinta hijos: la etiqueta va fuera y con aria-label,
              si no queda un control sin nombre para el lector de pantalla */}
          <Switch
            aria-label="Se repite"
            checked={repetir !== 'ninguna'}
            onCheckedChange={(v) => setRepetir(v ? 'semanal' : 'ninguna')}
          />
          <span>Se repite</span>
          {repetir !== 'ninguna' && (
            <select
              className="negocio-select"
              value={repetir}
              onChange={(e) => setRepetir(e.target.value as typeof repetir)}
            >
              <option value="diaria">cada día</option>
              <option value="semanal">cada semana</option>
              <option value="mensual">cada mes</option>
            </select>
          )}
        </div>
        {repetir !== 'ninguna' && !vence && (
          <Notice kind="info">
            Una tarea que se repite necesita fecha: sin fecha no hay desde cuándo contar.
          </Notice>
        )}
        {error && <Notice kind="error">{error}</Notice>}
        <div className="negocio-dialogo-acciones">
          <Button variant="ghost" onClick={alCerrar}>
            Cancelar
          </Button>
          <Button onClick={() => void guardar()} disabled={guardando || (repetir !== 'ninguna' && !vence)}>
            {guardando ? 'Guardando…' : 'Crear tarea'}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}

// manana devuelve AAAA-MM-DD del día siguiente: el vencimiento por defecto de
// una tarea de venta es mañana, no hoy. Una tarea que nace vencida no se hace
// nunca.
function manana(): string {
  const fecha = new Date();
  fecha.setDate(fecha.getDate() + 1);
  const mes = String(fecha.getMonth() + 1).padStart(2, '0');
  const dia = String(fecha.getDate()).padStart(2, '0');
  return `${fecha.getFullYear()}-${mes}-${dia}`;
}

function detalleDeActividad(payload: Record<string, unknown>): string {
  if (!payload) return '';
  const desde = payload.desde ?? payload.de_etapa ?? payload.etapa_anterior;
  const hasta = payload.hasta ?? payload.a_etapa ?? payload.etapa;
  if (desde && hasta) return `${desde} → ${hasta}`;
  const nota = payload.nota ?? payload.texto ?? payload.motivo;
  return typeof nota === 'string' ? nota : '';
}

export type { NegocioVentas };
