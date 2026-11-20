import { useCallback, useEffect, useState } from 'react';
import { ArrowLeft, MessageSquare, UserRound } from '../components/icons';
import { Button, Field, Input, Loading, Notice, Switch } from '../components/ui';
import { api, errorMessage } from '../lib/api';
import { formatDateTime } from '../lib/date-format';
import { navigate } from '../lib/navigation';
import { nombreVisible, type FichaContacto } from '../shared/contactos';
import { dinero } from '../shared/ventas';

// La ficha del contacto: quien es, que se le vendio y si se le puede escribir.
//
// El aviso de veto va arriba y no se puede tapar: si el contacto esta bloqueado o
// pidio no recibir mensajes, la pantalla lo dice antes que cualquier otra cosa.
// Un veto invisible es un veto que alguien va a saltarse sin saberlo.

export function Contacto({ jid }: { jid: string }) {
  const [ficha, setFicha] = useState<FichaContacto | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [cargando, setCargando] = useState(true);
  const [guardando, setGuardando] = useState(false);

  const [nombre, setNombre] = useState('');
  const [alias, setAlias] = useState('');
  const [numero, setNumero] = useState('');
  const [notas, setNotas] = useState('');
  const [bloqueado, setBloqueado] = useState(false);
  const [recusa, setRecusa] = useState(false);

  const cargar = useCallback(async () => {
    setCargando(true);
    try {
      const datos = await api<FichaContacto>(`/api/contactos/${encodeURIComponent(jid)}`);
      setFicha(datos);
      setNombre(datos.contacto.nombre);
      setAlias(datos.contacto.alias);
      setNumero(datos.contacto.numero);
      setNotas(datos.contacto.notas);
      setBloqueado(datos.contacto.bloqueado);
      setRecusa(Boolean(datos.contacto.recusa));
      setError(null);
    } catch (fallo) {
      setError(errorMessage(fallo));
    } finally {
      setCargando(false);
    }
  }, [jid]);

  useEffect(() => {
    void cargar();
  }, [cargar]);

  const guardar = async () => {
    setGuardando(true);
    setError(null);
    try {
      await api(`/api/contactos/${encodeURIComponent(jid)}`, {
        method: 'PATCH',
        body: JSON.stringify({ nombre, alias, numero, notas, bloqueado, recusa }),
      });
      await cargar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    } finally {
      setGuardando(false);
    }
  };

  if (cargando && !ficha) return <Loading label="Cargando el contacto" />;

  if (!ficha) {
    return (
      <section className="content-page secondary-page contacto-pagina">
        <Button variant="outline" onClick={() => navigate('/ventas')}>
          <ArrowLeft size={16} aria-hidden="true" /> Volver a ventas
        </Button>
        <Notice kind="error">{error ?? 'No pude abrir el contacto.'}</Notice>
      </section>
    );
  }

  const c = ficha.contacto;

  return (
    <section className="content-page secondary-page contacto-pagina">
      <div className="contacto-cabecera">
        <Button variant="outline" onClick={() => navigate('/ventas')}>
          <ArrowLeft size={16} aria-hidden="true" /> Volver
        </Button>
        <div>
          <h1 className="page-title">{nombreVisible(c)}</h1>
          <p className="contacto-resumen">
            {c.numero || 'telefono sin identificar'}
            {c.recusa ? ' · pidio no recibir mensajes' : ''}
            {c.bloqueado ? ' · bloqueado' : ''}
          </p>
        </div>
      </div>

      {!ficha.puedeResponder && (
        <Notice kind="error">
          No se le puede escribir: {ficha.motivoDelVeto}. Levantarlo es decision del dueno, no del
          agente.
        </Notice>
      )}

      {error && <Notice kind="error">{error}</Notice>}

      <section className="contacto-bloque">
        <h2>
          <UserRound size={16} aria-hidden="true" /> Datos
        </h2>
        <div className="contacto-rejilla">
          <Field label="Nombre">
            <Input value={nombre} onChange={(evento) => setNombre(evento.target.value)} />
          </Field>
          <Field label="Alias">
            <Input
              value={alias}
              onChange={(evento) => setAlias(evento.target.value)}
              placeholder="como le dices tu"
            />
          </Field>
          <Field label="Telefono" hint="formato internacional: +51999888777">
            <Input value={numero} onChange={(evento) => setNumero(evento.target.value)} />
          </Field>
        </div>
        <Field label="Notas">
          <textarea
            className="input contacto-notas"
            value={notas}
            onChange={(evento) => setNotas(evento.target.value)}
            rows={3}
            placeholder="lo que no cabe en un campo: como llegó, qué pidió, qué no quiere"
          />
        </Field>
        <div className="contacto-interruptores">
          <label className="contacto-interruptor">
            <Switch checked={bloqueado} onCheckedChange={setBloqueado} />
            <span>
              Bloqueado
              <small>no se le escribe nada, ni respuestas</small>
            </span>
          </label>
          <label className="contacto-interruptor">
            <Switch checked={recusa} onCheckedChange={setRecusa} />
            <span>
              Pidio no recibir mensajes
              <small>se le puede contestar, pero no entra en ninguna campania</small>
            </span>
          </label>
        </div>
        <div className="contacto-acciones">
          <Button onClick={() => void guardar()} disabled={guardando}>
            {guardando ? 'Guardando…' : 'Guardar cambios'}
          </Button>
          <span className="contacto-jid">{c.jid}</span>
        </div>
      </section>

      <section className="contacto-bloque">
        <h2>
          <MessageSquare size={16} aria-hidden="true" /> Negocios ({ficha.negocios.length})
        </h2>
        {ficha.negocios.length === 0 ? (
          <p className="contacto-vacia">
            Todavia no hay ningun negocio. Se abre solo cuando escriba por WhatsApp.
          </p>
        ) : (
          <ul className="contacto-negocios">
            {ficha.negocios.map((negocio) => (
              <li key={negocio.id} data-estado={negocio.estado}>
                <button
                  type="button"
                  className="contacto-negocio-titulo contacto-enlace"
                  onClick={() => navigate(`/negocios/${encodeURIComponent(negocio.id)}`)}
                >
                  {negocio.titulo}
                </button>
                <span className="contacto-negocio-valor">
                  {dinero(negocio.valorCentavos, negocio.moneda)}
                </span>
                <span className="contacto-negocio-estado">{negocio.estado}</span>
                <span className="contacto-negocio-fecha">
                  {formatDateTime(negocio.cerradoEn ?? negocio.creado)}
                </span>
              </li>
            ))}
          </ul>
        )}
      </section>

      <section className="contacto-bloque">
        <h2>Conversacion</h2>
        {ficha.mensajes.length === 0 ? (
          <p className="contacto-vacia">Sin mensajes guardados.</p>
        ) : (
          <ol className="contacto-mensajes">
            {ficha.mensajes
              .slice()
              .reverse()
              .map((mensaje) => (
                <li key={mensaje.msgId} data-mio={mensaje.desdeMi}>
                  <span className="contacto-mensaje-cuando">{formatDateTime(mensaje.momento)}</span>
                  <span className="contacto-mensaje-texto">
                    {mensaje.texto || `(${mensaje.tipo})`}
                  </span>
                </li>
              ))}
          </ol>
        )}
      </section>

      <section className="contacto-bloque">
        <h2>Lo ultimo que paso</h2>
        {ficha.actividades.length === 0 ? (
          <p className="contacto-vacia">Sin actividad.</p>
        ) : (
          <ol className="contacto-actividades">
            {ficha.actividades.map((actividad) => (
              <li key={actividad.id} data-autor={actividad.autor}>
                <span className="contacto-actividad-cuando">{formatDateTime(actividad.cuando)}</span>
                <span className="contacto-actividad-que">{actividad.nombre}</span>
              </li>
            ))}
          </ol>
        )}
      </section>
    </section>
  );
}
