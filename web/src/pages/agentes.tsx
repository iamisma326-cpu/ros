import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Bot,
  Brain,
  Check,
  Play,
  Plus,
  Trash2,
  Users,
} from '../components/icons';
import { Button, Dialog, DialogContent, DialogDescription, DialogTitle, Field, Input, Loading, Notice } from '../components/ui';
import { PageTitle } from '../components/page-title';
import { api, errorMessage } from '../lib/api';
import { usePageData } from '../hooks/use-page-data';
import type {
  Agente,
  ConsumoAgente,
  DisparadoresAgente,
  HandoffAgente,
  HerramientaCatalogo,
  PruebaAgente,
  RunAgente,
  VersionAgente,
} from '../shared/agentes';
import type { ModelsResponse } from '../shared/models';
import { descripcionDeGuia, tituloDeGuia } from '../shared/guias';
import './agentes.css';

// Los agentes de IA.
//
// Una lista de agentes y, al lado, el editor del que está abierto. El editor
// es sencillo a propósito: se escribe, se aprieta «Guardar cambios» y lo
// guardado pasa a ser lo que usan los chats, sin pasos ni versiones que
// reboten. Atrás queda el cambio anterior, por si hay que volver.

type Pestana =
  | 'prompt'
  | 'modelo'
  | 'herramientas'
  | 'habilidades'
  | 'conocimiento'
  | 'disparadores'
  | 'handoff'
  | 'presupuesto';

interface FuenteDeConocimiento {
  id: number;
  nombre: string;
  estado: string;
  fragmentos: number;
}

/** Una guía del catálogo, tal como la devuelve `/api/skills`. */
interface HabilidadCatalogo {
  name: string;
  description: string;
}

/**
 * Lo que el dueño puede cambiar de un agente.
 *
 * Aquí NO están la temperatura, los pasos por turno ni el tope de tokens: son
 * números que solo un técnico sabría poner bien y que, mal puestos, hacen que
 * el agente hable raro o se corte a media respuesta. El backend los pone solo
 * (0.7 y 8 vueltas), así que el dueño no ve esos campos ni los toca.
 */
interface Borrador {
  prompt: string;
  modelo: string;
  topeCosto: number;
  herramientas: string[];
  habilidades: string[];
  disparadores: DisparadoresAgente;
  handoff: HandoffAgente;
  conocimiento: number[];
}

/**
 * El estado de una conversación, como lo diría una persona.
 *
 * Debajo se guardan los valores de la base (`done`, `failed`…), que aquí solo
 * tenían sentido para el código.
 */
function estadoDeTurno(estado: string): string {
  switch (estado) {
    case 'done':
      return 'Contestada';
    case 'failed':
      return 'Sin respuesta';
    case 'running':
      return 'Contestando';
    case 'queued':
      return 'En cola';
    case 'cancelled':
      return 'Cancelada';
    case 'esperando':
      return 'Esperando';
    default:
      return estado;
  }
}

/**
 * El dinero, como lo lee el dueño.
 *
 * Los céntimos de un modelo se guardan con cuatro decimales: «0.0000 USD»
 * parece un error. Con dos se entiende, y solo si de verdad hay menos de un
 * céntimo se dejan cuatro, para que no se vea un 0.
 */
function dineroEnUsd(cantidad: number): string {
  if (cantidad === 0) return '0 USD';
  if (cantidad < 0.01) return `${cantidad.toFixed(4)} USD`;
  return `${cantidad.toFixed(2)} USD`;
}

/**
 * El estado de un agente, como lo diría una persona.
 *
 * «activo», «pausado», «archivado» son palabras del código; en pantalla van
 * con mayúscula, como las que vería el dueño.
 */
function estadoDeAgente(estado: string): string {
  switch (estado) {
    case 'activo':
      return 'Activo';
    case 'pausado':
      return 'Pausado';
    case 'archivado':
      return 'Archivado';
    default:
      return estado;
  }
}

function borradorDe(version: VersionAgente | null): Borrador {
  return {
    prompt: version?.prompt ?? '',
    modelo: version?.modelo ?? '',
    topeCosto: version?.topeCosto ?? 0,
    herramientas: [...(version?.herramientas ?? [])],
    habilidades: [...(version?.habilidades ?? [])],
    conocimiento: [...(version?.conocimiento ?? [])],
    disparadores: {
      palabrasClave: (version?.disparadores?.palabrasClave as string[] | undefined) ?? [],
      etiquetas: (version?.disparadores?.etiquetas as string[] | undefined) ?? [],
    },
    handoff: {
      palabrasClave: (version?.handoff?.palabrasClave as string[] | undefined) ?? [],
      mensaje: (version?.handoff?.mensaje as string | undefined) ?? '',
      pausarIA: (version?.handoff?.pausarIA as boolean | undefined) ?? false,
    },
  };
}

