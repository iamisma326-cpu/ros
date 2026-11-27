import { useEffect, useState } from 'react';
import { Check, MessageSquareText, Send, CircleCheck } from '../components/icons';
import { Button, Field, Input, Loading, Notice } from '../components/ui';
import { PageTitle } from '../components/page-title';
import { api, errorMessage } from '../lib/api';
import { navigate } from '../lib/navigation';
import { textoDeMensaje } from '../shared/mensajes';
import './casos.css';

// Los casos: la conversación que la IA dejó a una persona.
//
// La bandeja es el chat; el caso es el trabajo pendiente sobre ese chat: por
// qué llegó a una persona, qué se contestó y cuándo se cerró.

export interface Caso {
  id: number;
  chatJid: string;
  agenteId: number | null;
  agenteNombre: string;
  motivo: string;
  estado: 'abierto' | 'en_curso' | 'resuelto';
  resumen: string;
  resolucion: string;
  contacto: string;
  ultimoTexto: string;
  mensajes: number;
  creado: string;
  actualizado: string;
  resueltoEn: string | null;
}

interface MensajeDeCaso {
  id: number;
  autor: 'agente' | 'persona' | 'sistema';
  texto: string;
  creado: string;
}

const FILTROS = [
  { valor: 'abierto', nombre: 'Abiertos' },
  { valor: 'en_curso', nombre: 'En curso' },
  { valor: 'resuelto', nombre: 'Resueltos' },
  { valor: '', nombre: 'Todos' },
] as const;

/** El estado del caso, escrito como lo escribe una persona. */
const ESTADOS: Record<string, { nombre: string; insignia: string }> = {
  abierto: { nombre: 'Abierto', insignia: 'error' },
  en_curso: { nombre: 'En curso', insignia: 'aviso' },
  resuelto: { nombre: 'Resuelto', insignia: 'ok' },
};

function nombreDeMotivo(motivo: string): string {
  if (motivo === 'pidio_persona') return 'pidió una persona';
  if (motivo === 'regla') return 'por una regla';
  if (motivo === 'error') return 'por un error';
  return motivo || 'sin motivo';
}

function numeroVisible(jid: string): string {
  const sinDominio = jid.split('@')[0] ?? jid;
  return sinDominio.startsWith('5') && sinDominio.length > 9 ? `+${sinDominio}` : sinDominio;
}

function hora(iso: string): string {
  const fecha = new Date(iso);
  if (Number.isNaN(fecha.getTime())) return '';
  return fecha.toLocaleString('es-PE', {
    day: '2-digit',
    month: 'short',
    hour: '2-digit',
    minute: '2-digit',
  });
}

