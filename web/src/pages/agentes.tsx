import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Bot,
  Brain,
  Check,
  Play,
  Plus,
  RotateCcw,
  Trash2,
  Users,
} from '../components/icons';
import { Button, Field, Input, Loading, Notice } from '../components/ui';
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
import './agentes.css';

// Los agentes de IA.
//
// Una lista de agentes y, al lado, el editor del que está abierto. El editor
// trabaja sobre un borrador: guardar crea una versión nueva y publicar la
// hace viva. Nunca se edita una versión ya publicada.

type Pestana =
  | 'prompt'
  | 'modelo'
  | 'herramientas'
  | 'habilidades'
  | 'conocimiento'
  | 'disparadores'
  | 'handoff'
  | 'presupuesto';

interface GastoDeHoy {
  disponible: boolean;
  coste_usd: number;
  tope_usd: number;
  agotado?: boolean;
  nivel?: string;
}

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

interface Borrador {
  prompt: string;
  modelo: string;
  temperatura: number;
  maxPasos: number;
  topeTokens: number;
  topeCosto: number;
  herramientas: string[];
  habilidades: string[];
  disparadores: DisparadoresAgente;
  handoff: HandoffAgente;
  conocimiento: number[];
}

function borradorDe(version: VersionAgente | null): Borrador {
  return {
    prompt: version?.prompt ?? '',
    modelo: version?.modelo ?? '',
    temperatura: version?.temperatura ?? 0.7,
    maxPasos: version?.maxPasos ?? 8,
    topeTokens: version?.topeTokens ?? 0,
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
  const [versionAProbar, setVersionAProbar] = useState<number | null>(null);

  const herramientas = usePageData<{ herramientas: HerramientaCatalogo[] }>('/api/agentes/herramientas');
  const habilidades = usePageData<HabilidadCatalogo[]>('/api/skills');
  const fuentes = usePageData<{ fuentes: FuenteDeConocimiento[] }>('/api/conocimiento/fuentes');
  const modelos = usePageData<ModelsResponse>('/api/models');
  const gasto = usePageData<GastoDeHoy>('/api/agente/gasto');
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
      setBorrador(borradorDe(datos.versiones?.[0] ?? datos.versionPublicada));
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
    setVersionAProbar(null);
  };

  const guardarAgente = async (
    cambio: Partial<Pick<Agente, 'nombre' | 'descripcion' | 'estado' | 'prioridad'>>,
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
      const version = await api<VersionAgente>(`/api/agentes/${seleccion}/versiones`, {
        method: 'POST',
        body: JSON.stringify({
          prompt: borrador.prompt,
          modelo: borrador.modelo,
          temperatura: borrador.temperatura,
          maxPasos: borrador.maxPasos,
          topeTokens: borrador.topeTokens,
          topeCosto: borrador.topeCosto,
          herramientas: borrador.herramientas,
          habilidades: borrador.habilidades,
          conocimiento: borrador.conocimiento,
          disparadores: borrador.disparadores,
          handoff: borrador.handoff,
        }),
      });
      await Promise.all([cargarAgentes(), cargarDetalle(seleccion)]);
      setAviso(`Versión ${version.numero} guardada en borrador. Publica cuando esté lista.`);
    } catch (fallo) {
      setAviso(errorMessage(fallo));
    } finally {
      setGuardando(false);
    }
  };

  const publicar = async (versionId: number) => {
    if (!seleccion) return;
    setGuardando(true);
    setAviso(null);
    try {
      await api(`/api/agentes/${seleccion}/publicar`, {
        method: 'POST',
        body: JSON.stringify({ versionId }),
      });
      await Promise.all([cargarAgentes(), cargarDetalle(seleccion)]);
      setAviso('Publicada. A partir de ahora los chats usan esta versión.');
    } catch (fallo) {
      setAviso(errorMessage(fallo));
    } finally {
      setGuardando(false);
    }
  };

  const volverAtras = async (versionId: number) => {
    if (!seleccion) return;
    setGuardando(true);
    setAviso(null);
    try {
      await api(`/api/agentes/${seleccion}/rollback`, {
        method: 'POST',
        body: JSON.stringify({ versionId }),
      });
      await Promise.all([cargarAgentes(), cargarDetalle(seleccion)]);
      setAviso('Se volvió a esa versión. El historial sigue entero.');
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
      await cargarAgentes();
      setAviso('Agente archivado. Sus conversaciones quedan sin agente.');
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
        body: JSON.stringify({ mensaje, versionId: versionAProbar ?? 0 }),
      });
      setPrueba(datos);
    } catch (fallo) {
      setAviso(errorMessage(fallo));
    } finally {
      setProbando(false);
    }
  };

  const catalogo = herramientas.data?.herramientas ?? [];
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

      {gasto.data?.disponible && gasto.data.tope_usd > 0 && (
        <p className="agente-gasto">
          Gasto de hoy: {gasto.data.coste_usd.toFixed(2)} de {gasto.data.tope_usd.toFixed(2)} USD ·{' '}
          {gasto.data.agotado
            ? 'tope alcanzado, el agente no responde hasta mañana'
            : gasto.data.nivel === 'aviso'
              ? 'pasaste el 80 %: al llegar al tope el agente deja de responder'
              : 'queda margen'}
        </p>
      )}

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
                    <span className="agente-insignia es-apagado">{agente.estado}</span>
                  )}
                </span>
                <span className="agente-fila-datos">
                  <span className="agente-fila-cifras">
                    <Users size={13} aria-hidden="true" /> {agente.asignadas}
                  </span>
                  <span className="agente-fila-cifras">
                    <Brain size={13} aria-hidden="true" /> {agente.turnos}
                  </span>
                  <span className="agente-fila-cifras">
                    {agente.costeMesUSD.toFixed(2)} USD
                  </span>
                </span>
                <span className="agente-fila-version">
                  {agente.versionPublicada
                    ? `Versión ${agente.versionPublicada.numero} en vivo`
                    : 'Sin versión publicada'}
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
                <Button variant="outline" size="sm" onClick={() => void archivar()}>
                  <Trash2 size={15} aria-hidden="true" /> Archivar
                </Button>
              </div>
            </header>

            <nav className="agente-pestanas" role="tablist" aria-label="Configuración del agente">
              {(
                [
                  ['prompt', 'Prompt'],
                  ['modelo', 'Modelo'],
                  ['herramientas', 'Herramientas'],
                  ['habilidades', 'Habilidades'],
                  ['conocimiento', 'Conocimiento'],
                  ['disparadores', 'Disparadores'],
                  ['handoff', 'Handoff'],
                  ['presupuesto', 'Presupuesto'],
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
                    Estas instrucciones van delante de las de Rous. La versión publicada es la que
                    leen los chats.
                  </p>
                </Field>
              )}

              {pestana === 'modelo' && (
                <div className="agente-rejilla">
                  <Field label="Modelo">
                    <select
                      className="input"
                      value={borrador.modelo}
                      onChange={(evento) =>
                        setBorrador({ ...borrador, modelo: evento.target.value })
                      }
                    >
                      <option value="">El que esté elegido en Uso</option>
                      {modelosDisponibles.map((modelo) => (
                        <option key={modelo.id} value={modelo.id}>
                          {modelo.etiqueta}
                        </option>
                      ))}
                    </select>
                  </Field>
                  <Field label="Temperatura">
                    <input
                      className="input"
                      type="number"
                      min={0}
                      max={2}
                      step={0.1}
                      value={borrador.temperatura}
                      onChange={(evento) =>
                        setBorrador({
                          ...borrador,
                          temperatura: Number(evento.target.value),
                        })
                      }
                    />
                  </Field>
                  <Field label="Pasos por turno">
                    <input
                      className="input"
                      type="number"
                      min={1}
                      max={40}
                      value={borrador.maxPasos}
                      onChange={(evento) =>
                        setBorrador({ ...borrador, maxPasos: Number(evento.target.value) })
                      }
                    />
                  </Field>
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
                        <strong>{herramienta.nombre}</strong>
                        <small>{herramienta.descripcion}</small>
                      </span>
                    </label>
                  ))}
                </div>
              )}

              {pestana === 'habilidades' && (
                <div className="agente-lista">
                  <p className="agente-nota">
                    Sin nada marcado el agente ve las 30 guías. Si marcas alguna, solo ve
                    esas: el prompt y la herramienta `skills` respetan la misma lista.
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
                        <strong>{habilidad.name}</strong>
                        <small>{habilidad.description}</small>
                      </span>
                    </label>
                  ))}
                </div>
              )}

              {pestana === 'conocimiento' && (
                <div className="agente-lista">
                  <p className="agente-nota">
                    Sin nada marcado el agente no cita nada. Con fuentes marcadas, el motor busca
                    en ellas lo que se parece a lo que preguntaron y el prompt cita con [K1],
                    [K2]… Solo cuentan las fuentes indexadas.
                  </p>
                  {(fuentes.data?.fuentes ?? []).length === 0 ? (
                    <p className="muted">Todavía no hay fuentes: se cargan en Conocimiento.</p>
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
                              ? `${fuente.fragmentos} fragmentos`
                              : `sin indexar (${fuente.estado})`}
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
                    Los disparadores solo eligen cuando la conversación no tiene agente
                    asignado: si lo asignaste a mano en la bandeja, manda tu elección.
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
                  <Field label="Prioridad (desempate)">
                    <Input
                      type="number"
                      min={0}
                      value={String(detalle?.prioridad ?? 0)}
                      onChange={(evento) =>
                        void guardarAgente({ prioridad: Number(evento.target.value) || 0 })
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
                  <Field label="Lo que dice al pasar el turno">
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
                    <span>Dejar la IA en pausa cuando hace el traspaso</span>
                  </label>
                </div>
              )}

              {pestana === 'presupuesto' && (
                <div className="agente-rejilla">
                  <Field label="Tope de gasto por turno (USD)">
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
                  <Field label="Tope de tokens por turno">
                    <input
                      className="input"
                      type="number"
                      min={0}
                      step={500}
                      value={borrador.topeTokens}
                      onChange={(evento) =>
                        setBorrador({ ...borrador, topeTokens: Number(evento.target.value) })
                      }
                    />
                  </Field>
                  <div className="agente-consumo">
                    <h3>Este mes</h3>
                    <p>
                      {consumo?.turnos ?? 0} turnos · {consumo?.tokens ?? 0} tokens ·{' '}
                      {(consumo?.costeUSD ?? 0).toFixed(4)} USD
                    </p>
                    {(consumo?.turnosFallidos ?? 0) > 0 && (
                      <p className="muted">{consumo?.turnosFallidos} turnos fallaron.</p>
                    )}
                  </div>
                </div>
              )}
            </div>

            <div className="agente-acciones">
              <Button onClick={() => void guardarVersion()} disabled={guardando}>
                <Check size={15} aria-hidden="true" /> Guardar versión
              </Button>
              {detalle.versionPublicada && (
                <Button
                  variant="outline"
                  onClick={() => void publicar(detalle.versionPublicada!.id)}
                  disabled={guardando}
                >
                  Publicar la que está en vivo
                </Button>
              )}
            </div>

            <section className="agente-bloque">
              <h3>Versiones</h3>
              {versiones.length === 0 ? (
                <p className="muted">Este agente todavía no tiene versiones.</p>
              ) : (
                <ul className="agente-versiones">
                  {versiones.map((version) => (
                    <li key={version.id} className="agente-version">
                      <span className="agente-version-cabecera">
                        <strong>Versión {version.numero}</strong>
                        <span className={`agente-version-estado es-${version.estado}`}>
                          {version.estado}
                        </span>
                        <small>{new Date(version.creado).toLocaleString('es-PE')}</small>
                      </span>
                      {version.prompt && (
                        <p className="agente-version-prompt">{version.prompt.slice(0, 160)}</p>
                      )}
                      <span className="agente-version-acciones">
                        <Button
                          variant="outline"
                          size="sm"
                          onClick={() => {
                            setBorrador(borradorDe(version));
                            setVersionAProbar(version.id);
                            setAviso(`Editando la versión ${version.numero} en borrador.`);
                          }}
                        >
                          Copiar al borrador
                        </Button>
                        {version.estado === 'borrador' && (
                          <Button
                            size="sm"
                            onClick={() => void publicar(version.id)}
                            disabled={guardando}
                          >
                            Publicar
                          </Button>
                        )}
                        {version.estado === 'archivada' && (
                          <Button
                            variant="outline"
                            size="sm"
                            onClick={() => void volverAtras(version.id)}
                            disabled={guardando}
                          >
                            <RotateCcw size={14} aria-hidden="true" /> Volver a esta
                          </Button>
                        )}
                      </span>
                    </li>
                  ))}
                </ul>
              )}
            </section>

            <section className="agente-bloque">
              <h3>
                <Play size={16} aria-hidden="true" /> Probar
              </h3>
              <p className="muted">
                Aquí no se manda nada por WhatsApp: solo se ve qué responde.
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
                    {prueba.tokensEntrada + prueba.tokensSalida} tokens ·{' '}
                    {prueba.costeUSD.toFixed(4)} USD · {prueba.vueltas} vueltas
                    {prueba.herramientas.length > 0 &&
                      ` · herramientas: ${prueba.herramientas.join(', ')}`}
                  </p>
                  {prueba.turnoId > 0 && (
                    <p className="muted agente-prueba-guardada">
                      Guardada en Ejecuciones para compararla con otra versión. No cuenta
                      como gasto.
                    </p>
                  )}
                </div>
              )}
            </section>

            <section className="agente-bloque">
              <h3>Ejecuciones</h3>
              {runs.length === 0 ? (
                <p className="muted">Este agente todavía no ha atendido ninguna conversación.</p>
              ) : (
                <ul className="agente-runs">
                  {runs.slice(0, 10).map((run) => (
                    <li key={run.id} className="agente-run">
                      <span className="agente-run-cabecera">
                        <strong>{run.conversacion || 'Chat web'}</strong>
                        <span className={`agente-run-estado es-${run.estado}`}>{run.estado}</span>
                        {run.origen === 'prueba' && (
                          <span className="agente-run-prueba">prueba</span>
                        )}
                        <small>
                          {new Date(run.creado).toLocaleString('es-PE')} · v{run.version} ·{' '}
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
