import { useCallback, useEffect, useMemo, useState } from 'react';
import { ArrowLeft, Plus, Users, X } from '../components/icons';
import {
  Button,
  Checkbox,
  Dialog,
  DialogContent,
  DialogTitle,
  Field,
  Input,
  Loading,
  Notice,
} from '../components/ui';
import { api, errorMessage } from '../lib/api';
import { navigate } from '../lib/navigation';
import {
  avanceDeLaCampania,
  duracionDeLaCampania,
  estadoDeLaCampania,
  estadoDelDestinatario,
  marcadoresDeUnaPlantilla,
  motivoLegible,
  type Campania,
  type DestinatarioDeCampania,
  type FiltrosDeCampania,
  type PreviaDeCampania,
} from '../shared/campanias';
import type { EmbudoVentas } from '../shared/ventas';

// Las campanias: el unico sitio de Ros donde un texto sale a mucha gente.
//
// La pantalla esta escrita para que el error se vea ANTES de mandar: primero se
// elige a quien, despues la previa dice a cuantos les llega y a quien deja
// fuera, y solo entonces se arranca. Crear una campania no manda nada, y eso se
// dice en voz alta porque es la duda razonable.

interface BorradorDeCampania {
  nombre: string;
  plantilla: string;
  /** 0 = campaña de texto libre: solo llega a quien escribió en las 24 h. */
  plantillaWaId: number;
  variablesWa: string;
  porMinuto: number;
  etapas: number[];
  dias: number;
  contactos: string;
}

const BORRADOR_VACIO: BorradorDeCampania = {
  nombre: '',
  plantilla: '',
  plantillaWaId: 0,
  variablesWa: '',
  porMinuto: 6,
  etapas: [],
  dias: 0,
  contactos: '',
};

function filtrosDelBorrador(borrador: BorradorDeCampania): FiltrosDeCampania {
  const contactos = borrador.contactos
    .split(/[\n,]/)
    .map((valor) => valor.trim())
    .filter(Boolean);
  const filtros: FiltrosDeCampania = {};
  if (borrador.etapas.length > 0) filtros.etapas = borrador.etapas;
  if (borrador.dias > 0) filtros.dias = borrador.dias;
  if (contactos.length > 0) filtros.contactos = contactos;
  return filtros;
}

function borradorDe(campania: Campania): BorradorDeCampania {
  return {
    nombre: campania.nombre,
    plantilla: campania.plantilla,
    plantillaWaId: campania.plantillaWaId ?? 0,
    variablesWa: (campania.variablesWa ?? []).join(', '),
    porMinuto: campania.porMinuto,
    etapas: campania.filtros.etapas ?? [],
    dias: campania.filtros.dias ?? 0,
    contactos: (campania.filtros.contactos ?? []).join('\n'),
  };
}

