import { useEffect, useRef, useState } from 'react';
import { MessageSquareText, Plus, Send, Trash2 } from '../components/icons';
import { Button, Field, Input, Loading, Notice } from '../components/ui';
import { PageTitle } from '../components/page-title';
import { api, errorMessage } from '../lib/api';
import './plantillas.css';

// Las plantillas de WhatsApp.
//
// No son las respuestas rápidas que se pegan en el compositor: son mensajes
// registrados y aprobados en Meta, con huecos numerados, y son lo único que
// se puede enviar pasadas 24 horas desde el último mensaje del cliente.
// Aquí se escriben y se marcan como aprobadas; la aprobación real ocurre en
// el panel de Meta.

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

const CATEGORIAS = [
  { valor: 'UTILITY', nombre: 'Utilidad', ayuda: 'Pedidos, citas, avisos. Fuera de la ventana de 24 h.' },
  { valor: 'MARKETING', nombre: 'Marketing', ayuda: 'Promociones y novedades. Necesita plantilla aprobada.' },
  {
    valor: 'AUTHENTICATION',
    nombre: 'Autenticación',
    ayuda: 'Códigos de verificación y avisos de seguridad.',
  },
] as const;

const ESTADOS = [
  { valor: 'borrador', nombre: 'Borrador', insignia: 'neutra' },
  { valor: 'aprobada', nombre: 'Aprobada', insignia: 'ok' },
  { valor: 'rechazada', nombre: 'Rechazada', insignia: 'error' },
] as const;

/** Los huecos que aparecen en un texto: `{{1}}`, `{{2}}`… */
function huecosDe(texto: string): string[] {
  const vistos = new Set<string>();
  for (const coincidencia of texto.matchAll(/\{\{(\d+)\}\}/g)) vistos.add(coincidencia[1]);
  return [...vistos].sort((a, b) => Number(a) - Number(b));
}

/**
 * Un texto con sus huecos marcados.
 *
 * `{{1}}` en mitad de una frase se lee como ruido —dos llaves y un número— y
 * hace imposible ver de un vistazo qué se rellena al enviar. Cada hueco se
 * pinta como una etiqueta con su número; el texto de alrededor sigue siendo
 * texto.
 */
function ConHuecos({ texto }: { texto: string }) {
  const partes = texto.split(/(\{\{\d+\}\})/g);
  return (
    <>
      {partes.map((parte, indice) => {
        const hueco = /^\{\{(\d+)\}\}$/.exec(parte);
        return hueco ? (
          <span className="hueco" key={indice}>
            {hueco[1]}
          </span>
        ) : (
          <span key={indice}>{parte}</span>
        );
      })}
    </>
  );
}

function fechaLarga(iso: string): string {
  const fecha = new Date(iso);
  if (Number.isNaN(fecha.getTime())) return '';
  return fecha.toLocaleDateString('es-PE', { day: 'numeric', month: 'long' });
}

