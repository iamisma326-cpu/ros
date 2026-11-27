import { useEffect, useState } from 'react';
import { Plus, Trash2, Workflow } from '../components/icons';
import { Button, Field, Input, Loading, Notice } from '../components/ui';
import { PageTitle } from '../components/page-title';
import { api, errorMessage } from '../lib/api';
import './automatizaciones.css';

// Las automatizaciones del dueño.
//
// «Si el cliente dice esto, haz lo otro». No gastan un token porque son reglas:
// una regla que depende del modelo deja de ser una regla. Las que decides qué
// agente atiende son los enrutadores, no esto.

interface Automatizacion {
  id: number;
  nombre: string;
  activo: boolean;
  palabras: string[];
  accion: string;
  valor: string;
  veces: number;
  ultimaVez?: string;
}

interface Accion {
  [clave: string]: string;
}

export function Automatizaciones() {
  const [reglas, setReglas] = useState<Automatizacion[]>([]);
  const [acciones, setAcciones] = useState<Accion>({});
  const [cargando, setCargando] = useState(true);
  const [error, setError] = useState('');
  const [aviso, setAviso] = useState('');
  const [nombre, setNombre] = useState('');
  const [palabras, setPalabras] = useState('');
  const [accion, setAccion] = useState('etiquetar');
  const [valor, setValor] = useState('');

  async function cargar() {
    try {
      const datos = await api<{ automatizaciones: Automatizacion[] }>('/api/automatizaciones');
      setReglas(datos.automatizaciones ?? []);
      setError('');
    } catch (fallo) {
      setError(errorMessage(fallo));
    } finally {
      setCargando(false);
    }
  }

  useEffect(() => {
    void cargar();
    api<{ acciones: Accion }>('/api/automatizaciones/acciones')
      .then((datos) => setAcciones(datos.acciones ?? {}))
      .catch(() => {
        /* el catálogo es una ayuda */
      });
  }, []);

  async function crear() {
    try {
      const creada = await api<Automatizacion>('/api/automatizaciones', {
        method: 'POST',
        body: JSON.stringify({ nombre, palabras, accion, valor }),
      });
      setNombre('');
      setPalabras('');
      setValor('');
      setAviso(`«${creada.nombre}» creada y activa.`);
      await cargar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  }

  async function alternar(regla: Automatizacion) {
    try {
      await api(`/api/automatizaciones/${regla.id}`, {
        method: 'PATCH',
        body: JSON.stringify({ activo: !regla.activo }),
      });
      await cargar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  }

  async function borrar(regla: Automatizacion) {
    try {
      await api(`/api/automatizaciones/${regla.id}`, { method: 'DELETE' });
      setAviso(`«${regla.nombre}» borrada.`);
      await cargar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  }

  return (
    <section className="automatizaciones">
      <PageTitle path="/automatizaciones" />
      <p className="muted">
        Reglas que se cumplen solas cuando un cliente escribe: etiquetar, pausar la IA, abrir un
        caso o contestar un texto fijo. Se evalúan antes que los enrutadores y no gastan un token.
      </p>

      {error && <Notice kind="error">{error}</Notice>}
      {aviso && <Notice kind="success">{aviso}</Notice>}

      <article className="automatizaciones-alta">
        <h2>
          <Plus size={16} aria-hidden="true" /> Nueva automatización
        </h2>
        <Field label="Nombre">
          <Input
            value={nombre}
            placeholder="Clientes que preguntan precio"
            onChange={(evento) => setNombre(evento.target.value)}
          />
        </Field>
        <Field label="Cuando el mensaje diga (separadas por coma)">
          <Input
            value={palabras}
            placeholder="precio, catálogo, cuánto cuesta"
            onChange={(evento) => setPalabras(evento.target.value)}
          />
        </Field>
        <div className="automatizaciones-fila">
          <Field label="Entonces">
            <select
              className="input"
              value={accion}
              onChange={(evento) => setAccion(evento.target.value)}
            >
              {Object.entries(acciones).map(([clave, descripcion]) => (
                <option key={clave} value={clave}>
                  {descripcion}
                </option>
              ))}
            </select>
          </Field>
          <Field
            label={
              accion === 'etiquetar'
                ? 'Etiqueta'
                : accion === 'pausar'
                  ? 'Motivo de la pausa'
                  : accion === 'abrir_caso'
                    ? 'Resumen para quien lo tome'
                    : 'Texto de la respuesta'
            }
          >
            <Input
              value={valor}
              placeholder={
                accion === 'etiquetar'
                  ? 'pidio-precio'
                  : accion === 'responder'
                    ? 'Te paso el catálogo en un momento.'
                    : 'pidió precio'
              }
              onChange={(evento) => setValor(evento.target.value)}
            />
          </Field>
        </div>
        {accion === 'responder' && (
          <Notice kind="info">
            Contesta sola al cliente. Úsalo solo con información que no cambia: lo que el agente
            diría con contexto, aquí se dice sin mirar nada.
          </Notice>
        )}
        <Button
          onClick={() => void crear()}
          disabled={!nombre.trim() || !palabras.trim() || !valor.trim()}
        >
          <Plus size={16} aria-hidden="true" /> Crear
        </Button>
      </article>

      <article className="automatizaciones-lista">
        <h2>
          <Workflow size={16} aria-hidden="true" /> Automatizaciones
        </h2>
        {cargando ? (
          <Loading />
        ) : reglas.length === 0 ? (
          <p className="muted">
            Ninguna todavía. Nada que etiquete, pause ni conteste sin que lo decida la IA.
          </p>
        ) : (
          <ul>
            {reglas.map((regla) => (
              <li key={regla.id}>
                <div className="automatizaciones-datos">
                  <strong>{regla.nombre}</strong>
                  <small>
                    si dice «{regla.palabras.join('», «')}» → {acciones[regla.accion] ?? regla.accion}
                    {regla.valor ? `: ${regla.valor}` : ''}
                  </small>
                  <small>
                    {regla.veces === 0
                      ? 'no se disparó nunca'
                      : `${regla.veces} ${regla.veces === 1 ? 'vez' : 'veces'}`}
                  </small>
                </div>
                <div className="automatizaciones-acciones">
                  <Button size="sm" variant="ghost" onClick={() => void alternar(regla)}>
                    {regla.activo ? 'Activa' : 'Apagada'}
                  </Button>
                  <Button size="sm" variant="ghost" onClick={() => void borrar(regla)}>
                    <Trash2 size={14} aria-hidden="true" />
                  </Button>
                </div>
              </li>
            ))}
          </ul>
        )}
      </article>
    </section>
  );
}
