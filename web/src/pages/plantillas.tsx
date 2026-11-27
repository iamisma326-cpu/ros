import { useEffect, useState } from 'react';
import { MessageSquareText, Plus, Send, Trash2 } from '../components/icons';
import { Button, Field, Input, Loading, Notice } from '../components/ui';
import { PageTitle } from '../components/page-title';
import { api, errorMessage } from '../lib/api';
import './plantillas.css';

// Las plantillas de WhatsApp.
//
// No son las respuestas rápidas que se pegan en el compositor: son mensajes
// registrados y aprobados en Meta, con {{1}}, {{2}}… como huecos, y son lo
// único que se puede enviar pasadas 24 horas desde el último mensaje del
// cliente. Aquí se escriben y se marcan como aprobadas; la aprobación real
// ocurre en el panel de Meta.

interface Plantilla {
  id: number;
  nombre: string;
  idioma: string;
  categoria: string;
  cuerpo: string;
  variables: number;
  estado: string;
  creado: string;
}

export function Plantillas() {
  const [plantillas, setPlantillas] = useState<Plantilla[]>([]);
  const [cargando, setCargando] = useState(true);
  const [error, setError] = useState('');
  const [aviso, setAviso] = useState('');
  const [nombre, setNombre] = useState('');
  const [cuerpo, setCuerpo] = useState('');
  const [categoria, setCategoria] = useState('UTILITY');
  const [estado, setEstado] = useState('borrador');

  async function cargar() {
    try {
      const datos = await api<{ plantillas: Plantilla[] }>('/api/plantillas');
      setPlantillas(datos.plantillas ?? []);
      setError('');
    } catch (fallo) {
      setError(errorMessage(fallo));
    } finally {
      setCargando(false);
    }
  }

  useEffect(() => {
    void cargar();
  }, []);

  async function crear() {
    try {
      const plantilla = await api<Plantilla>('/api/plantillas', {
        method: 'POST',
        body: JSON.stringify({ nombre, cuerpo, categoria, estado }),
      });
      setNombre('');
      setCuerpo('');
      setAviso(`«${plantilla.nombre}» guardada con ${plantilla.variables} variables.`);
      await cargar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  }

  async function borrar(plantilla: Plantilla) {
    try {
      await api(`/api/plantillas/${plantilla.id}`, { method: 'DELETE' });
      setAviso(`«${plantilla.nombre}» borrada.`);
      await cargar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  }

  return (
    <section className="plantillas">
      <PageTitle path="/plantillas" />
      <p className="muted">
        Mensajes aprobados por WhatsApp que se pueden enviar fuera de la ventana de 24 horas. Los
        huecos se escriben <code>{'{{1}}'}</code>, <code>{'{{2}}'}</code> y se rellenan al enviar.
      </p>

      {error && <Notice kind="error">{error}</Notice>}
      {aviso && <Notice kind="success">{aviso}</Notice>}

      <article className="plantillas-alta">
        <h2>
          <Plus size={16} aria-hidden="true" /> Nueva plantilla
        </h2>
        <div className="plantillas-fila">
          <Field label="Nombre en Meta">
            <Input
              value={nombre}
              placeholder="pedido_en_camino"
              onChange={(evento) => setNombre(evento.target.value)}
            />
          </Field>
          <Field label="Categoría">
            <select
              className="input"
              value={categoria}
              onChange={(evento) => setCategoria(evento.target.value)}
            >
              <option value="UTILITY">Utilidad (pedidos, citas)</option>
              <option value="MARKETING">Marketing</option>
              <option value="AUTHENTICATION">Autenticación</option>
            </select>
          </Field>
          <Field label="Estado">
            <select
              className="input"
              value={estado}
              onChange={(evento) => setEstado(evento.target.value)}
            >
              <option value="borrador">Borrador (aún sin aprobar)</option>
              <option value="aprobada">Aprobada por Meta</option>
              <option value="rechazada">Rechazada</option>
            </select>
          </Field>
        </div>
        <Field label="Cuerpo">
          <textarea
            className="input plantillas-cuerpo"
            value={cuerpo}
            placeholder={'Hola {{1}}, tu pedido {{2}} sale mañana y llega en 48 horas.'}
            onChange={(evento) => setCuerpo(evento.target.value)}
          />
        </Field>
        <Button onClick={() => void crear()} disabled={!nombre.trim() || !cuerpo.trim()}>
          <Plus size={16} aria-hidden="true" /> Guardar
        </Button>
      </article>

      <article className="plantillas-lista">
        <h2>
          <MessageSquareText size={16} aria-hidden="true" /> Plantillas
        </h2>
        {cargando ? (
          <Loading />
        ) : plantillas.length === 0 ? (
          <p className="muted">
            Todavía no hay plantillas. Sin ellas, pasadas 24 horas el chat solo se puede contestar
            cuando el cliente vuelva a escribir.
          </p>
        ) : (
          <ul>
            {plantillas.map((plantilla) => (
              <li key={plantilla.id}>
                <div className="plantillas-datos">
                  <strong>
                    {plantilla.nombre} <small>({plantilla.categoria.toLowerCase()})</small>
                  </strong>
                  <p className="plantillas-texto">{plantilla.cuerpo}</p>
                  <small>
                    {plantilla.variables} variable{plantilla.variables === 1 ? '' : 's'} ·{' '}
                    {plantilla.estado === 'aprobada'
                      ? 'aprobada'
                      : plantilla.estado === 'rechazada'
                        ? 'rechazada por Meta'
                        : 'sin aprobar'}
                  </small>
                </div>
                <Button variant="ghost" onClick={() => void borrar(plantilla)}>
                  <Trash2 size={14} aria-hidden="true" /> Borrar
                </Button>
              </li>
            ))}
          </ul>
        )}
      </article>

      <p className="muted plantillas-nota">
        <Send size={13} aria-hidden="true" /> Para enviar una, abre una conversación en la bandeja y
        usa «Plantilla WA»: se rellenan las variables y sale por WhatsApp.
      </p>
    </section>
  );
}
