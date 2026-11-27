import { useCallback, useEffect, useMemo, useState } from 'react';
import { ChartColumn, Plus, X } from '../components/icons';
import { Button, Checkbox, Dialog, DialogContent, DialogTitle, Field, Input, Loading, Notice, Switch } from '../components/ui';
import { api, errorMessage } from '../lib/api';
import { navigate } from '../lib/navigation';
import {
  esperaTexto,
  estadoDelSeguimiento,
  pasoQueToca,
  proximoLegible,
  ventanaLegible,
  type PasoSecuencia,
  type Seguimiento,
  type Secuencia,
} from '../shared/secuencias';
import { nombreDeZona } from '../shared/zonas';

// El editor y el tablero del seguimiento.
//
// Dos cosas se ven aqui y por eso estan juntas: que dice cada secuencia y a
// quien le esta hablando ahora mismo. Separarlas dejaria el editor en un lado
// que nadie mira y los seguimientos en otro, y uno de los dos se queda viejo.
//
// La pantalla no decide si un paso se puede cambiar: pregunta y ensena lo que
// dice el backend. Cuando hay seguimientos en curso, la caja de los pasos queda
// de solo lectura y dice por que.

// Los dias se escriben como los dice la gente: «Lun», «Mar»… Una letra suelta
// («L», «M») obliga a adivinar, y entre martes y miercoles es facil equivocarse.
const DIAS: { clave: string; etiqueta: string }[] = [
  { clave: 'lun', etiqueta: 'Lun' },
  { clave: 'mar', etiqueta: 'Mar' },
  { clave: 'mie', etiqueta: 'Mié' },
  { clave: 'jue', etiqueta: 'Jue' },
  { clave: 'vie', etiqueta: 'Vie' },
  { clave: 'sab', etiqueta: 'Sáb' },
  { clave: 'dom', etiqueta: 'Dom' },
];

interface BorradorPaso {
  esperaHoras: number;
  texto: string;
}

interface Borrador {
  nombre: string;
  dias: string[];
  horaInicio: string;
  horaFin: string;
  pasos: BorradorPaso[];
}

function borradorDe(secuencia: Secuencia): Borrador {
  return {
    nombre: secuencia.nombre,
    dias: secuencia.dias,
    horaInicio: secuencia.horaInicio.slice(0, 5),
    horaFin: secuencia.horaFin.slice(0, 5),
    pasos: secuencia.pasos.map((p) => ({ esperaHoras: p.esperaHoras, texto: p.texto })),
  };
}

