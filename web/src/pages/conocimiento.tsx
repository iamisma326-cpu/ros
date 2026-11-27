import { useEffect, useState } from 'react';
import { FileText, Plus, RefreshCw, Search, Trash2 } from '../components/icons';
import { Button, Field, Input, Loading, Notice } from '../components/ui';
import { PageTitle } from '../components/page-title';
import { api, errorMessage } from '../lib/api';
import './conocimiento.css';

// El conocimiento: lo que los agentes pueden citar.
//
// Se indexa con full-text de Postgres, sin embeddings. Indexar es un paso
// aparte y visible porque descargar una URL o trocear un texto puede fallar, y
// el dueño tiene que saber qué quedó y qué no.

interface Fuente {
  id: number;
  nombre: string;
  tipo: 'texto' | 'url' | 'faq';
  url: string;
  estado: 'pendiente' | 'indexado' | 'error';
  motivo: string;
  documentos: number;
  fragmentos: number;
  caracteres: number;
}

interface Fragmento {
  id: number;
  fuenteId: number;
  fuente: string;
  ordinal: number;
  texto: string;
  ranking: number;
}

function estadoLegible(fuente: Fuente): string {
  if (fuente.estado === 'indexado') {
    return `${fuente.fragmentos} fragmento${fuente.fragmentos === 1 ? '' : 's'}`;
  }
  if (fuente.estado === 'error') return fuente.motivo || 'error al indexar';
  return 'sin indexar';
}