export function Plantillas() {
  const [plantillas, setPlantillas] = useState<Plantilla[]>([]);
  const [cargando, setCargando] = useState(true);
  const [error, setError] = useState('');
  const [aviso, setAviso] = useState('');
  const [nombre, setNombre] = useState('');
  const [cuerpo, setCuerpo] = useState('');
  const [categoria, setCategoria] = useState<string>('UTILITY');
  const [estado, setEstado] = useState<string>('borrador');
  const cuerpoRef = useRef<HTMLTextAreaElement>(null);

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
      setAviso(`«${plantilla.nombre}» guardada. Ya está en Clientes › Plantillas.`);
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

  /** Mete un hueco en el punto donde está el cursor. */
  function meterHueco(numero: number) {
    const token = `{{${numero}}}`;
    const campo = cuerpoRef.current;
    if (!campo) {
      setCuerpo((actual) => `${actual}${token}`);
      return;
    }
    const inicio = campo.selectionStart ?? cuerpo.length;
    const fin = campo.selectionEnd ?? inicio;
    setCuerpo(`${cuerpo.slice(0, inicio)}${token}${cuerpo.slice(fin)}`);
    requestAnimationFrame(() => {
      campo.focus();
      const cursor = inicio + token.length;
      campo.setSelectionRange(cursor, cursor);
    });
  }

  const huecos = huecosDe(cuerpo);
  const puedeGuardar = nombre.trim().length > 0 && cuerpo.trim().length > 0;

  return (
    <section className="content-page secondary-page pagina">
      <header className="page-heading secondary-heading">
        <PageTitle path="/channels/plantillas" />
      </header>

      <p className="pagina-bajada">
        Los mensajes que WhatsApp deja enviar cuando el cliente lleva <strong>más de 24 horas</strong>{' '}
        en silencio. Los huecos se numeran y se rellenan al enviar, así que el mismo texto sirve para
        distintos pedidos.
      </p>

      {error && <Notice kind="error">{error}</Notice>}
      {aviso && <Notice kind="success">{aviso}</Notice>}

      <div className="pagina-columnas">
        <article className="panel">
          <div className="panel-cabecera">
            <h2 className="panel-titulo">
              <Plus size={16} aria-hidden="true" /> Nueva plantilla
            </h2>
          </div>

          <Field
            label="Nombre de la plantilla"
            hint="Es el nombre que verás en el aviso de WhatsApp. Solo admite minúsculas, números y guion bajo, sin espacios ni tildes: por eso parece un código (pedido_en_camino)."
          >
            <Input
              value={nombre}
              placeholder="pedido_en_camino"
              onChange={(evento) => setNombre(evento.target.value)}
            />
          </Field>

          <fieldset className="opciones">
            <legend className="opciones-titulo">Para qué sirve</legend>
            {CATEGORIAS.map((opcion) => (
              <label
                key={opcion.valor}
                className={`opcion ${categoria === opcion.valor ? 'es-activa' : ''}`}
              >
                <input
                  type="radio"
                  name="plantilla-categoria"
                  value={opcion.valor}
                  checked={categoria === opcion.valor}
                  onChange={() => setCategoria(opcion.valor)}
                />
                <span className="opcion-texto">
                  <strong>{opcion.nombre}</strong>
                  <small>{opcion.ayuda}</small>
                </span>
              </label>
            ))}
          </fieldset>

          <Field
            label="En qué punto está"
            hint="Solo se marca como «Aprobada» cuando WhatsApp ya la aprobó. Mientras la estás escribiendo, déjala en «Borrador»."
          >
            <select
              className="input"
              value={estado}
              onChange={(evento) => setEstado(evento.target.value)}
            >
              {ESTADOS.map((opcion) => (
                <option key={opcion.valor} value={opcion.valor}>
                  {opcion.nombre}
                </option>
              ))}
            </select>
          </Field>

          <Field label="Texto del mensaje">
            <textarea
              ref={cuerpoRef}
              className="input plantillas-cuerpo"
              value={cuerpo}
              placeholder="Hola, tu pedido sale mañana y llega en 48 horas."
              onChange={(evento) => setCuerpo(evento.target.value)}
            />
          </Field>

          <div className="marcadores">
            <span className="pista">Deja un hueco aquí (se rellena al enviar):</span>
            {[1, 2, 3].map((numero) => (
              <button
                key={numero}
                type="button"
                className="marcador"
                onClick={() => meterHueco(numero)}
              >
                + {numero}
              </button>
            ))}
          </div>

          {cuerpo.trim() ? (
            <div className="plantillas-previa">
              <span className="plantillas-previa-titulo">Así se verá</span>
              <p className="ficha-texto">
                <ConHuecos texto={cuerpo} />
              </p>
              {huecos.length ? (
                <p className="plantillas-previa-pie">
                  {huecos.length === 1
                    ? 'Tienes 1 hueco (el 1)'
                    : `Tienes ${huecos.length} huecos (${huecos.join(', ')})`}
                  . Al enviar se rellenan en orden, con lo que se escriba en ese momento.
                </p>
              ) : (
                <p className="plantillas-previa-pie">
                  Sin huecos: el texto se manda tal cual, sin que nadie lo rellene.
                </p>
              )}
            </div>
          ) : null}

          <Button onClick={() => void crear()} disabled={!puedeGuardar}>
            <Plus size={16} aria-hidden="true" /> Guardar plantilla
          </Button>
        </article>

        <article className="panel">
          <div className="panel-cabecera">
            <h2 className="panel-titulo">
              <MessageSquareText size={16} aria-hidden="true" /> Tus plantillas
            </h2>
            <span className="panel-cifra">
              {plantillas.length} {plantillas.length === 1 ? 'plantilla' : 'plantillas'}
            </span>
          </div>

          {cargando ? (
            <Loading />
          ) : plantillas.length === 0 ? (
            <div className="vacio">
              <strong>Todavía no hay ninguna plantilla</strong>
              <p>
                Sin plantillas, pasadas las 24 horas solo puedes contestar cuando el cliente vuelva a
                escribir.
              </p>
            </div>
          ) : (
            <ul className="fichas">
              {plantillas.map((plantilla) => {
                const insignia = ESTADOS.find((opcion) => opcion.valor === plantilla.estado);
                return (
                  <li key={plantilla.id} className="ficha">
                    <div className="ficha-cabecera">
                      <span className="ficha-titulo">
                        {plantilla.nombre}
                        <span
                          className={`insignia insignia-${insignia?.insignia ?? 'neutra'}`}
                        >
                          {insignia?.nombre ?? plantilla.estado}
                        </span>
                      </span>
                      <div className="ficha-acciones">
                        <Button
                          variant="ghost"
                          size="sm"
                          aria-label={`Borrar ${plantilla.nombre}`}
                          onClick={() => void borrar(plantilla)}
                        >
                          <Trash2 size={14} aria-hidden="true" />
                        </Button>
                      </div>
                    </div>
                    <p className="ficha-texto">
                      <ConHuecos texto={plantilla.cuerpo} />
                    </p>
                    <span className="ficha-meta">
                      {plantilla.variables
                        ? `${plantilla.variables} por rellenar`
                        : 'sin nada que rellenar'}
                      {' · '}
                      {CATEGORIAS.find((opcion) => opcion.valor === plantilla.categoria)?.nombre ??
                        'Utilidad'}
                      {plantilla.creado ? ` · creada el ${fechaLarga(plantilla.creado)}` : ''}
                    </span>
                  </li>
                );
              })}
            </ul>
          )}

          <p className="pista plantillas-nota">
            <Send size={13} aria-hidden="true" /> Para enviarla: abre una conversación en la
            bandeja y pulsa «Plantilla». Los huecos se rellenan allí mismo.
          </p>
        </article>
      </div>
    </section>
  );
}