export function Agentes() {
  // La mascota flotante se aparta: el editor es ancho y la tapaba.
  useEffect(() => {
    document.documentElement.dataset.mascotaOculta = '1';
  }, []);
  const [agentes, setAgentes] = useState<Agente[]>([]);
  const [cargando, setCargando] = useState(true);
  const [detalle, setDetalle] = useState<Agente | null>(null);
  const [versiones, setVersiones] = useState<VersionAgente[]>([]);
  const [seleccion, setSeleccion] = useState<number | null>(null);
  const [pestana, setPestana] = useState<Pestana>('prompt');
  const [borrador, setBorrador] = useState<Borrador>(borradorDe(null));
  const [mensaje, setMensaje] = useState('');
  const [aviso, setAviso] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [guardando, setGuardando] = useState(false);
  const [probando, setProbando] = useState(false);
  const [prueba, setPrueba] = useState<PruebaAgente | null>(null);
  const [nuevoAbierto, setNuevoAbierto] = useState(false);
  const [borrando, setBorrando] = useState(false);

  const herramientas = usePageData<{ herramientas: HerramientaCatalogo[] }>('/api/agentes/herramientas');
  const habilidades = usePageData<HabilidadCatalogo[]>('/api/skills');
  const fuentes = usePageData<{ fuentes: FuenteDeConocimiento[] }>('/api/conocimiento/fuentes');
  const modelos = usePageData<ModelsResponse>('/api/models');
  const [runs, setRuns] = useState<RunAgente[]>([]);
  const [consumo, setConsumo] = useState<ConsumoAgente | null>(null);

  const cargarAgentes = useCallback(async () => {
    try {
      const datos = await api<{ agentes: Agente[] }>('/api/agentes');
      setAgentes(datos.agentes ?? []);
      setError(null);
      // Si no hay nada abierto se abre el primero. La pantalla es lista +
      // detalle: dejarla con el detalle vacío solo adivinaba a lo que había
      // que hacer, y llenaba media pantalla de nada.
      setSeleccion((actual) => actual ?? datos.agentes?.[0]?.id ?? null);
    } catch (fallo) {
      setError(errorMessage(fallo));
    } finally {
      setCargando(false);
    }
  }, []);

  const cargarDetalle = useCallback(async (id: number) => {
    try {
      const datos = await api<Agente>(`/api/agentes/${id}`);
      setDetalle(datos);
      setVersiones(datos.versiones ?? []);
      // El editor se abre con lo que está en uso: eso es lo que el dueño
      // está cambiando.
      setBorrador(borradorDe(datos.versionPublicada ?? datos.versiones?.[0] ?? null));
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  }, []);

  useEffect(() => {
    void cargarAgentes();
  }, [cargarAgentes]);

  useEffect(() => {
    if (seleccion === null) {
      setDetalle(null);
      setVersiones([]);
      setRuns([]);
      setConsumo(null);
      return;
    }
    void cargarDetalle(seleccion);
    void api<{ runs: RunAgente[] }>(`/api/agentes/${seleccion}/runs`)
      .then((datos) => setRuns(datos.runs ?? []))
      .catch(() => setRuns([]));
    void api<ConsumoAgente>(`/api/agentes/${seleccion}/consumo`)
      .then(setConsumo)
      .catch(() => setConsumo(null));
  }, [seleccion, cargarDetalle]);

  const abrirAgente = (id: number) => {
    setSeleccion(id);
    setPrueba(null);
    setMensaje('');
    setAviso(null);
  };

  const guardarAgente = async (
    cambio: Partial<Pick<Agente, 'nombre' | 'descripcion' | 'estado' | 'prioridad' | 'esDefecto'>>,
  ) => {
    if (!seleccion) return;
    setGuardando(true);
    setAviso(null);
    try {
      await api(`/api/agentes/${seleccion}`, {
        method: 'PATCH',
        body: JSON.stringify(cambio),
      });
      await Promise.all([cargarAgentes(), cargarDetalle(seleccion)]);
      setAviso('Guardado.');
    } catch (fallo) {
      setAviso(errorMessage(fallo));
    } finally {
      setGuardando(false);
    }
  };

  const guardarVersion = async () => {
    if (!seleccion) return;
    setGuardando(true);
    setAviso(null);
    try {
      await api<VersionAgente>(`/api/agentes/${seleccion}/versiones`, {
        method: 'POST',
        body: JSON.stringify({
          prompt: borrador.prompt,
          modelo: borrador.modelo,
          // La temperatura y los pasos por turno no se mandan: los pone el
          // backend con valores que ya funcionan. Si los mandáramos, cada
          // versión guardada heredaría los números de la anterior.
          topeCosto: borrador.topeCosto,
          herramientas: borrador.herramientas,
          habilidades: borrador.habilidades,
          conocimiento: borrador.conocimiento,
          disparadores: borrador.disparadores,
          handoff: borrador.handoff,
          // Lo guardado pasa a estar en uso enseguida: no hay un paso más
          // que se pueda olvidar.
          publicar: true,
        }),
      });
      await Promise.all([cargarAgentes(), cargarDetalle(seleccion)]);
      setAviso('Guardado. A partir de ahora los chats usan esto.');
    } catch (fallo) {
      setAviso(errorMessage(fallo));
    } finally {
      setGuardando(false);
    }
  };

  const deshacer = async () => {
    if (!seleccion) return;
    setGuardando(true);
    setAviso(null);
    try {
      await api(`/api/agentes/${seleccion}/deshacer`, {
        method: 'POST',
        body: JSON.stringify({}),
      });
      await Promise.all([cargarAgentes(), cargarDetalle(seleccion)]);
      setAviso('Se volvió al cambio anterior.');
    } catch (fallo) {
      setAviso(errorMessage(fallo));
    } finally {
      setGuardando(false);
    }
  };

  const archivar = async () => {
    if (!seleccion) return;
    setGuardando(true);
    try {
      await api(`/api/agentes/${seleccion}`, { method: 'DELETE' });
      setSeleccion(null);
      setDetalle(null);
      await cargarAgentes();
      setAviso('Agente archivado. Sus conversaciones quedan sin agente.');
    } catch (fallo) {
      setAviso(errorMessage(fallo));
    } finally {
      setGuardando(false);
    }
  };

  // Poner un agente de por defecto: es el que contesta los chats cuando no
  // hay otro asignado.
  const ponerPorDefecto = async () => {
    if (!seleccion) return;
    setGuardando(true);
    setAviso(null);
    try {
      await api(`/api/agentes/${seleccion}`, {
        method: 'PATCH',
        body: JSON.stringify({ esDefecto: true }),
      });
      await Promise.all([cargarAgentes(), cargarDetalle(seleccion)]);
      setAviso('Este agente contesta ahora los chats que no tengan otro asignado.');
    } catch (fallo) {
      setAviso(errorMessage(fallo));
    } finally {
      setGuardando(false);
    }
  };

  // Eliminar borra al agente de verdad. Antes se pregunta: no tiene vuelta
  // atrás.
  const eliminar = async () => {
    if (!seleccion) return;
    setGuardando(true);
    try {
      const respuesta = await api<{ ok: boolean; seCreoOtro?: boolean }>(
        `/api/agentes/${seleccion}/eliminar`,
        {
          method: 'POST',
          body: JSON.stringify({}),
        },
      );
      setBorrando(false);
      setSeleccion(null);
      setDetalle(null);
      await cargarAgentes();
      setAviso(
        respuesta.seCreoOtro
          ? 'Agente eliminado. Como era el único, se creó uno nuevo para que los chats sigan contestando.'
          : 'Agente eliminado.',
      );
    } catch (fallo) {
      setAviso(errorMessage(fallo));
    } finally {
      setGuardando(false);
    }
  };

  const probar = async () => {
    if (!seleccion || !mensaje.trim()) return;
    setProbando(true);
    setAviso(null);
    try {
      const datos = await api<PruebaAgente>(`/api/agentes/${seleccion}/probar`, {
        method: 'POST',
        body: JSON.stringify({ mensaje, prompt: borrador.prompt }),
      });
      setPrueba(datos);
    } catch (fallo) {
      setAviso(errorMessage(fallo));
    } finally {
      setProbando(false);
    }
  };

  const catalogo = herramientas.data?.herramientas ?? [];
  // «Deshacer» solo aparece si de verdad hay algo atrás: la versión que
  // estaba en uso antes del último guardado.
  const puedeDeshacer = useMemo(() => {
    const enUso =
      versiones.find((version) => version.estado === 'publicada')?.numero ??
      detalle?.versionPublicada?.numero ??
      0;
    return versiones.some((version) => version.estado === 'archivada' && version.numero < enUso);
  }, [detalle?.versionPublicada?.numero, versiones]);
  const modelosDisponibles = useMemo(() => {
    const lista: { id: string; etiqueta: string }[] = [];
    for (const conexion of modelos.data?.connections ?? []) {
      for (const modelo of conexion.models ?? []) {
        lista.push({
          id: modelo.id,
          etiqueta: `${conexion.label} · ${modelo.name}`,
        });
      }
    }
    return lista;
  }, [modelos.data]);

  if (cargando) {
    return (
      <section className="content-page secondary-page agentes-page">
        <PageTitle path="/agentes" />
        <Loading label="Cargando los agentes" />
      </section>
    );
  }

  return (
    <section className="content-page secondary-page agentes-page">
      <header className="page-heading secondary-heading">
        <PageTitle path="/agentes" />
        <div className="secondary-heading-actions">
          <Button onClick={() => setNuevoAbierto(true)}>
            <Plus size={16} aria-hidden="true" /> Nuevo agente
          </Button>
        </div>
      </header>

      {error && <Notice kind="error">{error}</Notice>}
      {aviso && <Notice kind="info">{aviso}</Notice>}

      <div className="agentes-zona">
        <aside className="agentes-lista" aria-label="Agentes">
          {agentes.length === 0 ? (
            <p className="muted">Todavía no hay agentes.</p>
          ) : (
            agentes.map((agente) => (
              <button
                key={agente.id}
                type="button"
                className={`agente-fila ${seleccion === agente.id ? 'is-activo' : ''}`}
                onClick={() => abrirAgente(agente.id)}
              >
                <span className="agente-fila-cabecera">
                  <strong>{agente.nombre}</strong>
                  {agente.esDefecto && <span className="agente-insignia">Por defecto</span>}
                  {agente.estado !== 'activo' && (
                    <span className="agente-insignia es-apagado">{estadoDeAgente(agente.estado)}</span>
                  )}
                </span>
                <span className="agente-fila-datos">
                  <span className="agente-fila-cifras" title="Conversaciones que lleva este agente">
                    <Users size={13} aria-hidden="true" /> {agente.asignadas} chats
                  </span>
                  <span className="agente-fila-cifras" title="Respuestas que ha dado este agente">
                    <Brain size={13} aria-hidden="true" /> {agente.turnos} respuestas
                  </span>
                  <span className="agente-fila-cifras" title="Lo que ha gastado este mes">
                    {agente.costeMesUSD.toFixed(2)} USD
                  </span>
                </span>
                <span className="agente-fila-version">
                  {agente.versionPublicada ? 'En uso por los chats' : 'Sin usar todavía'}
                </span>
              </button>
            ))
          )}
        </aside>

        {detalle ? (
          <div className="agentes-editor">
            <header className="agente-editor-cabecera">
              <div>
                <input
                  className="agente-nombre"
                  value={detalle.nombre}
                  aria-label="Nombre del agente"
                  onChange={(evento) =>
                    setDetalle({ ...detalle, nombre: evento.target.value })
                  }
                  onBlur={(evento) => void guardarAgente({ nombre: evento.target.value })}
                />
                <input
                  className="agente-descripcion"
                  value={detalle.descripcion}
                  placeholder="Para qué sirve este agente"
                  aria-label="Descripción del agente"
                  onChange={(evento) =>
                    setDetalle({ ...detalle, descripcion: evento.target.value })
                  }
                  onBlur={(evento) => void guardarAgente({ descripcion: evento.target.value })}
                />
              </div>
              <div className="agente-editor-acciones">
                <select
                  className="input"
                  value={detalle.estado}
                  aria-label="Estado del agente"
                  onChange={(evento) => void guardarAgente({ estado: evento.target.value as Agente['estado'] })}
                >
                  <option value="activo">Activo</option>
                  <option value="pausado">Pausado</option>
                  {detalle.estado === 'archivado' ? (
                    <option value="archivado">Archivado</option>
                  ) : null}
                </select>
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => void guardarAgente({ estado: 'pausado' })}
                  disabled={detalle.estado === 'pausado'}
                >
                  Pausar
                </Button>
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => void guardarAgente({ estado: 'activo' })}
                  disabled={detalle.estado === 'activo'}
                >
                  Reanudar
                </Button>
                {!detalle.esDefecto && (
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => void ponerPorDefecto()}
                    disabled={guardando}
                  >
                    Ponerlo por defecto
                  </Button>
                )}
                {!detalle.esDefecto && (
                  <Button variant="outline" size="sm" onClick={() => void archivar()}>
                    <Trash2 size={15} aria-hidden="true" /> Archivar
                  </Button>
                )}
                <Button variant="destructive" size="sm" onClick={() => setBorrando(true)}>
                  <Trash2 size={15} aria-hidden="true" /> Eliminar
                </Button>
              </div>
              {detalle.esDefecto && (
                <p className="agente-nota">
                  Es el que contesta los chats. Si no lo quieres usar, páusalo; si quieres
                  borrarlo, pon antes otro agente por defecto.
                </p>
              )}
              {detalle.estado === 'archivado' && (
                <p className="agente-nota">
                  Este agente está archivado. Para volver a usarlo, elige «Activo» arriba.
                </p>
              )}
            </header>

            <nav className="agente-pestanas" role="tablist" aria-label="Configuración del agente">
              {(
                [
                  ['prompt', 'Instrucciones'],
                  ['modelo', 'Modelo'],
                  ['herramientas', 'Lo que puede usar'],
                  ['habilidades', 'Guías'],
                  ['conocimiento', 'Lo que puede citar'],
                  ['disparadores', 'Cuándo lo activan'],
                  ['handoff', 'Pasar a una persona'],
                  ['presupuesto', 'Gasto'],
                ] as const
              ).map(([valor, etiqueta]) => (
                <button
                  key={valor}
                  type="button"
                  role="tab"
                  aria-selected={pestana === valor}
                  className={`agente-pestana ${pestana === valor ? 'is-activa' : ''}`}
                  onClick={() => setPestana(valor)}
                >
                  {etiqueta}
                </button>
              ))}
            </nav>

            <div className="agente-pestana-contenido">
              {pestana === 'prompt' && (
                <Field label="Instrucciones del agente">
                  <textarea
                    className="agente-prompt"
                    value={borrador.prompt}
                    placeholder="Cómo habla, qué puede prometer, cuándo se calla…"
                    onChange={(evento) =>
                      setBorrador({ ...borrador, prompt: evento.target.value })
                    }
                  />
                  <p className="muted">
                    Estas instrucciones van delante de las de Rous. Lo que guardes es lo que
                    usarán los chats.
                  </p>
                </Field>
              )}

              {pestana === 'modelo' && (
                <div className="agente-rejilla">
                  <div className="agente-modelo-actual">
                    <strong>Ahora contesta con</strong>
                    <span>
                      {borrador.modelo
                        ? (modelosDisponibles.find((modelo) => modelo.id === borrador.modelo)
                            ?.etiqueta ?? borrador.modelo)
                        : 'el mismo modelo que tengas elegido en Ajustes › Modelos'}
                    </span>
                  </div>
                  <details className="agente-modelo-detalle">
                    <summary>Usar otro modelo</summary>
                    <Field
                      label="Con qué modelo responde"
                      hint="Si no sabes cuál elegir, déjalo como está: el de Ajustes. Aquí salen todos los que hay."
                    >
                      <select
                        className="input"
                        value={borrador.modelo}
                        onChange={(evento) =>
                          setBorrador({ ...borrador, modelo: evento.target.value })
                        }
                      >
                        <option value="">El que esté elegido en Ajustes</option>
                        {modelosDisponibles.map((modelo) => (
                          <option key={modelo.id} value={modelo.id}>
                            {modelo.etiqueta}
                          </option>
                        ))}
                      </select>
                    </Field>
                    <p className="muted">Hay {modelosDisponibles.length} modelos disponibles.</p>
                  </details>
                  <p className="agente-nota">
                    Lo demás del modelo se ajusta solo: el tono con el que contesta, cuántas
                    cosas puede hacer en una respuesta y cuánto texto mira antes de decidir. No
                    hace falta tocar nada de eso.
                  </p>
                </div>
              )}

              {pestana === 'herramientas' && (
                <div className="agente-herramientas">
                  <p className="muted">
                    Si no eliges ninguna, el agente puede usar todas menos las que tienen efecto en
                    el mundo (mandar WhatsApp, agendar, reaccionar, mandar correo).
                  </p>
                  {catalogo.map((herramienta) => (
                    <label key={herramienta.nombre} className="agente-herramienta">
                      <input
                        type="checkbox"
                        checked={borrador.herramientas.includes(herramienta.nombre)}
                        onChange={(evento) => {
                          const marcadas = borrador.herramientas.includes(herramienta.nombre)
                            ? borrador.herramientas.filter((n) => n !== herramienta.nombre)
                            : [...borrador.herramientas, herramienta.nombre];
                          setBorrador({ ...borrador, herramientas: marcadas });
                        }}
                      />
                      <span>
                        <strong>{herramienta.descripcion}</strong>
                        <small>{herramienta.nombre}</small>
                      </span>
                    </label>
                  ))}
                </div>
              )}

              {pestana === 'habilidades' && (
                <div className="agente-lista">
                  <p className="agente-nota">
                    Sin marcar ninguna, el agente tiene todas las guías a mano. Si marcas
                    algunas, solo usará esas y no verá las demás.
                  </p>
                  {(habilidades.data ?? []).map((habilidad) => (
                    <label key={habilidad.name} className="agente-herramienta">
                      <input
                        type="checkbox"
                        checked={borrador.habilidades.includes(habilidad.name)}
                        onChange={(evento) => {
                          const marcadas = borrador.habilidades.includes(habilidad.name)
                            ? borrador.habilidades.filter((n) => n !== habilidad.name)
                            : [...borrador.habilidades, habilidad.name];
                          setBorrador({ ...borrador, habilidades: marcadas });
                        }}
                      />
                      <span>
                        <strong>{tituloDeGuia(habilidad.name)}</strong>
                        <small>{descripcionDeGuia(habilidad.description)}</small>
                      </span>
                    </label>
                  ))}
                </div>
              )}

              {pestana === 'conocimiento' && (
                <div className="agente-lista">
                  <p className="agente-nota">
                    Sin marcar ninguna, el agente contesta de memoria y no cita nada. Con una
                    fuente marcada, busca en ella lo que se parece a lo que le preguntaron y
                    te enseña de dónde lo sacó. Solo cuentan las que ya están preparadas.
                  </p>
                  {(fuentes.data?.fuentes ?? []).length === 0 ? (
                    <p className="muted">Todavía no hay fuentes: se cargan en «Lo que sabe».</p>
                  ) : (
                    (fuentes.data?.fuentes ?? []).map((fuente) => (
                      <label key={fuente.id} className="agente-herramienta">
                        <input
                          type="checkbox"
                          disabled={fuente.estado !== 'indexado'}
                          checked={borrador.conocimiento.includes(fuente.id)}
                          onChange={(evento) => {
                            const marcadas = borrador.conocimiento.includes(fuente.id)
                              ? borrador.conocimiento.filter((n) => n !== fuente.id)
                              : [...borrador.conocimiento, fuente.id];
                            setBorrador({ ...borrador, conocimiento: marcadas });
                          }}
                        />
                        <span>
                          <strong>{fuente.nombre}</strong>
                          <small>
                            {fuente.estado === 'indexado'
                              ? `${fuente.fragmentos} parte${fuente.fragmentos === 1 ? '' : 's'}`
                              : fuente.estado === 'error'
                                ? 'no se pudo preparar'
                                : 'falta prepararla'}
                          </small>
                        </span>
                      </label>
                    ))
                  )}
                </div>
              )}

              {pestana === 'disparadores' && (
                <div className="agente-rejilla">
                  <p className="agente-nota">
                    Estas palabras eligen a este agente solo cuando la conversación no tiene
                    uno asignado a mano: si lo elegiste en la bandeja, se respeta tu elección.
                  </p>
                  <Field label="Palabras que lo activan">
                    <Input
                      value={(borrador.disparadores.palabrasClave ?? []).join(', ')}
                      placeholder="precio, catálogo, descuento"
                      onChange={(evento) =>
                        setBorrador({
                          ...borrador,
                          disparadores: {
                            ...borrador.disparadores,
                            palabrasClave: evento.target.value
                              .split(',')
                              .map((p) => p.trim())
                              .filter(Boolean),
                          },
                        })
                      }
                    />
                  </Field>
                  <Field label="Etiquetas que lo activan">
                    <Input
                      value={(borrador.disparadores.etiquetas ?? []).join(', ')}
                      placeholder="mayorista, lima"
                      onChange={(evento) =>
                        setBorrador({
                          ...borrador,
                          disparadores: {
                            ...borrador.disparadores,
                            etiquetas: evento.target.value
                              .split(',')
                              .map((p) => p.trim())
                              .filter(Boolean),
                          },
                        })
                      }
                    />
                  </Field>
                </div>
              )}

              {pestana === 'handoff' && (
                <div className="agente-rejilla">
                  <Field label="Palabras que lo pasan a una persona">
                    <Input
                      value={(borrador.handoff.palabrasClave ?? []).join(', ')}
                      placeholder="hablar con alguien, humano"
                      onChange={(evento) =>
                        setBorrador({
                          ...borrador,
                          handoff: {
                            ...borrador.handoff,
                            palabrasClave: evento.target.value
                              .split(',')
                              .map((p) => p.trim())
                              .filter(Boolean),
                          },
                        })
                      }
                    />
                  </Field>
                  <Field label="Lo que dice cuando le pasa la conversación a alguien">
                    <Input
                      value={borrador.handoff.mensaje ?? ''}
                      placeholder="Te paso con una persona que te oriente."
                      onChange={(evento) =>
                        setBorrador({
                          ...borrador,
                          handoff: { ...borrador.handoff, mensaje: evento.target.value },
                        })
                      }
                    />
                  </Field>
                  <label className="agente-check">
                    <input
                      type="checkbox"
                      checked={borrador.handoff.pausarIA ?? false}
                      onChange={(evento) =>
                        setBorrador({
                          ...borrador,
                          handoff: { ...borrador.handoff, pausarIA: evento.target.checked },
                        })
                      }
                    />
                    <span>Dejar el agente en pausa cuando le pasa la conversación</span>
                  </label>
                </div>
              )}

              {pestana === 'presupuesto' && (
                <div className="agente-rejilla">
                  <Field
                    label="Cuánto puede gastar en una respuesta (USD)"
                    hint="Es un tope de seguridad, no un presupuesto: con 0 no hay tope."
                  >
                    <input
                      className="input"
                      type="number"
                      min={0}
                      step={0.05}
                      value={borrador.topeCosto}
                      onChange={(evento) =>
                        setBorrador({ ...borrador, topeCosto: Number(evento.target.value) })
                      }
                    />
                  </Field>
                  <div className="agente-consumo">
                    <h3>Este mes</h3>
                    <p>
                      {consumo?.turnos ?? 0} respuestas · {dineroEnUsd(consumo?.costeUSD ?? 0)}
                    </p>
                    {(consumo?.turnosFallidos ?? 0) > 0 && (
                      <p className="muted">
                        {consumo?.turnosFallidos} respuestas no se pudieron completar.
                      </p>
                    )}
                  </div>
                </div>
              )}
            </div>

            <div className="agente-acciones">
              <Button onClick={() => void guardarVersion()} disabled={guardando}>
                <Check size={15} aria-hidden="true" /> Guardar cambios
              </Button>
              {puedeDeshacer && (
                <Button
                  variant="outline"
                  title="Vuelve al cambio anterior, como el «deshacer» de un editor de texto."
                  onClick={() => void deshacer()}
                  disabled={guardando}
                >
                  Deshacer el último cambio
                </Button>
              )}
              <span className="muted agente-acciones-nota">
                Lo que guardes es lo que usarán los chats desde ya.
              </span>
            </div>

            <section className="agente-bloque">
              <h3>
                <Play size={16} aria-hidden="true" /> Probar
              </h3>
              <p className="muted">
                Aquí no se manda nada por WhatsApp: solo se ve qué responde.
                Prueba lo que tengas escrito, aunque todavía no lo hayas guardado.
              </p>
              <div className="agente-prueba-entrada">
                <Input
                  value={mensaje}
                  placeholder="Escribe algo como si fuera un cliente"
                  onChange={(evento) => setMensaje(evento.target.value)}
                  onKeyDown={(evento) => {
                    if (evento.key === 'Enter') {
                      evento.preventDefault();
                      void probar();
                    }
                  }}
                />
                <Button onClick={() => void probar()} disabled={probando || !mensaje.trim()}>
                  {probando ? 'Probando…' : 'Probar'}
                </Button>
              </div>
              {prueba && (
                <div className="agente-prueba-respuesta">
                  <p className="agente-prueba-texto">{prueba.respuesta}</p>
                  <p className="muted">
                    {prueba.herramientas.length}{' '}
                    {prueba.herramientas.length === 1 ? 'herramienta' : 'herramientas'} ·{' '}
                    {prueba.costeUSD.toFixed(4)} USD
                  </p>
                  {prueba.turnoId > 0 && (
                    <p className="muted agente-prueba-guardada">
                      Se guarda aparte para que puedas compararla. No cuenta como gasto.
                    </p>
                  )}
                </div>
              )}
            </section>

            <section className="agente-bloque">
              <h3>Últimas conversaciones</h3>
              {runs.length === 0 ? (
                <p className="muted">Este agente todavía no ha atendido ninguna conversación.</p>
              ) : (
                <ul className="agente-runs">
                  {runs.slice(0, 10).map((run) => (
                    <li key={run.id} className="agente-run">
                      <span className="agente-run-cabecera">
                        <strong>{run.conversacion || 'Chat web'}</strong>
                        <span className={`agente-run-estado es-${run.estado}`}>
                          {estadoDeTurno(run.estado)}
                        </span>
                        {run.origen === 'prueba' && (
                          <span className="agente-run-prueba">prueba</span>
                        )}
                        <small>
                          {new Date(run.creado).toLocaleString('es-PE')} ·{' '}
                          {run.origen === 'prueba' ? 'no cuenta como gasto' : `${run.costeUSD.toFixed(4)} USD`}
                        </small>
                      </span>
                      <p className="agente-run-instruccion">{run.instruccion}</p>
                      {run.respuesta && (
                        <p className="agente-run-respuesta">{run.respuesta}</p>
                      )}
                      {run.error && <p className="agente-run-error">{run.error}</p>}
                    </li>
                  ))}
                </ul>
              )}
            </section>
          </div>
        ) : (
          <div className="agentes-editor agentes-editor-vacio">
            <Bot size={32} aria-hidden="true" />
            <p>No hay ningún agente todavía.</p>
            <p className="muted">
              Un agente es el que responde en tu lugar: le escribes cómo debe contestar, qué
              puede consultar y cuándo pasar la conversación a una persona. Crea el primero con
              «Nuevo agente».
            </p>
          </div>
        )}
      </div>

      {nuevoAbierto && (
        <NuevoAgente
          alCerrar={() => setNuevoAbierto(false)}
          alCrear={async (id) => {
            setNuevoAbierto(false);
            await cargarAgentes();
            abrirAgente(id);
          }}
        />
      )}

      <Dialog
        open={borrando}
        onOpenChange={(value) => {
          if (!value && !guardando) setBorrando(false);
        }}
      >
        <DialogContent>
          <DialogTitle>¿Eliminar «{detalle?.nombre}»?</DialogTitle>
          <DialogDescription>
            Se borran sus instrucciones, sus reglas y todo lo que aprendió. Los chats que atendió
            se quedan en la bandeja. Si era el único agente, se crea uno nuevo para que los chats
            sigan contestando. Esto no se puede deshacer.
          </DialogDescription>
          <div className="agente-dialogo-acciones">
            <Button variant="outline" disabled={guardando} onClick={() => setBorrando(false)}>
              Mejor no
            </Button>
            <Button variant="destructive" disabled={guardando} onClick={() => void eliminar()}>
              {guardando ? 'Eliminando…' : 'Eliminar del todo'}
            </Button>
          </div>
        </DialogContent>
      </Dialog>
    </section>
  );
}