export function Conocimiento() {
  const [fuentes, setFuentes] = useState<Fuente[]>([]);
  const [cargando, setCargando] = useState(true);
  const [error, setError] = useState('');
  const [aviso, setAviso] = useState('');
  const [nombre, setNombre] = useState('');
  const [tipo, setTipo] = useState<'texto' | 'url'>('texto');
  const [url, setUrl] = useState('');
  const [contenido, setContenido] = useState('');
  const [consulta, setConsulta] = useState('');
  const [fragmentos, setFragmentos] = useState<Fragmento[] | null>(null);
  const [ocupada, setOcupada] = useState<number | null>(null);

  async function cargar() {
    try {
      const datos = await api<{ fuentes: Fuente[] }>('/api/conocimiento/fuentes');
      setFuentes(datos.fuentes ?? []);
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
    if (!nombre.trim()) return;
    try {
      const fuente = await api<Fuente>('/api/conocimiento/fuentes', {
        method: 'POST',
        body: JSON.stringify({ nombre, tipo, url, contenido }),
      });
      setNombre('');
      setUrl('');
      setContenido('');
      setAviso(`«${fuente.nombre}» creada. Ahora hay que indexarla.`);
      await cargar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  }

  async function indexar(fuente: Fuente) {
    setOcupada(fuente.id);
    setError('');
    try {
      const lista = await api<Fuente>(`/api/conocimiento/fuentes/${fuente.id}/indexar`, {
        method: 'POST',
      });
      setAviso(
        lista.estado === 'indexado'
          ? `«${lista.nombre}» indexada: ${lista.fragmentos} fragmentos.`
          : `«${lista.nombre}» no se pudo indexar: ${lista.motivo}`,
      );
      await cargar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    } finally {
      setOcupada(null);
    }
  }

  async function borrar(fuente: Fuente) {
    try {
      await api(`/api/conocimiento/fuentes/${fuente.id}`, { method: 'DELETE' });
      setAviso(`«${fuente.nombre}» borrada con todo lo indexado.`);
      await cargar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  }

  async function probar() {
    if (!consulta.trim()) return;
    try {
      const datos = await api<{ fragmentos: Fragmento[] }>('/api/conocimiento/probar', {
        method: 'POST',
        body: JSON.stringify({ consulta }),
      });
      setFragmentos(datos.fragmentos ?? []);
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  }

  return (
    <section className="conocimiento">
      <PageTitle path="/conocimiento" />
      <p className="muted">
        Los documentos que los agentes pueden citar. Se buscan por texto, sin claves externas ni
        vectores: lo que no está aquí, el agente no lo sabe.
      </p>

      {error && <Notice kind="error">{error}</Notice>}
      {aviso && <Notice kind="success">{aviso}</Notice>}

      <article className="conocimiento-alta">
        <h2>
          <Plus size={16} aria-hidden="true" /> Nueva fuente
        </h2>
        <div className="conocimiento-fila">
          <Field label="Nombre">
            <Input
              value={nombre}
              placeholder="Manual de envíos"
              onChange={(evento) => setNombre(evento.target.value)}
            />
          </Field>
          <Field label="De dónde sale">
            <select
              className="input"
              value={tipo}
              onChange={(evento) => setTipo(evento.target.value as 'texto' | 'url')}
            >
              <option value="texto">Pego el texto</option>
              <option value="url">Desde una URL (https)</option>
            </select>
          </Field>
        </div>
        {tipo === 'url' ? (
          <Field label="Dirección">
            <Input
              value={url}
              placeholder="https://mi-negocio.com/envios"
              onChange={(evento) => setUrl(evento.target.value)}
            />
          </Field>
        ) : (
          <Field label="Texto">
            <textarea
              className="input conocimiento-texto"
              value={contenido}
              placeholder="Pega aquí las políticas, preguntas frecuentes o el manual."
              onChange={(evento) => setContenido(evento.target.value)}
            />
          </Field>
        )}
        <Button onClick={() => void crear()} disabled={!nombre.trim()}>
          <Plus size={16} aria-hidden="true" /> Añadir
        </Button>
      </article>

      <article className="conocimiento-lista">
        <h2>
          <FileText size={16} aria-hidden="true" /> Fuentes
        </h2>
        {cargando ? (
          <Loading />
        ) : fuentes.length === 0 ? (
          <p className="muted">
            Todavía no hay fuentes. Un agente sin fuentes contesta con lo que sabe y con sus
            herramientas, pero no cita nada.
          </p>
        ) : (
          <ul>
            {fuentes.map((fuente) => (
              <li key={fuente.id}>
                <div className="conocimiento-datos">
                  <strong>{fuente.nombre}</strong>
                  <small>
                    {fuente.tipo === 'url' ? fuente.url : 'texto pegado'} ·{' '}
                    {estadoLegible(fuente)}
                  </small>
                </div>
                <div className="conocimiento-acciones">
                  <Button
                    variant="secondary"
                    onClick={() => void indexar(fuente)}
                    disabled={ocupada === fuente.id}
                  >
                    <RefreshCw size={14} aria-hidden="true" />
                    {fuente.estado === 'indexado' ? 'Reindexar' : 'Indexar'}
                  </Button>
                  <Button variant="ghost" onClick={() => void borrar(fuente)}>
                    <Trash2 size={14} aria-hidden="true" /> Borrar
                  </Button>
                </div>
              </li>
            ))}
          </ul>
        )}
      </article>

      <article className="conocimiento-probar">
        <h2>
          <Search size={16} aria-hidden="true" /> Probar una búsqueda
        </h2>
        <p className="muted">
          Lo que saldría para una pregunta. No gasta un turno ni una llamada al modelo.
        </p>
        <div className="conocimiento-fila">
          <Field label="Pregunta">
            <Input
              value={consulta}
              placeholder="¿cuánto tarda el envío a Trujillo?"
              onChange={(evento) => setConsulta(evento.target.value)}
              onKeyDown={(evento) => {
                if (evento.key === 'Enter') void probar();
              }}
            />
          </Field>
          <Button onClick={() => void probar()} disabled={!consulta.trim()}>
            <Search size={16} aria-hidden="true" /> Buscar
          </Button>
        </div>
        {fragmentos !== null &&
          (fragmentos.length === 0 ? (
            <p className="muted">Ningún fragmento coincide. El agente diría que no lo sabe.</p>
          ) : (
            <ul className="conocimiento-fragmentos">
              {fragmentos.map((fragmento, indice) => (
                <li key={fragmento.id}>
                  <span className="conocimiento-cita">
                    [K{indice + 1}] {fragmento.fuente} · fragmento {fragmento.ordinal + 1}
                  </span>
                  <p>{fragmento.texto}</p>
                </li>
              ))}
            </ul>
          ))}
      </article>
    </section>
  );
}
