import { useEffect, useState } from 'react';
import { Check, Clock, Plus, Route, Trash2 } from '../components/icons';
import { Button, Field, Input, Loading, Notice } from '../components/ui';
import { PageTitle } from '../components/page-title';
import { api, errorMessage } from '../lib/api';
import { usePageData } from '../hooks/use-page-data';
import type { Agente } from '../shared/agentes';
import './enrutadores.css';

// Los enrutadores: reglas que deciden quién atiende un chat.
//
// Una regla tiene condiciones (palabras, etiquetas, franja horaria, días) y un
// destino: un agente o la bandeja de una persona. Las reglas de todos los
// enrutadores activos se evalúan juntas por prioridad; el número más alto gana.

export interface ReglaDeEnrutador {
  id: number;
  enrutadorId: number;
  prioridad: number;
  agenteId: number | null;
  palabrasClave: string[];
  etiquetas: string[];
  desde: string;
  hasta: string;
  dias: number[];
  zona: string;
  pausar: boolean;
}

export interface Enrutador {
  id: number;
  nombre: string;
  activo: boolean;
  fallbackAgenteId: number | null;
  reglas: ReglaDeEnrutador[];
  totalReglas: number;
}

// Los días con su nombre. Una letra suelta obliga a adivinar, y entre
// martes y miércoles es fácil equivocarse.
const DIAS = [
  { valor: 1, nombre: 'Lun' },
  { valor: 2, nombre: 'Mar' },
  { valor: 3, nombre: 'Mié' },
  { valor: 4, nombre: 'Jue' },
  { valor: 5, nombre: 'Vie' },
  { valor: 6, nombre: 'Sáb' },
  { valor: 0, nombre: 'Dom' },
];

/**
 * Zonas horarias. Escribirlas a mano era una forma de escribir mal: una
 * mayúscula de más y el horario salía desplazado, y el error se veía tres
 * meses después, con el cambio de hora.
 */
const ZONAS = [
  { valor: 'America/Lima', nombre: 'Lima' },
  { valor: 'America/Bogota', nombre: 'Bogotá' },
  { valor: 'America/Mexico_City', nombre: 'Ciudad de México' },
  { valor: 'America/Santiago', nombre: 'Santiago' },
  { valor: 'America/Caracas', nombre: 'Caracas' },
  { valor: 'America/New_York', nombre: 'Nueva York' },
  { valor: 'America/Madrid', nombre: 'Madrid' },
  { valor: 'UTC', nombre: 'UTC' },
];

const HORARIO_INICIAL: Horario = {
  activo: false,
  zona: 'America/Lima',
  dias: [1, 2, 3, 4, 5],
  desde: '09:00',
  hasta: '18:00',
  mensaje: '',
};

interface Horario {
  activo: boolean;
  zona: string;
  dias: number[];
  desde: string;
  hasta: string;
  mensaje: string;
}

interface BorradorRegla {
  prioridad: number;
  agenteId: number;
  pausar: boolean;
  palabrasClave: string;
  etiquetas: string;
  desde: string;
  hasta: string;
  dias: number[];
}

function borradorVacio(): BorradorRegla {
  return {
    prioridad: 0,
    agenteId: 0,
    pausar: false,
    palabrasClave: '',
    etiquetas: '',
    desde: '',
    hasta: '',
    dias: [],
  };
}

function lista(texto: string): string[] {
  return texto
    .split(',')
    .map((p) => p.trim())
    .filter(Boolean);
}

function resumenDeCondiciones(regla: ReglaDeEnrutador): string {
  const partes: string[] = [];
  if (regla.palabrasClave.length) partes.push(`dice «${regla.palabrasClave.join('», «')}»`);
  if (regla.etiquetas.length) partes.push(`etiqueta ${regla.etiquetas.join(', ')}`);
  if (regla.desde || regla.hasta) {
    partes.push(`de ${regla.desde || '00:00'} a ${regla.hasta || '23:59'}`);
  }
  if (regla.dias.length) {
    const nombres = DIAS.filter((d) => regla.dias.includes(d.valor))
      .map((d) => d.nombre)
      .join(', ');
    partes.push(`días ${nombres}`);
  }
  return partes.length ? partes.join(' · ') : 'todo lo que no encaje antes';
}

