import { useCallback, useEffect, useState } from 'react';
import { ArrowLeft, Briefcase, ListChecks, MessageSquare, UserRound } from '../components/icons';
import { Button, Field, Input, Loading, Notice, Switch } from '../components/ui';
import { api, errorMessage } from '../lib/api';
import { formatDateTime } from '../lib/date-format';
import { navigate } from '../lib/navigation';
import { limpiarVolverAlChat, volverAlChat } from '../lib/volver-al-chat';
import { nombreVisible, numeroDe, type FichaContacto } from '../shared/contactos';
import { dinero, type EmbudoVentas } from '../shared/ventas';

// La ficha del contacto: quien es, que se le vendio y si se le puede escribir.
//
// El aviso de veto va arriba y no se puede tapar: si el contacto esta bloqueado o
// pidio no recibir mensajes, la pantalla lo dice antes que cualquier otra cosa.
// Un veto invisible es un veto que alguien va a saltarse sin saberlo.

export function Contacto({ jid }: { jid: string }) {
  // Si la ficha se abrió desde un chat de la bandeja, atrás es ese chat.
  const [deChat] = useState(() => volverAlChat());
  useEffect(() => () => limpiarVolverAlChat(), []);
  const [ficha, setFicha] = useState<FichaContacto | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [cargando, setCargando] = useState(true);
  const [guardando, setGuardando] = useState(false);
  // Empresa del contacto, tareas y conversación: lo que hace falta para que la
  // ficha sea de verdad un 360 y no solo la ficha de contacto.
  const [empresas, setEmpresas] = useState<{ id: string; nombre: string }[]>([]);
  const [empresaId, setEmpresaId] = useState('');
  const [tareas, setTareas] = useState<
    { id: number; titulo: string; estado: string; vence?: string }[]
  >([]);
  // Las tareas solo existen para chats de persona: en un grupo el backend lo
  // dice y mejor se cuenta, que si no parece que no hay ninguna.
  const [tareasAviso, setTareasAviso] = useState('');
  const [guardandoEmpresa, setGuardandoEmpresa] = useState(false);
  const [embudos, setEmbudos] = useState<EmbudoVentas[]>([]);
  const [nuevoNegocio, setNuevoNegocio] = useState(false);
  const [negocioTitulo, setNegocioTitulo] = useState('');
  const [negocioValor, setNegocioValor] = useState('');
  const [guardandoNegocio, setGuardandoNegocio] = useState(false);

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
      setEmpresaId(datos.contacto.empresaId ?? '');
      setError(null);
      // La empresa y las tareas van aparte: si una de las dos falla, la ficha
      // sigue mostrando el contacto en vez de quedarse en blanco.
      const [listaEmpresas, listaTareas, listaEmbudos] = await Promise.allSettled([
        api<{ empresas: { id: string; nombre: string }[] }>('/api/crm/empresas'),
        api<{ tareas: { id: number; titulo: string; estado: string; vence?: string }[] }>(
          `/api/tareas?contacto=${encodeURIComponent(jid)}`,
        ),
        api<{ embudos: EmbudoVentas[] }>('/api/ventas/embudos'),
      ]);
      if (listaEmpresas.status === 'fulfilled') setEmpresas(listaEmpresas.value.empresas ?? []);
      if (listaTareas.status === 'fulfilled') {
        setTareas(listaTareas.value.tareas ?? []);
        setTareasAviso('');
      } else {
        setTareasAviso(errorMessage(listaTareas.reason));
      }
      if (listaEmbudos.status === 'fulfilled') setEmbudos(listaEmbudos.value.embudos ?? []);
    } catch (fallo) {
      setError(errorMessage(fallo));
    } finally {
      setCargando(false);
    }
  }, [jid]);

  useEffect(() => {
    void cargar();
  }, [cargar]);

  const asignarEmpresa = async (empresa: string) => {
    setGuardandoEmpresa(true);
    setError(null);
    try {
      await api(`/api/crm/contactos/${encodeURIComponent(jid)}/empresa`, {
        method: 'POST',
        body: JSON.stringify({ empresaId: empresa }),
      });
    } catch (fallo) {
      setError(errorMessage(fallo));
      setEmpresaId(ficha?.contacto.empresaId ?? '');
    } finally {
      setGuardandoEmpresa(false);
    }
  };

  const crearNegocio = async () => {
    const embudo = embudos.find((item) => !item.archivado && item.etapas?.length);
    const etapa = embudo?.etapas?.find((item) => !item.archivada);
    if (!embudo || !etapa) {
      setError('No hay ningún embudo con etapas para abrir el negocio.');
      return;
    }
    const titulo = negocioTitulo.trim();
    if (!titulo) return;
    setGuardandoNegocio(true);
    setError(null);
    try {
      const valor = Number(negocioValor.replace(',', '.'));
      await api('/api/ventas/negocios', {
        method: 'POST',
        body: JSON.stringify({
          embudoId: embudo.id,
          etapaId: etapa.id,
          contactoJid: jid,
          titulo,
          valorCentavos: Number.isFinite(valor) && valor > 0 ? Math.round(valor * 100) : null,
          moneda: embudo.moneda || 'PEN',
          campos: {},
          origen: 'crm',
        }),
      });
      setNegocioTitulo('');
      setNegocioValor('');
      setNuevoNegocio(false);
      await cargar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    } finally {
      setGuardandoNegocio(false);
    }
  };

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
        <Button
          variant="outline"
          onClick={() => {
            limpiarVolverAlChat();
            navigate(deChat ? `/inbox/${encodeURIComponent(deChat)}` : '/crm/contactos');
          }}
        >
          <ArrowLeft size={16} aria-hidden="true" />
          {deChat ? 'Volver al chat' : 'Volver a clientes'}
        </Button>
        <Notice kind="error">{error ?? 'No pude abrir el contacto.'}</Notice>
      </section>
    );
  }

  const c = ficha.contacto;

  return (
    <section className="content-page secondary-page contacto-pagina">
      <div className="contacto-cabecera">
        <Button
          variant="outline"
          onClick={() => {
            limpiarVolverAlChat();
            navigate(deChat ? `/inbox/${encodeURIComponent(deChat)}` : '/crm/contactos');
          }}
        >
          <ArrowLeft size={16} aria-hidden="true" />
          {deChat ? 'Volver al chat' : 'Volver a clientes'}
        </Button>
        <div>
          <h1 className="page-title">{nombreVisible(c)}</h1>
          <p className="contacto-resumen">
            {c.numero || 'teléfono sin identificar'}
            {c.recusa ? ' · pidió no recibir mensajes' : ''}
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
              placeholder="cómo le dices tú"
            />
          </Field>
          <Field label="Teléfono" hint="Con el prefijo del país: +51 999888777.">
            <Input value={numero} onChange={(evento) => setNumero(evento.target.value)} />
          </Field>
        </div>
        <Field label="Notas">
          <textarea
            className="input contacto-notas"
            value={notas}
            onChange={(evento) => setNotas(evento.target.value)}
            rows={3}
            placeholder="Lo que no cabe en un campo: cómo llegó, qué pidió, qué no quiere"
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
              Pidió no recibir mensajes
              <small>Se le puede contestar, pero no entra en ninguna campaña</small>
            </span>
          </label>
        </div>
        <div className="contacto-acciones">
          <Button onClick={() => void guardar()} disabled={guardando}>
            {guardando ? 'Guardando…' : 'Guardar cambios'}
          </Button>
          <span className="contacto-jid">{numeroDe(c.jid)}</span>
        </div>
      </section>

      <section className="contacto-bloque">
        <h2>
          <Briefcase size={16} aria-hidden="true" /> Empresas{' '}
          <span className="contacto-titulo-nota">de este contacto</span>
        </h2>
        <div className="contacto-empresa">
          <select
            className="input"
            aria-label="Empresa del contacto"
            value={empresaId}
            disabled={guardandoEmpresa}
            onChange={(evento) => {
              const valor = evento.target.value;
              setEmpresaId(valor);
              void asignarEmpresa(valor);
            }}
          >
            <option value="">Sin empresa</option>
            {empresas.map((empresa) => (
              <option key={empresa.id} value={empresa.id}>
                {empresa.nombre}
              </option>
            ))}
          </select>
          {guardandoEmpresa && <span className="contacto-vacia">Guardando…</span>}
        </div>
      </section>

      <section className="contacto-bloque">
        <h2>
          <ListChecks size={16} aria-hidden="true" /> Tareas ({tareas.length})
        </h2>
        {tareasAviso ? (
          <p className="contacto-vacia">{tareasAviso}</p>
        ) : tareas.length === 0 ? (
          <p className="contacto-vacia">No hay tareas de este contacto.</p>
        ) : (
          <ul className="contacto-negocios">
            {tareas.map((tarea) => (
              <li key={tarea.id}>
                <span className="contacto-negocio-titulo">{tarea.titulo}</span>
                <span className="contacto-negocio-estado">{tarea.estado}</span>
                {tarea.vence && (
                  <span className="contacto-negocio-fecha">Vence {formatDateTime(tarea.vence)}</span>
                )}
              </li>
            ))}
          </ul>
        )}
      </section>

      <section className="contacto-bloque">
        <h2>
          <MessageSquare size={16} aria-hidden="true" /> Negocios ({ficha.negocios.length})
          <Button
            variant="outline"
            size="sm"
            aria-pressed={nuevoNegocio}
            onClick={() => setNuevoNegocio((valor) => !valor)}
          >
            Nuevo negocio
          </Button>
        </h2>
        {nuevoNegocio && (
          <div className="contacto-nuevo-negocio">
            <Input
              aria-label="Título del negocio"
              placeholder="Ej.: Pack mayorista de tazas"
              value={negocioTitulo}
              onChange={(evento) => setNegocioTitulo(evento.target.value)}
              maxLength={160}
            />
            <Input
              aria-label="Valor del negocio"
              placeholder="Valor (opcional)"
              inputMode="decimal"
              value={negocioValor}
              onChange={(evento) => setNegocioValor(evento.target.value)}
            />
            <Button
              onClick={() => void crearNegocio()}
              disabled={!negocioTitulo.trim() || guardandoNegocio}
            >
              {guardandoNegocio ? 'Abriendo…' : 'Abrir negocio'}
            </Button>
          </div>
        )}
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
        <h2>
          Conversacion
          <Button
            variant="outline"
            size="sm"
            onClick={() => navigate(`/inbox/${encodeURIComponent(c.jid)}`)}
          >
            Abrir en la bandeja
          </Button>
        </h2>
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