export function VentasSecuencias() {
  const [secuencias, setSecuencias] = useState<Secuencia[] | null>(null);
  const [seguimientos, setSeguimientos] = useState<Seguimiento[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [editando, setEditando] = useState<Secuencia | 'nueva' | null>(null);

  const cargar = useCallback(async () => {
    try {
      const [lista, activos] = await Promise.all([
        api<{ secuencias: Secuencia[] }>('/api/ventas/secuencias'),
        api<{ seguimientos: Seguimiento[] }>('/api/ventas/seguimientos'),
      ]);
      setSecuencias(lista.secuencias ?? []);
      setSeguimientos(activos.seguimientos ?? []);
      setError(null);
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  }, []);

  useEffect(() => {
    void cargar();
  }, [cargar]);

  // cuantos seguimientos vivos tiene cada secuencia: es lo que decide si sus
  // pasos se pueden tocar
  const enCursoPorSecuencia = useMemo(() => {
    const cuenta = new Map<number, number>();
    for (const seguimiento of seguimientos) {
      cuenta.set(seguimiento.secuenciaId, (cuenta.get(seguimiento.secuenciaId) ?? 0) + 1);
    }
    return cuenta;
  }, [seguimientos]);

  const husoDe = useCallback(
    (secuenciaId: number) => secuencias?.find((s) => s.id === secuenciaId)?.huso,
    [secuencias],
  );

  const alternarActiva = async (secuencia: Secuencia) => {
    try {
      await api(`/api/ventas/secuencias/${secuencia.id}`, {
        method: 'PATCH',
        body: JSON.stringify({ activa: !secuencia.activa }),
      });
      await cargar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  };

  const accion = async (seguimiento: Seguimiento, cual: string, cuerpo?: unknown) => {
    try {
      await api(`/api/ventas/seguimientos/${seguimiento.id}/${cual}`, {
        method: 'POST',
        body: cuerpo === undefined ? undefined : JSON.stringify(cuerpo),
      });
      await cargar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  };

  return (
    <section className="content-page secondary-page secuencias-page">
      <div className="secuencias-cabecera">
        <Button onClick={() => setEditando('nueva')}>
          <Plus size={16} aria-hidden="true" /> Nueva secuencia
        </Button>
      </div>

      <header>
        <h1 className="page-title">Seguimiento</h1>
        <p className="secuencias-lead">
          Mensajes que salen solos si el cliente deja de contestar. Cada paso sale dentro de la
          ventana horaria, y la secuencia se detiene en cuanto el cliente responde.
        </p>
      </header>

      {error && <Notice kind="error">{error}</Notice>}
      {secuencias === null && <Loading label="Cargando secuencias" />}

      {secuencias?.length === 0 && (
        <Notice kind="info">
          Todavía no hay ninguna secuencia. Una de tres pasos —hoy, en dos días, en tres días— ya
          rescata la mitad de las ventas que se enfrían.
        </Notice>
      )}

      {secuencias?.map((secuencia) => {
        const enCurso = enCursoPorSecuencia.get(secuencia.id) ?? 0;
        return (
          <article key={secuencia.id} className="secuencias-tarjeta">
            <div className="secuencias-tarjeta-cabecera">
              <div>
                <h2>
                  {secuencia.nombre}
                  <span className="secuencias-chip" data-activa={secuencia.activa}>
                    {secuencia.activa ? 'encendida' : 'apagada'}
                  </span>
                </h2>
                <p className="secuencias-tenue">
                  {ventanaLegible(secuencia)} · {nombreDeZona(secuencia.huso)}
                  {enCurso > 0 && ` · ${enCurso} en curso`}
                </p>
              </div>
              <div className="secuencias-tarjeta-acciones">
                <label className="secuencias-switch">
                  <Switch
                    aria-label={secuencia.activa ? 'Apagar la secuencia' : 'Encender la secuencia'}
                    checked={secuencia.activa}
                    onCheckedChange={() => void alternarActiva(secuencia)}
                  />
                  <span>{secuencia.activa ? 'Encendida' : 'Apagada'}</span>
                </label>
                <Button variant="ghost" onClick={() => setEditando(secuencia)}>
                  Editar
                </Button>
              </div>
            </div>

            <ol className="secuencias-pasos">
              {secuencia.pasos.map((paso) => (
                <li key={paso.orden}>
                  <span className="secuencias-paso-numero" aria-hidden="true">
                    {paso.orden}
                  </span>
                  <div>
                    <span className="secuencias-tenue">{esperaTexto(paso.esperaHoras)}</span>
                    <p>{paso.texto}</p>
                  </div>
                </li>
              ))}
            </ol>
          </article>
        );
      })}

      <section className="secuencias-seccion">
        <h2>En curso</h2>
        {seguimientos.length === 0 ? (
          <p className="secuencias-vacio">
            Nadie está en seguimiento. Se inscribe desde la ficha de un negocio o pidiéndoselo al
            agente.
          </p>
        ) : (
          <ul className="secuencias-lista">
            {seguimientos.map((seguimiento) => {
              const secuencia = secuencias?.find((s) => s.id === seguimiento.secuenciaId);
              const paso = secuencia ? pasoQueToca(secuencia, seguimiento.pasoActual) : null;
              const estado = estadoDelSeguimiento(seguimiento);
              return (
                <li key={seguimiento.id} className="secuencias-fila">
                  <div className="secuencias-fila-datos">
                    <div>
                      {seguimiento.negocio ? (
                        <button
                          type="button"
                          className="secuencias-enlace"
                          onClick={() => navigate(`/negocios/${seguimiento.negocio?.id}`)}
                        >
                          {seguimiento.negocio.titulo || 'Sin título'}
                        </button>
                      ) : (
                        <strong>Negocio #{seguimiento.negocioId}</strong>
                      )}
                      <span className="secuencias-tenue">
                        {' '}
                        · {seguimiento.secuencia?.nombre ?? 'secuencia'}
                      </span>
                    </div>
                    <div className="secuencias-tenue">
                      {seguimiento.estado === 'terminada' || seguimiento.estado === 'cancelada' ? (
                        estado.texto
                      ) : seguimiento.estado === 'pausada' ? (
                        'pausado'
                      ) : paso ? (
                        <>
                          paso {paso.orden} de {secuencia?.pasos.length ?? '—'} ·{' '}
                          {proximoLegible(seguimiento.proximoEnvio, husoDe(seguimiento.secuenciaId))}
                        </>
                      ) : (
                        'sin pasos'
                      )}
                    </div>
                  </div>
                  <div className="secuencias-fila-acciones">
                    <span className="secuencias-chip" data-tono={estado.tono}>
                      {estado.texto}
                    </span>
                    {seguimiento.estado === 'activa' && (
                      <>
                        <Button variant="ghost" onClick={() => void accion(seguimiento, 'pausar')}>
                          Pausar
                        </Button>
                        <Button
                          variant="ghost"
                          onClick={() => void accion(seguimiento, 'posponer', { horas: 24 })}
                        >
                          Posponer 1 día
                        </Button>
                      </>
                    )}
                    {seguimiento.estado === 'pausada' && (
                      <Button variant="ghost" onClick={() => void accion(seguimiento, 'reanudar')}>
                        Reanudar
                      </Button>
                    )}
                    <Button variant="ghost" onClick={() => void accion(seguimiento, 'saltar')}>
                      Saltar paso
                    </Button>
                    <Button variant="ghost" onClick={() => void accion(seguimiento, 'cancelar')}>
                      <X size={14} aria-hidden="true" /> Cancelar
                    </Button>
                  </div>
                  {seguimiento.ultimoError && (
                    <p className="secuencias-tenue">último error: {seguimiento.ultimoError}</p>
                  )}
                </li>
              );
            })}
          </ul>
        )}
      </section>

      <EditorDeSecuencia
        abierta={editando}
        enCurso={editando && editando !== 'nueva' ? (enCursoPorSecuencia.get(editando.id) ?? 0) : 0}
        alCerrar={() => setEditando(null)}
        alGuardar={() => {
          setEditando(null);
          void cargar();
        }}
      />

      <p className="secuencias-pie">
        <ChartColumn size={14} aria-hidden="true" /> El agente puede leer las secuencias y meter un
        negocio en una, pero no encenderlas ni cambiar sus textos: eso lo decides tú.
      </p>
    </section>
  );
}

function EditorDeSecuencia({
  abierta,
  enCurso,
  alCerrar,
  alGuardar,
}: {
  abierta: Secuencia | 'nueva' | null;
  enCurso: number;
  alCerrar(): void;
  alGuardar(): void;
}) {
  const [borrador, setBorrador] = useState<Borrador>({
    nombre: '',
    dias: ['lun', 'mar', 'mie', 'jue', 'vie'],
    horaInicio: '09:00',
    horaFin: '18:00',
    pasos: [{ esperaHoras: 0, texto: '' }],
  });
  const [guardando, setGuardando] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!abierta) return;
    setError(null);
    setBorrador(
      abierta === 'nueva'
        ? {
            nombre: '',
            dias: ['lun', 'mar', 'mie', 'jue', 'vie'],
            horaInicio: '09:00',
            horaFin: '18:00',
            pasos: [{ esperaHoras: 0, texto: '' }],
          }
        : borradorDe(abierta),
    );
  }, [abierta]);

  if (!abierta) return null;

  const pasosBloqueados = abierta !== 'nueva' && enCurso > 0;

  const cambiarPaso = (indice: number, cambio: Partial<BorradorPaso>) => {
    setBorrador((actual) => ({
      ...actual,
      pasos: actual.pasos.map((paso, i) => (i === indice ? { ...paso, ...cambio } : paso)),
    }));
  };

  const guardar = async () => {
    setGuardando(true);
    setError(null);
    try {
      if (abierta === 'nueva') {
        await api('/api/ventas/secuencias', {
          method: 'POST',
          body: JSON.stringify({
            nombre: borrador.nombre,
            dias: borrador.dias,
            horaInicio: borrador.horaInicio,
            horaFin: borrador.horaFin,
            pasos: borrador.pasos.map((p) => ({
              esperaHoras: Number(p.esperaHoras) || 0,
              texto: p.texto,
            })),
          }),
        });
      } else {
        await api(`/api/ventas/secuencias/${abierta.id}`, {
          method: 'PATCH',
          body: JSON.stringify({
            nombre: borrador.nombre,
            dias: borrador.dias,
            horaInicio: borrador.horaInicio,
            horaFin: borrador.horaFin,
            // los pasos solo viajan si se pueden cambiar: mandarlos con alguien
            // a mitad de camino hace que el backend los rechace y el dueño vea
            // un error aunque solo queria cambiar la hora
            ...(pasosBloqueados
              ? {}
              : {
                  pasos: borrador.pasos.map((p) => ({
                    esperaHoras: Number(p.esperaHoras) || 0,
                    texto: p.texto,
                  })),
                }),
          }),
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
      <DialogContent className="secuencias-dialogo">
        <DialogTitle>{abierta === 'nueva' ? 'Nueva secuencia' : 'Editar secuencia'}</DialogTitle>

        <Field label="Nombre">
          <Input
            value={borrador.nombre}
            placeholder="Seguimiento de 3 días"
            onChange={(e) => setBorrador((actual) => ({ ...actual, nombre: e.target.value }))}
          />
        </Field>

        <div className="secuencias-dialogo-fila">
          <Field label="De">
            <Input
              type="time"
              value={borrador.horaInicio}
              onChange={(e) => setBorrador((actual) => ({ ...actual, horaInicio: e.target.value }))}
            />
          </Field>
          <Field label="A">
            <Input
              type="time"
              value={borrador.horaFin}
              onChange={(e) => setBorrador((actual) => ({ ...actual, horaFin: e.target.value }))}
            />
          </Field>
        </div>

        <fieldset className="secuencias-dias">
          <legend>Días en los que se puede escribir</legend>
          <div>
            {DIAS.map((dia) => {
              const marcado = borrador.dias.includes(dia.clave);
              return (
                <label key={dia.clave} className="secuencias-dia" data-marcado={marcado}>
                  <Checkbox
                    checked={marcado}
                    onChange={(e) =>
                      setBorrador((actual) => ({
                        ...actual,
                        dias: e.target.checked
                          ? [...actual.dias, dia.clave]
                          : actual.dias.filter((d) => d !== dia.clave),
                      }))
                    }
                  />
                  {dia.etiqueta}
                </label>
              );
            })}
          </div>
        </fieldset>

        <div className="secuencias-pasos-editor">
          <div className="secuencias-pasos-cabecera">
            <strong>Pasos</strong>
            {!pasosBloqueados && (
              <Button
                variant="ghost"
                onClick={() =>
                  setBorrador((actual) => ({
                    ...actual,
                    pasos: [...actual.pasos, { esperaHoras: 48, texto: '' }],
                  }))
                }
              >
                <Plus size={14} aria-hidden="true" /> Añadir paso
              </Button>
            )}
          </div>

          {pasosBloqueados && (
            <Notice kind="info">
              Este seguimiento tiene {enCurso} {enCurso === 1 ? 'negocio' : 'negocios'} en curso, así
              que los textos no se pueden cambiar: cambiarle el guion a quien va a mitad de camino
              le mandaría otra cosa de la que empezó a recibir. Puedes cambiar el nombre y la
              ventana, o crear otra secuencia.
            </Notice>
          )}

          {borrador.pasos.map((paso, indice) => (
            <div key={indice} className="secuencias-paso-editor">
              <div className="secuencias-paso-editor-cabecera">
                <span>Paso {indice + 1}</span>
                {indice > 0 && (
                  <label className="secuencias-espera">
                    Espera
                    <Input
                      type="number"
                      min={1}
                      max={1440}
                      value={paso.esperaHoras}
                      disabled={pasosBloqueados}
                      onChange={(e) =>
                        cambiarPaso(indice, { esperaHoras: Number(e.target.value) || 0 })
                      }
                    />
                    horas
                  </label>
                )}
                {indice > 0 && borrador.pasos.length > 1 && !pasosBloqueados && (
                  <Button
                    variant="ghost"
                    onClick={() =>
                      setBorrador((actual) => ({
                        ...actual,
                        pasos: actual.pasos.filter((_, i) => i !== indice),
                      }))
                    }
                  >
                    <X size={14} aria-hidden="true" /> Quitar
                  </Button>
                )}
              </div>
              <textarea
                className="secuencias-textarea"
                rows={2}
                value={paso.texto}
                disabled={pasosBloqueados}
                placeholder="¿Seguimos con la cotización? Cualquier cosa me dices."
                onChange={(e) => cambiarPaso(indice, { texto: e.target.value })}
              />
            </div>
          ))}
        </div>

        {error && <Notice kind="error">{error}</Notice>}

        <div className="secuencias-dialogo-acciones">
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
