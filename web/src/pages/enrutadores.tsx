import { useEffect, useState } from 'react';
import { Check, Clock } from '../components/icons';
import { Button, Field, Input, Notice } from '../components/ui';
import { PageTitle } from '../components/page-title';
import { api, errorMessage } from '../lib/api';
import './enrutadores.css';

// «A quién responde» quedó reducido al horario de atención. Quién contesta
// cada tipo de chat se decide en «Reglas», con la acción «Que conteste un
// agente»; el viejo reparto quedó absorbido ahí.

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

export function Enrutadores() {
  const [aviso, setAviso] = useState('');
  const [horario, setHorario] = useState<Horario>(HORARIO_INICIAL);
  const [error, setError] = useState('');

  useEffect(() => {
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

  return (
    <section className="content-page secondary-page pagina enrutadores">
      <header className="page-heading secondary-heading">
        <PageTitle path="/agentes/enrutadores" />
      </header>
      <p className="pagina-bajada">
        El horario de atención y, si un día tienes más de un agente, quién contesta
        cada tipo de chat — eso ahora se decide en{' '}
        <strong>«Reglas»</strong>, con la acción «Que conteste un agente».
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

      <div className="vacio">
        <strong>¿Y quién contesta cada chat?</strong>
        <p>
          Hoy contesta todo el agente por defecto. Si algún día tienes dos o más agentes, se
          reparte en «Reglas» con la acción «Que conteste un agente»: si el cliente dice tal
          cosa, que conteste tal agente.
        </p>
      </div>
    </section>
  );
}