export function VentasCampanias() {
  const [campanias, setCampanias] = useState<Campania[] | null>(null);
  const [etapas, setEtapas] = useState<{ id: number; nombre: string }[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [editando, setEditando] = useState<Campania | 'nueva' | null>(null);
  const [previaDe, setPreviaDe] = useState<{ id: string; previa: PreviaDeCampania } | null>(null);
  const [destinatariosDe, setDestinatariosDe] = useState<{
    id: string;
    filas: DestinatarioDeCampania[];
  } | null>(null);
  const [ultimaPrevia, setUltimaPrevia] = useState<{ nombre: string; previa: PreviaDeCampania } | null>(
    null,
  );

  const cargar = useCallback(async () => {
    try {
      const [lista, embudos] = await Promise.all([
        api<{ campanias: Campania[] }>('/api/ventas/campanias'),
        api<{ embudos: EmbudoVentas[] }>('/api/ventas/embudos'),
      ]);
      setCampanias(lista.campanias ?? []);
      const embudo = (embudos.embudos ?? []).find((e) => e.porDefecto) ?? embudos.embudos?.[0];
      setEtapas((embudo?.etapas ?? []).filter((e) => !e.archivada).map((e) => ({ id: e.id, nombre: e.nombre })));
      setError(null);
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  }, []);

  useEffect(() => {
    void cargar();
  }, [cargar]);

  // mientras hay algo enviando, la pantalla se refresca sola. El motor pausa la
  // campania cuando el numero se cae, y el dueno tiene que verlo sin apretar
  // nada: una campania que parece seguir enviando cuando ya se paro es peor que
  // un error.
  const hayEnvio = campanias?.some((campania) => campania.estado === 'en_curso') ?? false;
  useEffect(() => {
    if (!hayEnvio) return;
    const cada = window.setInterval(() => {
      void cargar();
    }, 5000);
    return () => window.clearInterval(cada);
  }, [hayEnvio, cargar]);

  const accion = async (campania: Campania, cual: string, cuerpo?: unknown) => {
    try {
      await api(`/api/ventas/campanias/${campania.id}/${cual}`, {
        method: 'POST',
        body: cuerpo === undefined ? undefined : JSON.stringify(cuerpo),
      });
      await cargar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  };

  const preparar = async (campania: Campania) => {
    try {
      const respuesta = await api<{ previa: PreviaDeCampania }>(
        `/api/ventas/campanias/${campania.id}/preparar`,
        { method: 'POST' },
      );
      setUltimaPrevia({ nombre: campania.nombre, previa: respuesta.previa });
      setError(null);
      await cargar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  };

  const verPrevia = async (campania: Campania) => {
    try {
      const respuesta = await api<{ previa: PreviaDeCampania }>('/api/ventas/campanias/previa', {
        method: 'POST',
        body: JSON.stringify({ filtros: campania.filtros, porMinuto: campania.porMinuto }),
      });
      setPreviaDe({ id: campania.id, previa: respuesta.previa });
      setError(null);
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  };

  const verDestinatarios = async (campania: Campania) => {
    try {
      const respuesta = await api<{ destinatarios: DestinatarioDeCampania[] }>(
        `/api/ventas/campanias/${campania.id}/destinatarios`,
      );
      setDestinatariosDe({ id: campania.id, filas: respuesta.destinatarios ?? [] });
      setError(null);
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  };

  return (
    <section className="content-page secondary-page campanias-page">
      <div className="campanias-cabecera">
        <Button variant="ghost" onClick={() => navigate('/ventas')}>
          <ArrowLeft size={16} aria-hidden="true" /> Tablero
        </Button>
        <Button onClick={() => setEditando('nueva')}>
          <Plus size={16} aria-hidden="true" /> Nueva campaña
        </Button>
      </div>

      <header>
        <h1 className="page-title">Campañas</h1>
        <p className="campanias-lead">
          Un texto que sale a mucha gente. Es lo único de Ros que puede perder el número, así que
          primero se ve a quién le llega y a quién se deja fuera, y solo después se arranca. Crear
          una campaña no manda nada.
        </p>
      </header>

      {error && <Notice kind="error">{error}</Notice>}
      {campanias === null && <Loading label="Cargando campañas" />}

      {ultimaPrevia && (
        <Notice kind="info">
          <strong>{ultimaPrevia.nombre}</strong> quedó lista. {textoDeLaPrevia(ultimaPrevia.previa)}
        </Notice>
      )}

      {campanias?.length === 0 && (
        <Notice kind="info">
          Todavía no hay ninguna campaña. Empieza por una pequeña —«clientes que me escribieron esta
          semana»— y mira la previa antes de arrancar.
        </Notice>
      )}

      {campanias?.map((campania) => {
        const estado = estadoDeLaCampania(campania);
        const puedeEditar = campania.estado === 'borrador' || campania.estado === 'listo';
        const avance = avanceDeLaCampania(campania);
        return (
          <article key={campania.id} className="campanias-tarjeta">
            <div className="campanias-tarjeta-cabecera">
              <div>
                <h2>
                  {campania.nombre}
                  <span className="campanias-chip" data-tono={estado.tono}>
                    {estado.texto}
                  </span>
                </h2>
                <p className="campanias-tenue">
                  {campania.cuentas.total} destinatarios · {campania.cuentas.enviados} enviados ·{' '}
                  {campania.cuentas.pendientes} sin enviar · {campania.cuentas.excluidos} excluidos
                  {campania.cuentas.fallidos > 0 && ` · ${campania.cuentas.fallidos} fallidos`}
                </p>
                {campania.estado !== 'borrador' && campania.cuentas.total > 0 && (
                  <div
                    className="campanias-avance"
                    role="progressbar"
                    aria-valuenow={Math.round(avance * 100)}
                    aria-valuemin={0}
                    aria-valuemax={100}
                    aria-label="Avance de la campaña"
                  >
                    <span style={{ width: `${Math.round(avance * 100)}%` }} />
                  </div>
                )}
                {campania.motivoPausa && (
                  <p className="campanias-aviso">{campania.motivoPausa}</p>
                )}
              </div>

              <div className="campanias-tarjeta-acciones">
                {puedeEditar && (
                  <Button variant="ghost" onClick={() => setEditando(campania)}>
                    Editar
                  </Button>
                )}
                {(campania.estado === 'borrador' || campania.estado === 'listo') && (
                  <Button variant="ghost" onClick={() => void verPrevia(campania)}>
                    Ver a quién le llega
                  </Button>
                )}
                {campania.estado === 'borrador' && (
                  <Button onClick={() => void preparar(campania)}>Preparar</Button>
                )}
                {campania.estado === 'listo' && (
                  <Button onClick={() => void accion(campania, 'iniciar')}>Arrancar</Button>
                )}
                {campania.estado === 'en_curso' && (
                  <Button variant="ghost" onClick={() => void accion(campania, 'pausar')}>
                    Pausar
                  </Button>
                )}
                {campania.estado === 'pausado' && (
                  <Button onClick={() => void accion(campania, 'reanudar')}>Reanudar</Button>
                )}
                {(campania.estado === 'en_curso' || campania.estado === 'pausado') && (
                  <Button variant="ghost" onClick={() => void verDestinatarios(campania)}>
                    <Users size={14} aria-hidden="true" /> Destinatarios
                  </Button>
                )}
                {campania.estado !== 'terminado' && campania.estado !== 'cancelado' && (
                  <Button variant="ghost" onClick={() => void accion(campania, 'cancelar')}>
                    <X size={14} aria-hidden="true" /> Cancelar
                  </Button>
                )}
                {(campania.estado === 'terminado' || campania.estado === 'cancelado') && (
                  <Button variant="ghost" onClick={() => void verDestinatarios(campania)}>
                    Ver qué pasó
                  </Button>
                )}
              </div>
            </div>

            <blockquote className="campanias-plantilla">{campania.plantilla}</blockquote>
            <p className="campanias-tenue">
              {descripcionDeFiltros(campania.filtros, etapas)} · a {campania.porMinuto} por minuto
              {campania.cuentas.pendientes > 0 &&
                ` · tarda ${duracionDeLaCampania(campania.cuentas.pendientes, campania.porMinuto)}`}
            </p>

            {previaDe?.id === campania.id && (
              <div className="campanias-previa">
                <Previa previa={previaDe.previa} porMinuto={campania.porMinuto} />
              </div>
            )}

            {destinatariosDe?.id === campania.id && (
              <ul className="campanias-destinatarios">
                {destinatariosDe.filas.length === 0 ? (
                  <li className="campanias-tenue">Todavía no hay destinatarios.</li>
                ) : (
                  destinatariosDe.filas.map((destinatario) => (
                    <li key={destinatario.jid}>
                      <span>{destinatario.nombre || destinatario.jid}</span>
                      <span className="campanias-tenue">
                        {estadoDelDestinatario(destinatario)}
                      </span>
                    </li>
                  ))
                )}
              </ul>
            )}
          </article>
        );
      })}

      <EditorDeCampania
        abierta={editando}
        etapas={etapas}
        alCerrar={() => setEditando(null)}
        alGuardar={() => {
          setEditando(null);
          void cargar();
        }}
      />

      <p className="campanias-pie">
        El agente puede leer las campañas y calcular la previa, pero no puede crearlas, arrancarlas
        ni cancelarlas: ese botón lo aprietas tú.
      </p>
    </section>
  );
}

function descripcionDeFiltros(
  filtros: FiltrosDeCampania,
  etapas: { id: number; nombre: string }[],
): string {
  const partes: string[] = [];
  const nombres = (filtros.etapas ?? [])
    .map((id) => etapas.find((etapa) => etapa.id === id)?.nombre ?? `etapa ${id}`)
    .filter(Boolean);
  if (nombres.length > 0) partes.push(`en ${nombres.join(', ')}`);
  if (filtros.dias && filtros.dias > 0) partes.push(`escribieron en ${filtros.dias} días`);
  if ((filtros.contactos ?? []).length > 0) {
    const cuantos = filtros.contactos?.length ?? 0;
    partes.push(`${cuantos} ${cuantos === 1 ? 'contacto a mano' : 'contactos a mano'}`);
  }
  return partes.length > 0 ? partes.join(' · ') : 'sin filtros: no entra nadie';
}

function textoDeLaPrevia(previa: PreviaDeCampania): string {
  const partes = [`Le llega a ${previa.entran}`];
  if (previa.excluidos > 0) {
    const motivos = Object.entries(previa.porMotivo)
      .map(([motivo, cuantos]) => `${cuantos} ${motivoLegible(motivo)}`)
      .join(', ');
    partes.push(
      previa.excluidos === 1 ? `y queda 1 fuera (${motivos})` : `y quedan ${previa.excluidos} fuera (${motivos})`,
    );
  }
  return `${partes.join(' ')}.`;
}

function Previa({ previa, porMinuto }: { previa: PreviaDeCampania; porMinuto: number }) {
  const motivos = useMemo(() => Object.entries(previa.porMotivo), [previa.porMotivo]);
  return (
    <div>
      <p>
        <strong>Le llega a {previa.entran}</strong>
        {previa.entran > 0 && ` · tarda ${duracionDeLaCampania(previa.entran, porMinuto)} a ${porMinuto} por minuto`}
      </p>
      {previa.excluidos > 0 ? (
        <>
          <p className="campanias-tenue">
            {previa.excluidos === 1 ? 'Queda 1 fuera:' : `Quedan ${previa.excluidos} fuera:`}
          </p>
          <ul className="campanias-motivos">
            {motivos.map(([motivo, cuantos]) => (
              <li key={motivo}>
                <span>{motivoLegible(motivo)}</span>
                <span>{cuantos}</span>
              </li>
            ))}
          </ul>
          {previa.muestra.length > 0 && (
            <p className="campanias-tenue">
              Por ejemplo:{' '}
              {previa.muestra
                .map((m) => `${m.nombre || m.jid} (${motivoLegible(m.motivo)})`)
                .join(', ')}
            </p>
          )}
        </>
      ) : (
        <p className="campanias-tenue">No queda nadie fuera.</p>
      )}
      {previa.faltantes.length > 0 && (
        <p className="campanias-aviso">
          {previa.faltantes.length} de los que escribiste no son contactos conocidos:{' '}
          {previa.faltantes.join(', ')}. No van a recibir nada.
        </p>
      )}
      <p className="campanias-tenue">Esto es la previa: no se envió nada.</p>
    </div>
  );
}

function EditorDeCampania({
  abierta,
  etapas,
  alCerrar,
  alGuardar,
}: {
  abierta: Campania | 'nueva' | null;
  etapas: { id: number; nombre: string }[];
  alCerrar(): void;
  alGuardar(): void;
}) {
  const [borrador, setBorrador] = useState<BorradorDeCampania>(BORRADOR_VACIO);
  const [previa, setPrevia] = useState<PreviaDeCampania | null>(null);
  const [guardando, setGuardando] = useState(false);
  const [error, setError] = useState<string | null>(null);
  // el catálogo de plantillas de Meta: sin él no se puede elegir ninguna
  const [plantillasWA, setPlantillasWA] = useState<
    { id: number; nombre: string; variables: number; estado: string }[]
  >([]);

  useEffect(() => {
    api<{ plantillas: { id: number; nombre: string; variables: number; estado: string }[] }>(
      '/api/plantillas',
    )
      .then((datos) => setPlantillasWA(datos.plantillas ?? []))
      .catch(() => {
        /* sin catálogo se puede seguir con texto libre */
      });
  }, []);

  useEffect(() => {
    if (!abierta) return;
    setError(null);
    setPrevia(null);
    setBorrador(abierta === 'nueva' ? BORRADOR_VACIO : borradorDe(abierta));
  }, [abierta]);

  if (!abierta) return null;

  const marcadores = marcadoresDeUnaPlantilla(borrador.plantilla);
  const marcadoresRaros = marcadores.filter((marcador) => marcador !== 'nombre');
  const filtros = filtrosDelBorrador(borrador);

  const calcularPrevia = async () => {
    setError(null);
    try {
      const respuesta = await api<{ previa: PreviaDeCampania }>('/api/ventas/campanias/previa', {
        method: 'POST',
        body: JSON.stringify({ filtros, porMinuto: borrador.porMinuto }),
      });
      setPrevia(respuesta.previa);
    } catch (fallo) {
      setError(errorMessage(fallo));
      setPrevia(null);
    }
  };

  const guardar = async () => {
    setGuardando(true);
    setError(null);
    try {
      const cuerpo = {
        nombre: borrador.nombre,
        plantilla: borrador.plantilla,
        filtros,
        porMinuto: Number(borrador.porMinuto) || 6,
        plantillaWaId: borrador.plantillaWaId || 0,
        variablesWa: borrador.variablesWa
          .split(',')
          .map((valor) => valor.trim())
          .filter(Boolean),
      };
      if (abierta === 'nueva') {
        await api('/api/ventas/campanias', { method: 'POST', body: JSON.stringify(cuerpo) });
      } else {
        await api(`/api/ventas/campanias/${abierta.id}`, {
          method: 'PATCH',
          body: JSON.stringify(cuerpo),
        });
      }
      alGuardar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    } finally {
      setGuardando(false);
    }
  };

  return (
    <Dialog open onOpenChange={(abierto) => !abierto && alCerrar()}>
      <DialogContent className="campanias-dialogo">
        <DialogTitle>{abierta === 'nueva' ? 'Nueva campaña' : 'Editar campaña'}</DialogTitle>

        <Field label="Nombre">
          <Input
            value={borrador.nombre}
            placeholder="Racks de oficina — liquidación"
            onChange={(e) => setBorrador((actual) => ({ ...actual, nombre: e.target.value }))}
          />
        </Field>

        <Field label="Texto del mensaje">
          <textarea
            className="campanias-textarea"
            rows={4}
            value={borrador.plantilla}
            placeholder="Hola {{nombre}}, nos quedan racks de oficina a mitad de precio. ¿Te paso el detalle?"
            onChange={(e) => setBorrador((actual) => ({ ...actual, plantilla: e.target.value }))}
          />
        </Field>

        {marcadoresRaros.length > 0 ? (
          <Notice kind="error">
            «{marcadoresRaros[0]}» no existe. El único marcador es {'{{nombre}}'}; si lo dejas así, el
            cliente recibe las llaves.
          </Notice>
        ) : (
          marcadores.length === 0 && (
            <p className="campanias-tenue">
              Un mensaje sin {'{{nombre}}'} le llega igual a los cuatrocientos. Con el nombre parece
              escrito para cada uno.
            </p>
          )
        )}

        <fieldset className="campanias-filtros">
          <legend>Plantilla de WhatsApp (opcional)</legend>
          <p className="campanias-tenue">
            Sin plantilla, el mensaje de arriba solo llega a quien te escribió en las últimas 24
            horas: WhatsApp no deja otra cosa. Con plantilla aprobada le llega a todos.
          </p>
          <Field label="Plantilla">
            <select
              className="input"
              value={borrador.plantillaWaId || ''}
              onChange={(evento) => {
                const id = Number(evento.target.value) || 0;
                const plantilla = plantillasWA.find((una) => una.id === id);
                setBorrador((actual) => ({
                  ...actual,
                  plantillaWaId: id,
                  variablesWa: new Array(plantilla?.variables ?? 0).fill('').join(', '),
                }));
              }}
            >
              <option value="">Sin plantilla (texto libre)</option>
              {plantillasWA
                .filter((una) => una.estado !== 'rechazada')
                .map((una) => (
                  <option key={una.id} value={una.id}>
                    {una.nombre}
                  </option>
                ))}
            </select>
          </Field>
          {borrador.plantillaWaId > 0 && (
            <Field label="Variables (separadas por coma)">
              <Input
                value={borrador.variablesWa}
                placeholder="{{nombre}}, A-123"
                onChange={(evento) =>
                  setBorrador((actual) => ({ ...actual, variablesWa: evento.target.value }))
                }
              />
            </Field>
          )}
          {borrador.plantillaWaId > 0 && (
            <p className="campanias-tenue">
              Cada variable admite {'{{nombre}}'} y se rellena por cliente. La plantilla se puede
              enviar fuera de las 24 horas.
            </p>
          )}
        </fieldset>

        <fieldset className="campanias-filtros">
          <legend>A quién le llega</legend>
          <p className="campanias-tenue">
            Los filtros suman: quien cumpla cualquiera de ellos entra. Sin ningún filtro no entra
            nadie —«a todos» es la forma más rápida de perder el número—.
          </p>

          {etapas.length > 0 && (
            <div className="campanias-etapas">
              {etapas.map((etapa) => {
                const marcada = borrador.etapas.includes(etapa.id);
                return (
                  <label key={etapa.id} className="campanias-etapa" data-marcada={marcada}>
                    <Checkbox
                      checked={marcada}
                      onChange={(e) =>
                        setBorrador((actual) => ({
                          ...actual,
                          etapas: e.target.checked
                            ? [...actual.etapas, etapa.id]
                            : actual.etapas.filter((id) => id !== etapa.id),
                        }))
                      }
                    />
                    {etapa.nombre}
                  </label>
                );
              })}
            </div>
          )}

          <div className="campanias-dialogo-fila">
            <Field label="Escribieron en los últimos días">
              <Input
                type="number"
                min={0}
                max={365}
                placeholder="0 = no filtrar"
                value={borrador.dias}
                onChange={(e) =>
                  setBorrador((actual) => ({ ...actual, dias: Number(e.target.value) || 0 }))
                }
              />
            </Field>
            <Field label="Mensajes por minuto">
              <Input
                type="number"
                min={1}
                max={20}
                value={borrador.porMinuto}
                onChange={(e) =>
                  setBorrador((actual) => ({ ...actual, porMinuto: Number(e.target.value) || 6 }))
                }
              />
            </Field>
          </div>

          <Field label="O una lista a mano (un teléfono o jid por línea)">
            <textarea
              className="campanias-textarea"
              rows={2}
              value={borrador.contactos}
              placeholder="+51999888777"
              onChange={(e) => setBorrador((actual) => ({ ...actual, contactos: e.target.value }))}
            />
          </Field>

          <div className="campanias-previa-acciones">
            <Button variant="ghost" onClick={() => void calcularPrevia()}>
              Ver a quién le llega
            </Button>
          </div>

          {previa && (
            <div className="campanias-previa">
              <Previa previa={previa} porMinuto={borrador.porMinuto} />
            </div>
          )}
        </fieldset>

        {error && <Notice kind="error">{error}</Notice>}

        <div className="campanias-dialogo-acciones">
          <Button variant="ghost" onClick={alCerrar}>
            Cancelar
          </Button>
          <Button onClick={() => void guardar()} disabled={guardando}>
            {guardando ? 'Guardando…' : 'Guardar'}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}