export function Enrutadores() {
  const agentes = usePageData<{ agentes: Agente[] }>('/api/agentes');
  const [enrutadores, setEnrutadores] = useState<Enrutador[]>([]);
  const [cargando, setCargando] = useState(true);
  const [aviso, setAviso] = useState('');
  const [horario, setHorario] = useState<Horario>(HORARIO_INICIAL);
  const [error, setError] = useState('');
  const [borradores, setBorradores] = useState<Record<number, BorradorRegla>>({});

  const listaAgentes = agentes.data?.agentes ?? [];

  async function cargar() {
    try {
      const datos = await api<{ enrutadores: Enrutador[] }>('/api/enrutadores');
      setEnrutadores(datos.enrutadores ?? []);
      setError('');
    } catch (fallo) {
      setError(errorMessage(fallo));
    } finally {
      setCargando(false);
    }
  }

  useEffect(() => {
    void cargar();
    api<Horario>('/api/horario')
      .then((datos) => setHorario(datos))
      .catch(() => {
        /* sin horario configurado se muestra uno vacío */
      });
  }, []);

  async function guardarHorario() {
    if (!horario) return;
    try {
      const guardado = await api<Horario>('/api/horario', {
        method: 'PUT',
        body: JSON.stringify(horario),
      });
      setHorario(guardado);
      setAviso(guardado.activo ? 'Horario guardado y activo.' : 'Horario guardado (desactivado).');
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  }

  function borradorDe(): BorradorRegla {
    return borradores[0] ?? borradorVacio();
  }

  function cambiarBorrador(cambio: Partial<BorradorRegla>) {
    setBorradores({ 0: { ...borradorDe(), ...cambio } });
  }

  function nombreDeAgente(id: number | null): string {
    if (!id) return '';
    return listaAgentes.find((a) => a.id === id)?.nombre ?? `agente ${id}`;
  }

  // Todas las reglas de todos los repartos, en el orden en que el motor las
  // evalúa: prioridad más alta primero y, a igual prioridad, la más vieja.
  function reglasOrdenadas(): ReglaDeEnrutador[] {
    const todas = enrutadores.flatMap((e) => e.reglas);
    return todas.sort((a, b) => b.prioridad - a.prioridad || a.id - b.id);
  }

  // El reparto plano necesita un contenedor: se usa el primero que haya y, si
  // no existe ninguno, se crea uno solo de una vez.
  async function contenedorDeReparto(): Promise<Enrutador | null> {
    if (enrutadores.length) return enrutadores[0];
    try {
      await api('/api/enrutadores', {
        method: 'POST',
        body: JSON.stringify({ nombre: 'Reparto' }),
      });
      const datos = await api<{ enrutadores: Enrutador[] }>('/api/enrutadores');
      setEnrutadores(datos.enrutadores ?? []);
      return datos.enrutadores?.[0] ?? null;
    } catch (fallo) {
      setError(errorMessage(fallo));
      return null;
    }
  }

  async function cambiarFallback(valor: number) {
    const contenedor = await contenedorDeReparto();
    if (!contenedor) return;
    const cambio = valor ? { fallbackAgenteId: valor } : { quitarFallback: true };
    try {
      await api(`/api/enrutadores/${contenedor.id}`, { method: 'PATCH', body: JSON.stringify(cambio) });
      setAviso('Guardado.');
      await cargar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  }

  async function crearRegla() {
    const borrador = borradorDe();
    if (!borrador.pausar && !borrador.agenteId) {
      setError('Elige un agente o marca «a una persona».');
      return;
    }
    const contenedor = await contenedorDeReparto();
    if (!contenedor) return;
    try {
      await api(`/api/enrutadores/${contenedor.id}/reglas`, {
        method: 'POST',
        body: JSON.stringify({
          prioridad: 0,
          agenteId: borrador.pausar ? null : borrador.agenteId,
          pausar: borrador.pausar,
          palabrasClave: lista(borrador.palabrasClave),
          etiquetas: lista(borrador.etiquetas),
          desde: borrador.desde,
          hasta: borrador.hasta,
          dias: borrador.dias,
        }),
      });
      setBorradores({ 0: borradorVacio() });
      setError('');
      setAviso('Regla añadida: va al final y gana solo si ninguna de arriba coincide.');
      await cargar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  }

  async function moverRegla(regla: ReglaDeEnrutador, direccion: 'arriba' | 'abajo') {
    const todas = reglasOrdenadas();
    const maxima = Math.max(...todas.map((r) => r.prioridad), 0);
    const minima = Math.min(...todas.map((r) => r.prioridad), 0);
    const prioridad = direccion === 'arriba' ? maxima + 1 : minima - 1;
    try {
      await api(`/api/enrutadores/reglas/${regla.id}`, {
        method: 'PATCH',
        body: JSON.stringify({
          prioridad,
          agenteId: regla.pausar ? null : regla.agenteId,
          pausar: regla.pausar,
          palabrasClave: regla.palabrasClave,
          etiquetas: regla.etiquetas,
          desde: regla.desde,
          hasta: regla.hasta,
          dias: regla.dias,
          zona: regla.zona,
        }),
      });
      setAviso(direccion === 'arriba' ? 'La regla ahora gana primero.' : 'La regla queda al final.');
      await cargar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  }

  async function borrarRegla(id: number) {
    try {
      await api(`/api/enrutadores/reglas/${id}`, { method: 'DELETE' });
      await cargar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  }

  const repartoVisible = listaAgentes.length >= 2;
  const reglas = reglasOrdenadas();
  const borrador = borradorDe();
  const contenedor = enrutadores[0];

  return (
    <section className="content-page secondary-page pagina enrutadores">
      <header className="page-heading secondary-heading">
        <PageTitle path="/agentes/enrutadores" />
      </header>
      <p className="pagina-bajada">
        Esto decide qué agente contesta cada conversación. Con un solo agente no hay nada que
        repartir: contesta todo él. Con dos o más, aquí dices quién atiende cada tipo de chat.
      </p>

      {error && <Notice kind="error">{error}</Notice>}
      {aviso && <Notice kind="success">{aviso}</Notice>}

      <article className="enrutador horario">
        <header className="enrutador-cabecera">
          <Clock size={18} aria-hidden="true" />
          <strong>Horario de atención</strong>
          <span className="enrutador-check">
            {horario.activo ? 'activo' : 'desactivado'}
          </span>
        </header>
        <p className="enrutador-nota">
          Cerrado, el agente manda el mensaje de abajo una vez al día y la conversación queda
          esperando a una persona. Este horario va primero de todo: si está cerrado, no se aplica
          ni el reparto ni ninguna otra cosa.
        </p>
        <div className="enrutador-fila">
          <Field label="Abre">
            <Input
              type="time"
              value={horario.desde ?? '09:00'}
              onChange={(evento) => setHorario({ ...horario, desde: evento.target.value })}
            />
          </Field>
          <Field label="Cierra">
            <Input
              type="time"
              value={horario.hasta ?? '18:00'}
              onChange={(evento) => setHorario({ ...horario, hasta: evento.target.value })}
            />
          </Field>
          <Field label="Zona">
            <select
              className="input"
              value={horario.zona ?? 'America/Lima'}
              onChange={(evento) => setHorario({ ...horario, zona: evento.target.value })}
            >
              {ZONAS.map((zona) => (
                <option key={zona.valor} value={zona.valor}>
                  {zona.nombre}
                </option>
              ))}
            </select>
          </Field>
        </div>
        <div className="enrutador-dias">
          {DIAS.map((dia) => (
            <label key={dia.valor} className="enrutador-dia">
              <input
                type="checkbox"
                checked={(horario.dias ?? []).includes(dia.valor)}
                onChange={(evento) => {
                  const actuales = horario.dias ?? [];
                  const dias = evento.target.checked
                    ? [...actuales, dia.valor]
                    : actuales.filter((d) => d !== dia.valor);
                  setHorario({ ...horario, dias });
                }}
              />
              {dia.nombre}
            </label>
          ))}
        </div>
        <Field
          label="Mensaje de fuera de horario"
          hint="Es lo que ve el cliente cuando escribe fuera del horario. Si activas el horario, hace falta: sin mensaje no se puede activar."
        >
          <Input
            value={horario.mensaje ?? ''}
            placeholder="Estamos cerrados. Te contestamos mañana a primera hora."
            onChange={(evento) => setHorario({ ...horario, mensaje: evento.target.value })}
          />
        </Field>
        <div className="enrutador-acciones">
          <label className="enrutador-check">
            <input
              type="checkbox"
              checked={horario.activo ?? false}
              onChange={(evento) => setHorario({ ...horario, activo: evento.target.checked })}
            />
            Activo
          </label>
          {(horario.activo ?? false) && !(horario.mensaje ?? '').trim() ? (
            <p className="pista">
              Para activar el horario hace falta el mensaje de fuera de horario: es lo que ve el
              cliente cuando escribe fuera del horario.
            </p>
          ) : null}
          <Button
            onClick={() => void guardarHorario()}
            disabled={(horario.activo ?? false) && !(horario.mensaje ?? '').trim()}
          >
            <Check size={15} aria-hidden="true" /> Guardar horario
          </Button>
        </div>
      </article>

      {!repartoVisible ? (
        <div className="vacio">
          <strong>Hoy solo tienes un agente</strong>
          <p>
            Rous contesta todo lo que entra. Cuando crees otro agente en «El agente», aquí
            aparecerá el reparto para decidir quién atiende cada tipo de chat.
          </p>
        </div>
      ) : (
        <article className="enrutador">
          <header className="enrutador-cabecera">
            <Route size={18} aria-hidden="true" />
            <strong>Reparto</strong>
            <label className="enrutador-caida">
              <span>Si no cumple ninguna regla:</span>
              <select
                className="input"
                value={contenedor?.fallbackAgenteId ?? 0}
                onChange={(evento) => void cambiarFallback(Number(evento.target.value))}
              >
                <option value={0}>Que conteste el de por defecto</option>
                {listaAgentes.map((agente) => (
                  <option key={agente.id} value={agente.id}>
                    {agente.nombre}
                  </option>
                ))}
              </select>
            </label>
          </header>
          <p className="pista">
            De arriba hacia abajo: gana la primera regla que coincida. Las de arriba son las más
            importantes.
          </p>

          {reglas.length === 0 ? (
            <p className="pista">Todavía no hay reglas: todo lo contesta el de por defecto.</p>
          ) : (
            <ul className="enrutador-reglas">
              {reglas.map((regla) => (
                <li key={regla.id}>
                  <span className="enrutador-condicion">{resumenDeCondiciones(regla)}</span>
                  <span className="enrutador-destino">
                    {regla.pausar
                      ? 'a una persona'
                      : nombreDeAgente(regla.agenteId) || 'sin agente'}
                  </span>
                  <span className="enrutador-mover">
                    <button
                      type="button"
                      className="enrutador-borrar"
                      title="Que esta regla gane primero"
                      onClick={() => void moverRegla(regla, 'arriba')}
                    >
                      ↑
                    </button>
                    <button
                      type="button"
                      className="enrutador-borrar"
                      title="Que esta regla quede al final"
                      onClick={() => void moverRegla(regla, 'abajo')}
                    >
                      ↓
                    </button>
                  </span>
                  <button
                    type="button"
                    className="enrutador-borrar"
                    title="Borrar regla"
                    onClick={() => void borrarRegla(regla.id)}
                  >
                    <Trash2 size={14} aria-hidden="true" />
                  </button>
                </li>
              ))}
            </ul>
          )}

          <div className="enrutador-form">
            <Field label="Quién contesta">
              <select
                className="input"
                value={borrador.pausar ? 'persona' : String(borrador.agenteId)}
                onChange={(evento) => {
                  if (evento.target.value === 'persona') {
                    cambiarBorrador({ pausar: true, agenteId: 0 });
                    return;
                  }
                  cambiarBorrador({
                    pausar: false,
                    agenteId: Number(evento.target.value),
                  });
                }}
              >
                <option value="0">Elige un agente…</option>
                <option value="persona">A una persona (pausa la IA)</option>
                {listaAgentes.map((agente) => (
                  <option key={agente.id} value={agente.id}>
                    {agente.nombre}
                  </option>
                ))}
              </select>
            </Field>
            <Field label="Si el mensaje dice">
              <Input
                value={borrador.palabrasClave}
                placeholder="factura, cobro"
                onChange={(evento) => cambiarBorrador({ palabrasClave: evento.target.value })}
              />
            </Field>
            <Field label="O si lleva la etiqueta">
              <Input
                value={borrador.etiquetas}
                placeholder="moroso"
                onChange={(evento) => cambiarBorrador({ etiquetas: evento.target.value })}
              />
            </Field>
          </div>

          <div className="enrutador-form enrutador-form-secundaria">
            <Field label="Solo entre" hint="Opcional. Vacío es a toda hora.">
              <div className="enrutador-horas">
                <Input
                  type="time"
                  value={borrador.desde}
                  onChange={(evento) => cambiarBorrador({ desde: evento.target.value })}
                />
                <Input
                  type="time"
                  value={borrador.hasta}
                  onChange={(evento) => cambiarBorrador({ hasta: evento.target.value })}
                />
              </div>
            </Field>
            <div className="enrutador-dias enrutador-dias-form">
              <span>Días</span>
              <div>
                {DIAS.map((dia) => (
                  <label key={dia.valor} className={borrador.dias.includes(dia.valor) ? 'es' : ''}>
                    <input
                      type="checkbox"
                      checked={borrador.dias.includes(dia.valor)}
                      onChange={(evento) => {
                        const dias = evento.target.checked
                          ? [...borrador.dias, dia.valor]
                          : borrador.dias.filter((d) => d !== dia.valor);
                        cambiarBorrador({ dias });
                      }}
                    />
                    <span>{dia.nombre}</span>
                  </label>
                ))}
              </div>
            </div>
            <div className="enrutador-crear">
              <Button variant="secondary" onClick={() => void crearRegla()}>
                <Plus size={16} aria-hidden="true" /> Añadir regla
              </Button>
            </div>
          </div>
        </article>
      )}
    </section>
  );
}
