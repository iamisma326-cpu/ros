import { useEffect, useRef, useState } from 'react';
import { FileText, Plus, RefreshCw, Search, Trash2, Upload } from '../components/icons';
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

// «Indexar» es la palabra del código. Para el dueño, un documento está
// «preparado» cuando ya se puede buscar en él y citarlo.
const ESTADOS: Record<Fuente['estado'], { nombre: string; insignia: string }> = {
  indexado: { nombre: 'Preparada', insignia: 'ok' },
  error: { nombre: 'No se pudo preparar', insignia: 'error' },
  pendiente: { nombre: 'Sin preparar', insignia: 'aviso' },
};

export function Conocimiento() {
  const [fuentes, setFuentes] = useState<Fuente[]>([]);
  const [cargando, setCargando] = useState(true);
  const [error, setError] = useState('');
  const [aviso, setAviso] = useState('');
  const [nombre, setNombre] = useState('');
  const [tipo, setTipo] = useState<'texto' | 'url' | 'archivo'>('texto');
  const [archivo, setArchivo] = useState<File | null>(null);
  const archivoRef = useRef<HTMLInputElement>(null);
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
      if (tipo === 'archivo') {
        if (!archivo) return;
        const cuerpo = new FormData();
        cuerpo.append('nombre', nombre);
        cuerpo.append('file', archivo);
        const fuente = await api<Fuente>('/api/conocimiento/archivo', {
          method: 'POST',
          body: cuerpo,
        });
        setNombre('');
        setArchivo(null);
        if (archivoRef.current) archivoRef.current.value = '';
        setAviso(
          fuente.estado === 'indexado'
            ? `«${fuente.nombre}» subida y preparada: ${fuente.fragmentos} parte${fuente.fragmentos === 1 ? '' : 's'}.`
            : `«${fuente.nombre}» subida, pero no se pudo preparar: ${fuente.motivo || 'intenta «Preparar» en la lista'}.`,
        );
        await cargar();
        return;
      }
      const fuente = await api<Fuente>('/api/conocimiento/fuentes', {
        method: 'POST',
        body: JSON.stringify({ nombre, tipo, url, contenido }),
      });
      setNombre('');
      setUrl('');
      setContenido('');
      setAviso(`«${fuente.nombre}» añadida. Ahora hay que prepararla.`);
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
          ? `«${lista.nombre}» preparada: ${lista.fragmentos} parte${lista.fragmentos === 1 ? '' : 's'}.`
          : `«${lista.nombre}» no se pudo preparar: ${lista.motivo}`,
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
    <section className="content-page secondary-page pagina">
      <header className="page-heading secondary-heading">
        <PageTitle path="/agentes/conocimiento" />
      </header>

      <p className="pagina-bajada">
        Los documentos que tus agentes pueden citar. Se buscan por el texto que tienen, sin
        depender de nada externo: <strong>lo que no está aquí, el agente no lo sabe</strong>.
      </p>

      {error && <Notice kind="error">{error}</Notice>}
      {aviso && <Notice kind="success">{aviso}</Notice>}

      <div className="pagina-columnas">
        <article className="panel">
          <div className="panel-cabecera">
            <h2 className="panel-titulo">
              <Plus size={16} aria-hidden="true" /> Nueva fuente
            </h2>
          </div>

          <Field label="Nombre">
            <Input
              value={nombre}
              placeholder="Manual de envíos"
              onChange={(evento) => setNombre(evento.target.value)}
            />
          </Field>

          <fieldset className="opciones">
            <legend className="opciones-titulo">De dónde sale</legend>
            <label className={`opcion ${tipo === 'texto' ? 'es-activa' : ''}`}>
              <input
                type="radio"
                name="conocimiento-tipo"
                checked={tipo === 'texto'}
                onChange={() => setTipo('texto')}
              />
              <span className="opcion-texto">
                <strong>Texto pegado</strong>
                <small>Políticas, preguntas frecuentes, lo que se te ocurre.</small>
              </span>
            </label>
            <label className={`opcion ${tipo === 'url' ? 'es-activa' : ''}`}>
              <input
                type="radio"
                name="conocimiento-tipo"
                checked={tipo === 'url'}
                onChange={() => setTipo('url')}
              />
              <span className="opcion-texto">
                <strong>Desde una URL</strong>
                <small>Se descarga y se lee como texto. También PDFs con texto (no escaneos).</small>
              </span>
            </label>
            <label className={`opcion ${tipo === 'archivo' ? 'es-activa' : ''}`}>
              <input
                type="radio"
                name="conocimiento-tipo"
                checked={tipo === 'archivo'}
                onChange={() => setTipo('archivo')}
              />
              <span className="opcion-texto">
                <strong>Archivo PDF</strong>
                <small>Lo escoges de tu computadora. Hasta 10 MB. No escaneos.</small>
              </span>
            </label>
          </fieldset>

          {tipo === 'url' ? (
            <Field label="Dirección">
              <Input
                value={url}
                placeholder="https://mi-negocio.com/envios"
                onChange={(evento) => setUrl(evento.target.value)}
              />
            </Field>
          ) : tipo === 'archivo' ? (
            <Field label="Archivo">
              <input
                ref={archivoRef}
                className="input"
                type="file"
                accept="application/pdf,.pdf"
                onChange={(evento) => setArchivo(evento.target.files?.[0] ?? null)}
              />
              {archivo && (
                <p className="muted">
                  <Upload size={13} aria-hidden="true" /> {archivo.name} ·{' '}
                  {(archivo.size / 1024 / 1024).toFixed(1)} MB
                </p>
              )}
            </Field>
          ) : (
            <Field label="Texto">
              <textarea
                className="input conocimiento-texto"
                value={contenido}
                placeholder="Pega aquí las políticas, las preguntas frecuentes o el manual."
                onChange={(evento) => setContenido(evento.target.value)}
              />
            </Field>
          )}

          <Button
            onClick={() => void crear()}
            disabled={!nombre.trim() || (tipo === 'archivo' && !archivo)}
          >
            <Plus size={16} aria-hidden="true" /> Añadir fuente
          </Button>
        </article>

        <article className="panel">
          <div className="panel-cabecera">
            <h2 className="panel-titulo">
              <FileText size={16} aria-hidden="true" /> Fuentes
            </h2>
            <span className="panel-cifra">
              {fuentes.length} {fuentes.length === 1 ? 'fuente' : 'fuentes'}
            </span>
          </div>

          {cargando ? (
            <Loading />
          ) : fuentes.length === 0 ? (
            <div className="vacio">
              <strong>Todavía no hay ninguna fuente</strong>
              <p>
                Un agente sin fuentes contesta con lo que sabe y con sus herramientas, pero no cita
                nada.
              </p>
            </div>
          ) : (
            <ul className="fichas">
              {fuentes.map((fuente) => {
                const estado = ESTADOS[fuente.estado] ?? ESTADOS.pendiente;
                return (
                  <li key={fuente.id} className="ficha">
                    <div className="ficha-cabecera">
                      <span className="ficha-titulo">
                        {fuente.nombre}
                        <span className={`insignia insignia-${estado.insignia}`}>
                          {estado.nombre}
                        </span>
                      </span>
                      <div className="ficha-acciones">
                        <Button
                          size="sm"
                          variant="secondary"
                          onClick={() => void indexar(fuente)}
                          disabled={ocupada === fuente.id}
                        >
                          <RefreshCw size={14} aria-hidden="true" />
                          {fuente.estado === 'indexado' ? 'Preparar de nuevo' : 'Preparar'}
                        </Button>
                        <Button
                          size="sm"
                          variant="ghost"
                          aria-label={`Borrar ${fuente.nombre}`}
                          onClick={() => void borrar(fuente)}
                        >
                          <Trash2 size={14} aria-hidden="true" />
                        </Button>
                      </div>
                    </div>
                    <span className="ficha-meta">
                      {fuente.tipo === 'url' ? fuente.url : 'texto pegado'}
                      {fuente.estado === 'indexado'
                        ? ` · ${fuente.fragmentos} parte${fuente.fragmentos === 1 ? '' : 's'}`
                        : fuente.estado === 'error' && fuente.motivo
                          ? ` · ${fuente.motivo}`
                          : ' · falta prepararla'}
                    </span>
                  </li>
                );
              })}
            </ul>
          )}
        </article>
      </div>

      <article className="panel">
        <div className="panel-cabecera">
          <h2 className="panel-titulo">
            <Search size={16} aria-hidden="true" /> Probar una búsqueda
          </h2>
        </div>
        <p className="pista">
          Lo que saldría para una pregunta. No gasta un turno ni una llamada al modelo.
        </p>
        <div className="conocimiento-buscar">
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
            <div className="vacio">
              <strong>No encuentra nada</strong>
              <p>El agente dirá que no lo sabe.</p>
            </div>
          ) : (
            <ul className="fichas">
              {fragmentos.map((fragmento, indice) => (
                <li key={fragmento.id} className="ficha">
                  <span className="ficha-meta">
                    Cita {indice + 1} · {fragmento.fuente} · parte {fragmento.ordinal + 1}
                  </span>
                  <p className="ficha-texto">{fragmento.texto}</p>
                </li>
              ))}
            </ul>
          ))}
      </article>
    </section>
  );
}
