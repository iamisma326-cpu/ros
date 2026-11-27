import { useEffect, useState } from 'react';
import { Plus, Trash2, Webhook as WebhookIcon } from '../components/icons';
import { Button, Field, Input, Loading, Notice } from '../components/ui';
import { PageTitle } from '../components/page-title';
import { api, errorMessage } from '../lib/api';
import './webhooks.css';

// Los webhooks de salida.
//
// Ros ya escucha a Meta; esto es lo contrario: cuando pasa algo aquí, se avisa
// a otro sistema del dueño. Se entrega con reintentos y con una firma HMAC, y
// eso se dice en la pantalla: sin la firma, el receptor no puede distinguir un
// evento nuestro de uno inventado por cualquiera que leyera la URL.

interface Webhook {
  id: number;
  nombre: string;
  url: string;
  eventos: string[];
  activo: boolean;
  tieneSecreto: boolean;
  creado: string;
}

interface Entrega {
  id: number;
  evento: string;
  estado: string;
  intentos: number;
  error: string;
  creado: string;
}

export function Webhooks() {
  const [webhooks, setWebhooks] = useState<Webhook[]>([]);
  const [eventos, setEventos] = useState<Record<string, string>>({});
  const [cargando, setCargando] = useState(true);
  const [error, setError] = useState('');
  const [aviso, setAviso] = useState('');
  const [nombre, setNombre] = useState('');
  const [url, setUrl] = useState('');
  const [elegidos, setElegidos] = useState<string[]>([]);
  const [abierto, setAbierto] = useState<number | null>(null);
  const [entregas, setEntregas] = useState<Entrega[]>([]);

  async function cargar() {
    try {
      const datos = await api<{ webhooks: Webhook[] }>('/api/webhooks');
      setWebhooks(datos.webhooks ?? []);
      setError('');
    } catch (fallo) {
      setError(errorMessage(fallo));
    } finally {
      setCargando(false);
    }
  }

  useEffect(() => {
    void cargar();
    api<{ eventos: Record<string, string> }>('/api/webhooks/eventos')
      .then((datos) => setEventos(datos.eventos ?? {}))
      .catch(() => {
        /* el catálogo es una ayuda, no un requisito */
      });
  }, []);

  async function crear() {
    try {
      const creado = await api<Webhook>('/api/webhooks', {
        method: 'POST',
        body: JSON.stringify({ nombre, url, eventos: elegidos }),
      });
      setNombre('');
      setUrl('');
      setElegidos([]);
      setAviso(`«${creado.nombre}» creado. Se firma con un secreto que ya está guardado.`);
      await cargar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  }

  async function borrar(webhook: Webhook) {
    try {
      await api(`/api/webhooks/${webhook.id}`, { method: 'DELETE' });
      setAviso(`«${webhook.nombre}» borrado. Sus entregas se fueron con él.`);
      await cargar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  }

  async function alternar(webhook: Webhook) {
    try {
      await api(`/api/webhooks/${webhook.id}`, {
        method: 'PATCH',
        body: JSON.stringify({ activo: !webhook.activo }),
      });
      await cargar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  }

  async function verEntregas(webhook: Webhook) {
    if (abierto === webhook.id) {
      setAbierto(null);
      return;
    }
    setAbierto(webhook.id);
    try {
      const datos = await api<{ entregas: Entrega[] }>(
        `/api/webhooks/${webhook.id}/entregas?limite=10`,
      );
      setEntregas(datos.entregas ?? []);
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  }

  return (
    <section className="content-page secondary-page pagina webhooks">
      <a className="migas" href="/settings/conexiones">
        Ajustes › Cuentas y conexiones
      </a>
      <header className="page-heading secondary-heading">
        <PageTitle path="/webhooks" />
      </header>
      <p className="pagina-bajada">
        Avisa a otro sistema cuando llega un mensaje, se abre un pendiente o termina una campaña.
        Cada aviso lleva una firma para que el otro sistema sepa que de verdad viene de ti (la
        lleva en la cabecera <code>X-Ros-Firma</code>), y se reintenta cinco veces si quien
        recibe no contesta.
      </p>

      {error && <Notice kind="error">{error}</Notice>}
      {aviso && <Notice kind="success">{aviso}</Notice>}

      <article className="webhooks-alta">
        <h2>
          <Plus size={16} aria-hidden="true" /> Nuevo webhook
        </h2>
        <div className="webhooks-fila">
          <Field label="Nombre">
            <Input
              value={nombre}
              placeholder="Mi sistema"
              onChange={(evento) => setNombre(evento.target.value)}
            />
          </Field>
          <Field label="URL (https)">
            <Input
              value={url}
              placeholder="https://mi-crm.com/ros/eventos"
              onChange={(evento) => setUrl(evento.target.value)}
            />
          </Field>
        </div>
        <div className="webhooks-eventos">
          {Object.entries(eventos).map(([clave, descripcion]) => (
            <label key={clave} className="webhooks-evento">
              <input
                type="checkbox"
                checked={elegidos.includes(clave)}
                onChange={(evento) => {
                  setElegidos((actuales) =>
                    evento.target.checked
                      ? [...actuales, clave]
                      : actuales.filter((uno) => uno !== clave),
                  );
                }}
              />
              <span>
                <strong>{clave}</strong> <small>{descripcion}</small>
              </span>
            </label>
          ))}
        </div>
        <p className="muted webhooks-nota">
          Sin ningún evento marcado, el webhook recibe todo. Marcar los que interesan es mejor: un
          receptor que filtra recibe ruido que no pidió.
        </p>
        <Button onClick={() => void crear()} disabled={!nombre.trim() || !url.trim()}>
          <Plus size={16} aria-hidden="true" /> Crear
        </Button>
      </article>

      <article className="webhooks-lista">
        <h2>
          <WebhookIcon size={16} aria-hidden="true" /> Webhooks
        </h2>
        {cargando ? (
          <Loading />
        ) : webhooks.length === 0 ? (
          <div className="vacio">
            <strong>Todavía no hay webhooks</strong>
            <p>Nada sale de aquí hacia otros sistemas.</p>
          </div>
        ) : (
          <ul>
            {webhooks.map((webhook) => (
              <li key={webhook.id}>
                <div className="webhooks-datos">
                  <strong>{webhook.nombre}</strong>
                  <small>{webhook.url}</small>
                  <small>
                    {webhook.eventos.length === 0
                      ? 'todos los eventos'
                      : webhook.eventos.join(' · ')}
                  </small>
                </div>
                <div className="webhooks-acciones">
                  <Button size="sm" variant="ghost" onClick={() => void alternar(webhook)}>
                    {webhook.activo ? 'Activo' : 'Apagado'}
                  </Button>
                  <Button size="sm" variant="ghost" onClick={() => void verEntregas(webhook)}>
                    {abierto === webhook.id ? 'Ocultar' : 'Entregas'}
                  </Button>
                  <Button size="sm" variant="ghost" onClick={() => void borrar(webhook)}>
                    <Trash2 size={14} aria-hidden="true" />
                  </Button>
                </div>
                {abierto === webhook.id && (
                  <ul className="webhooks-entregas">
                    {entregas.length === 0 ? (
                      <li className="pista">Sin entregas todavía.</li>
                    ) : (
                      entregas.map((entrega) => (
                        <li key={entrega.id}>
                          <span>{entrega.evento}</span>
                          <span className={entrega.estado === 'entregado' ? 'bien' : 'mal'}>
                            {entrega.estado}
                            {entrega.intentos > 0 ? ` · ${entrega.intentos} intentos` : ''}
                          </span>
                          {entrega.error && <small>{entrega.error}</small>}
                        </li>
                      ))
                    )}
                  </ul>
                )}
              </li>
            ))}
          </ul>
        )}
      </article>
    </section>
  );
}