function NuevoAgente({
  alCerrar,
  alCrear,
}: {
  alCerrar(): void;
  alCrear(id: number): Promise<void>;
}) {
  const [nombre, setNombre] = useState('');
  const [descripcion, setDescripcion] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [guardando, setGuardando] = useState(false);

  const crear = async () => {
    if (!nombre.trim()) {
      setError('El agente necesita un nombre.');
      return;
    }
    setGuardando(true);
    setError(null);
    try {
      const agente = await api<Agente>('/api/agentes', {
        method: 'POST',
        body: JSON.stringify({ nombre, descripcion }),
      });
      await alCrear(agente.id);
    } catch (fallo) {
      setError(errorMessage(fallo));
      setGuardando(false);
    }
  };

  return (
    <div className="agente-dialogo" role="dialog" aria-modal="true" aria-label="Nuevo agente">
      <div className="agente-dialogo-caja">
        <h2>Nuevo agente</h2>
        <p className="muted">
          Un agente es un nombre y una forma de hablar. Su configuración se guarda en versiones:
          escribes el prompt, lo pruebas y lo publicas.
        </p>
        {error && <Notice kind="error">{error}</Notice>}
        <Field label="Nombre">
          <Input
            value={nombre}
            placeholder="Agente de ventas"
            onChange={(evento) => setNombre(evento.target.value)}
          />
        </Field>
        <Field label="Para qué sirve">
          <Input
            value={descripcion}
            placeholder="Responde precio y stock del catálogo"
            onChange={(evento) => setDescripcion(evento.target.value)}
          />
        </Field>
        <div className="agente-dialogo-acciones">
          <Button onClick={() => void crear()} disabled={guardando}>
            {guardando ? 'Creando…' : 'Crear agente'}
          </Button>
          <Button variant="ghost" onClick={alCerrar}>
            Cancelar
          </Button>
        </div>
      </div>
    </div>
  );
}