export function Casos() {
  const [estado, setEstado] = useState<(typeof FILTROS)[number]['valor']>('abierto');
  const [casos, setCasos] = useState<Caso[]>([]);
  const [cargando, setCargando] = useState(true);
  const [error, setError] = useState('');
  const [aviso, setAviso] = useState('');
  const [abierto, setAbierto] = useState<Caso | null>(null);
  const [mensajes, setMensajes] = useState<MensajeDeCaso[]>([]);
  const [respuesta, setRespuesta] = useState('');
  const [cierre, setCierre] = useState('');
  const [reactivar, setReactivar] = useState(true);
  const [enviando, setEnviando] = useState(false);

  async function cargar(filtro = estado) {
    try {
      const datos = await api<{ casos: Caso[] }>(
        `/api/casos${filtro ? `?estado=${filtro}` : ''}`,
      );
      setCasos(datos.casos ?? []);
      setError('');
    } catch (fallo) {
      setError(errorMessage(fallo));
    } finally {
      setCargando(false);
    }
  }

  useEffect(() => {
    setCargando(true);
    void cargar(estado);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [estado]);

  async function abrirCaso(caso: Caso) {
    setAbierto(caso);
    setMensajes([]);
    setRespuesta('');
    setCierre('');
    try {
      const datos = await api<{ caso: Caso; mensajes: MensajeDeCaso[] }>(`/api/casos/${caso.id}`);
      setAbierto(datos.caso);
      setMensajes(datos.mensajes ?? []);
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  }

  async function tomar() {
    if (!abierto) return;
    try {
      const caso = await api<Caso>(`/api/casos/${abierto.id}/tomar`, { method: 'POST' });
      setAviso('El pendiente quedó en curso.');
      await abrirCaso(caso);
      await cargar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  }

  async function responder() {
    if (!abierto || !respuesta.trim()) return;
    setEnviando(true);
    setError('');
    try {
      const caso = await api<Caso>(`/api/casos/${abierto.id}/responder`, {
        method: 'POST',
        body: JSON.stringify({ texto: respuesta }),
      });
      setRespuesta('');
      setAviso('Mensaje enviado y anotado en el pendiente.');
      await abrirCaso(caso);
      await cargar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    } finally {
      setEnviando(false);
    }
  }

  async function resolver() {
    if (!abierto) return;
    try {
      const caso = await api<Caso>(`/api/casos/${abierto.id}/resolver`, {
        method: 'POST',
        body: JSON.stringify({ resolucion: cierre, reactivarIa: reactivar }),
      });
      setAviso(
        reactivar
          ? 'Caso resuelto. La IA vuelve a contestar en ese chat.'
          : 'Caso resuelto. El chat queda contigo.',
      );
      await abrirCaso(caso);
      await cargar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  }

  return (
    <section className="content-page secondary-page pagina casos">
      <header className="page-heading secondary-heading">
        <PageTitle path="/agentes/casos" />
      </header>
      <p className="pagina-bajada">
        Lo que la IA dejó para una persona. La conversación sigue en la bandeja; aquí está el
        trabajo pendiente.
      </p>

      {error && <Notice kind="error">{error}</Notice>}
      {aviso && <Notice kind="success">{aviso}</Notice>}

      <div className="casos-filtros">
        {FILTROS.map((filtro) => (
          <button
            key={filtro.valor || 'todos'}
            type="button"
            className={estado === filtro.valor ? 'es' : ''}
            onClick={() => setEstado(filtro.valor)}
          >
            {filtro.nombre}
          </button>
        ))}
      </div>

      <div className="casos-lienzo">
        {cargando ? (
          <Loading />
        ) : casos.length === 0 ? (
          <div className="vacio casos-vacio">
            <strong>
              {estado === 'abierto' ? 'No hay pendientes' : 'No hay pendientes con este filtro'}
            </strong>
            <p>
              Un pendiente aparece cuando un chat pasa a una persona: el cliente pidió hablar con
              alguien, una regla lo mandó a un agente, o la IA no pudo seguir. El chat sigue en
              la bandeja; aquí queda el trabajo pendiente.
            </p>
          </div>
        ) : (
          <>
            <div className="casos-lista">
              <ul>
                {casos.map((caso) => (
                  <li key={caso.id}>
                    <button
                      type="button"
                      className={abierto?.id === caso.id ? 'es' : ''}
                      onClick={() => void abrirCaso(caso)}
                    >
                      <span className="caso-fila-cabecera">
                        <strong>{caso.contacto || numeroVisible(caso.chatJid)}</strong>
                        <span
                          className={`insignia insignia-${
                            ESTADOS[caso.estado]?.insignia ?? 'neutra'
                          }`}
                        >
                          {ESTADOS[caso.estado]?.nombre ?? caso.estado}
                        </span>
                      </span>
                      <span className="caso-fila-motivo">
                        {nombreDeMotivo(caso.motivo)}
                        {caso.agenteNombre ? ` · ${caso.agenteNombre}` : ''}
                      </span>
                      {caso.ultimoTexto && (
                        <span className="caso-fila-ultimo">{textoDeMensaje(caso.ultimoTexto)}</span>
                      )}
                      <span className="caso-fila-hora">{hora(caso.actualizado)}</span>
                    </button>
                  </li>
                ))}
              </ul>
            </div>

            <div className="casos-detalle">
              {!abierto ? (
                <div className="vacio">
                  <strong>Elige un pendiente</strong>
                  <p>Verás su historia y podrás contestarle al cliente.</p>
                </div>
              ) : (
                <>
              <header className="caso-cabecera">
                <div>
                  <strong>{abierto.contacto || numeroVisible(abierto.chatJid)}</strong>
                  <small>
                    {nombreDeMotivo(abierto.motivo)} · abierto el {hora(abierto.creado)}
                  </small>
                </div>
                <div className="caso-acciones">
                  <Button variant="ghost" onClick={() => navigate(`/inbox/${abierto.chatJid}`)}>
                    <MessageSquareText size={16} aria-hidden="true" /> Ver chat
                  </Button>
                  {abierto.estado === 'abierto' && (
                    <Button variant="secondary" onClick={() => void tomar()}>
                      <CircleCheck size={16} aria-hidden="true" /> Tomar
                    </Button>
                  )}
                </div>
              </header>

              <ul className="caso-hilo">
                {mensajes.map((mensaje) => (
                  <li key={mensaje.id} className={`caso-mensaje es-${mensaje.autor}`}>
                    <span>{mensaje.texto}</span>
                    <small>{hora(mensaje.creado)}</small>
                  </li>
                ))}
              </ul>

              {abierto.estado === 'resuelto' ? (
                <p className="caso-cerrado">
                  Resuelto: {abierto.resolucion || 'sin nota'} · {abierto.resueltoEn ? hora(abierto.resueltoEn) : ''}
                </p>
              ) : (
                <>
                  <div className="caso-responder">
                    <Field label="Responder al cliente">
                      <Input
                        value={respuesta}
                        placeholder="Te llamo en 5 minutos."
                        onChange={(evento) => setRespuesta(evento.target.value)}
                        onKeyDown={(evento) => {
                          if (evento.key === 'Enter') void responder();
                        }}
                      />
                    </Field>
                    <Button onClick={() => void responder()} disabled={enviando || !respuesta.trim()}>
                      <Send size={16} aria-hidden="true" /> Enviar
                    </Button>
                  </div>

                  <div className="caso-resolver">
                    <Field label="Cómo se resolvió">
                      <Input
                        value={cierre}
                        placeholder="Se atendió por teléfono"
                        onChange={(evento) => setCierre(evento.target.value)}
                      />
                    </Field>
                    <label className="caso-reactivar">
                      <input
                        type="checkbox"
                        checked={reactivar}
                        onChange={(evento) => setReactivar(evento.target.checked)}
                      />
                      <span>Devolver el chat a la IA</span>
                    </label>
                    <Button variant="secondary" onClick={() => void resolver()}>
                      <Check size={16} aria-hidden="true" /> Resolver
                    </Button>
                  </div>
                </>
              )}
            </>
          )}
            </div>
          </>
        )}
      </div>
    </section>
  );
}
