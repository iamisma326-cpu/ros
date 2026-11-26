import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react';
import { Briefcase, Plus, Search, Trash2, Users } from '../components/icons';
import { ImportarCsv } from '../components/importar-csv';
import { Button, Field, Input, Loading, Notice } from '../components/ui';
import { PageTitle } from '../components/page-title';
import { api, errorMessage } from '../lib/api';
import { navigate } from '../lib/navigation';
import { Ventas } from './ventas';
import './crm.css';

// El CRM: la lista de contactos con su contexto y las empresas a las que
// pertenecen.
//
// Tres secciones: contactos, empresas y el embudo (que es el tablero de
// ventas de siempre). Cada contacto lleva su empresa, sus etiquetas, lo que
// tiene sin leer y los negocios abiertos, para no tener que abrirlo todo.

export type SeccionCrm = 'contactos' | 'empresas' | 'embudo';

interface ContactoCrm {
  jid: string;
  numero: string;
  nombre: string;
  alias: string;
  notas: string;
  bloqueado: boolean;
  recusa: string | null;
  empresaId: string | null;
  empresaNombre: string;
  etiquetas: string[];
  noLeidos: number;
  ultimoTexto: string;
  ultimoAt: string | null;
  negociosAbiertos: number;
  creado: string;
}

interface ListadoContactos {
  contactos: ContactoCrm[];
  total: number;
  limite: number;
  offset: number;
}

interface EmpresaCrm {
  id: string;
  nombre: string;
  identificacion: string;
  sector: string;
  telefono: string;
  notas: string;
  contactos: number;
  negociosAbiertos: number;
}

export function Crm({ seccion }: { seccion: SeccionCrm }) {
  // La mascota flotante se aparta en el CRM: los selectores de empresa viven
  // pegados a la derecha y la tapaba.
  useEffect(() => {
    document.documentElement.dataset.mascotaOculta = '1';
    return () => {
      delete document.documentElement.dataset.mascotaOculta;
    };
  }, []);

  return (
    <div className="crm-page">
      <PageTitle path="/crm" />
      <nav className="crm-tabs" aria-label="Secciones del CRM">
        <a
          href="/crm/contactos"
          className={`crm-tab ${seccion === 'contactos' ? 'is-active' : ''}`}
          aria-current={seccion === 'contactos' ? 'page' : undefined}
          onClick={(event) => {
            event.preventDefault();
            navigate('/crm/contactos');
          }}
        >
          <Users size={15} aria-hidden="true" />
          Contactos
        </a>
        <a
          href="/crm/empresas"
          className={`crm-tab ${seccion === 'empresas' ? 'is-active' : ''}`}
          aria-current={seccion === 'empresas' ? 'page' : undefined}
          onClick={(event) => {
            event.preventDefault();
            navigate('/crm/empresas');
          }}
        >
          <Briefcase size={15} aria-hidden="true" />
          Empresas
        </a>
        <a
          href="/crm/embudo"
          className={`crm-tab ${seccion === 'embudo' ? 'is-active' : ''}`}
          aria-current={seccion === 'embudo' ? 'page' : undefined}
          onClick={(event) => {
            event.preventDefault();
            navigate('/crm/embudo');
          }}
        >
          Embudo
        </a>
      </nav>
      {seccion === 'contactos' ? (
        <Contactos />
      ) : seccion === 'empresas' ? (
        <Empresas />
      ) : (
        <Ventas />
      )}
    </div>
  );
}

function iniciales(nombre: string) {
  const limpio = nombre.trim();
  if (!limpio) return '?';
  const partes = limpio.split(/\s+/);
  if (partes.length === 1) return partes[0].slice(0, 2).toUpperCase();
  return (partes[0][0] + partes[1][0]).toUpperCase();
}

function Contactos() {
  const [busqueda, setBusqueda] = useState('');
  const [busquedaAplicada, setBusquedaAplicada] = useState('');
  const [filtro, setFiltro] = useState<'todos' | 'sinLeer' | 'optOut'>('todos');
  const [listado, setListado] = useState<ListadoContactos | null>(null);
  const [empresas, setEmpresas] = useState<EmpresaCrm[]>([]);
  const [cargando, setCargando] = useState(true);
  const [error, setError] = useState('');

  useEffect(() => {
    const timer = window.setTimeout(() => setBusquedaAplicada(busqueda.trim()), 250);
    return () => window.clearTimeout(timer);
  }, [busqueda]);

  const cargar = useCallback(async () => {
    setCargando(true);
    const consulta = new URLSearchParams({ limite: '60' });
    if (busquedaAplicada) consulta.set('busqueda', busquedaAplicada);
    if (filtro === 'sinLeer') consulta.set('sinLeer', '1');
    if (filtro === 'optOut') consulta.set('optOut', '1');
    try {
      const [datos, listaEmpresas] = await Promise.all([
        api<ListadoContactos>(`/api/crm/contactos?${consulta.toString()}`),
        api<{ empresas: EmpresaCrm[] }>('/api/crm/empresas'),
      ]);
      setListado(datos);
      setEmpresas(listaEmpresas.empresas ?? []);
      setError('');
    } catch (fallo) {
      setError(errorMessage(fallo));
    } finally {
      setCargando(false);
    }
  }, [busquedaAplicada, filtro]);

  useEffect(() => {
    void cargar();
  }, [cargar]);

  const asignar = useCallback(
    async (jid: string, empresaId: string) => {
      try {
        await api(`/api/crm/contactos/${encodeURIComponent(jid)}/empresa`, {
          method: 'POST',
          body: JSON.stringify({ empresaId }),
        });
        await cargar();
      } catch (fallo) {
        setError(errorMessage(fallo));
      }
    },
    [cargar],
  );

  const contactos = listado?.contactos ?? [];

  return (
    <section className="crm-section">
      <header className="crm-head">
        <div className="crm-search">
          <Search size={15} aria-hidden="true" />
          <input
            type="search"
            value={busqueda}
            placeholder="Buscar por nombre, teléfono o empresa…"
            aria-label="Buscar contactos"
            onChange={(event) => setBusqueda(event.target.value)}
          />
        </div>
        <div className="crm-filtros">
          <ImportarCsv onListo={() => void cargar()} />
          {(
            [
              ['todos', 'Todos'],
              ['sinLeer', 'Sin leer'],
              ['optOut', 'No escribir'],
            ] as const
          ).map(([valor, etiqueta]) => (
            <button
              key={valor}
              type="button"
              className={`crm-chip ${filtro === valor ? 'is-active' : ''}`}
              aria-pressed={filtro === valor}
              onClick={() => setFiltro(valor)}
            >
              {etiqueta}
            </button>
          ))}
        </div>
      </header>

      {error ? <Notice kind="error">{error}</Notice> : null}
      {cargando && !listado ? <Loading label="Cargando contactos…" /> : null}

      {listado && !cargando ? (
        <p className="crm-cuenta">
          {listado.total} {listado.total === 1 ? 'contacto' : 'contactos'}
          {busquedaAplicada ? ` para «${busquedaAplicada}»` : ''}
        </p>
      ) : null}

      <ul className="crm-contactos">
        {contactos.map((contacto) => (
          <li key={contacto.jid} className="crm-contacto">
            <span className="crm-avatar" aria-hidden="true">
              {iniciales(contacto.nombre || contacto.alias || contacto.numero)}
            </span>
            <div className="crm-contacto-datos">
              <button
                type="button"
                className="crm-contacto-nombre"
                onClick={() => navigate(`/contactos/${encodeURIComponent(contacto.jid)}`)}
              >
                {contacto.nombre || contacto.alias || contacto.numero || contacto.jid}
                {contacto.bloqueado ? <span className="crm-veto">bloqueado</span> : null}
                {contacto.recusa ? <span className="crm-veto">no recibe mensajes</span> : null}
              </button>
              <p className="crm-contacto-meta">
                {contacto.numero ? <span>{contacto.numero}</span> : null}
                {contacto.ultimoTexto ? (
                  <span className="crm-contacto-ultimo">{contacto.ultimoTexto}</span>
                ) : null}
              </p>
              <p className="crm-contacto-etiquetas">
                {contacto.etiquetas.map((etiqueta) => (
                  <span key={etiqueta} className="crm-etiqueta">
                    {etiqueta}
                  </span>
                ))}
                {contacto.negociosAbiertos > 0 ? (
                  <span className="crm-etiqueta crm-etiqueta-negocio">
                    {contacto.negociosAbiertos}{' '}
                    {contacto.negociosAbiertos === 1 ? 'negocio' : 'negocios'}
                  </span>
                ) : null}
              </p>
            </div>
            <div className="crm-contacto-lateral">
              {contacto.noLeidos > 0 ? (
                <span className="crm-no-leidos" aria-label={`${contacto.noLeidos} sin leer`}>
                  {contacto.noLeidos}
                </span>
              ) : null}
              <label className="crm-empresa-select">
                <span className="sr-only">Empresa de {contacto.nombre || contacto.jid}</span>
                <select
                  value={contacto.empresaId ?? ''}
                  onChange={(event) => void asignar(contacto.jid, event.target.value)}
                >
                  <option value="">Sin empresa</option>
                  {empresas.map((empresa) => (
                    <option key={empresa.id} value={empresa.id}>
                      {empresa.nombre}
                    </option>
                  ))}
                </select>
              </label>
            </div>
          </li>
        ))}
      </ul>

      {listado && !cargando && contactos.length === 0 ? (
        <p className="crm-vacio">
          No hay contactos que enseñen. Si importas una lista, aparecerán aquí con su empresa y
          su última conversación.
        </p>
      ) : null}
    </section>
  );
}

function Empresas() {
  const [empresas, setEmpresas] = useState<EmpresaCrm[]>([]);
  const [busqueda, setBusqueda] = useState('');
  const [busquedaAplicada, setBusquedaAplicada] = useState('');
  const [cargando, setCargando] = useState(true);
  const [error, setError] = useState('');
  const [nombre, setNombre] = useState('');
  const [identificacion, setIdentificacion] = useState('');
  const [sector, setSector] = useState('');
  const [guardando, setGuardando] = useState(false);
  const [abierta, setAbierta] = useState<string | null>(null);

  useEffect(() => {
    const timer = window.setTimeout(() => setBusquedaAplicada(busqueda.trim()), 250);
    return () => window.clearTimeout(timer);
  }, [busqueda]);

  const cargar = useCallback(async () => {
    setCargando(true);
    try {
      const consulta = new URLSearchParams();
      if (busquedaAplicada) consulta.set('busqueda', busquedaAplicada);
      const datos = await api<{ empresas: EmpresaCrm[] }>(
        `/api/crm/empresas${consulta.toString() ? `?${consulta.toString()}` : ''}`,
      );
      setEmpresas(datos.empresas ?? []);
      setError('');
    } catch (fallo) {
      setError(errorMessage(fallo));
    } finally {
      setCargando(false);
    }
  }, [busquedaAplicada]);

  useEffect(() => {
    void cargar();
  }, [cargar]);

  const crear = useCallback(
    async (event: FormEvent) => {
      event.preventDefault();
      if (guardando) return;
      setGuardando(true);
      try {
        await api('/api/crm/empresas', {
          method: 'POST',
          body: JSON.stringify({ nombre, identificacion, sector }),
        });
        setNombre('');
        setIdentificacion('');
        setSector('');
        await cargar();
      } catch (fallo) {
        setError(errorMessage(fallo));
      } finally {
        setGuardando(false);
      }
    },
    [cargar, guardando, identificacion, nombre, sector],
  );

  const borrar = useCallback(
    async (empresa: EmpresaCrm) => {
      try {
        await api(`/api/crm/empresas/${empresa.id}`, {
          method: 'PATCH',
          body: JSON.stringify({ archivada: true }),
        });
        await cargar();
      } catch (fallo) {
        setError(errorMessage(fallo));
      }
    },
    [cargar],
  );

  return (
    <section className="crm-section">
      <header className="crm-head">
        <div className="crm-search">
          <Search size={15} aria-hidden="true" />
          <input
            type="search"
            value={busqueda}
            placeholder="Buscar empresa…"
            aria-label="Buscar empresas"
            onChange={(event) => setBusqueda(event.target.value)}
          />
        </div>
      </header>

      {error ? <Notice kind="error">{error}</Notice> : null}

      <form className="crm-empresa-form" onSubmit={(event) => void crear(event)}>
        <Field label="Nombre">
          <Input
            value={nombre}
            maxLength={120}
            placeholder="Nombre de la empresa"
            onChange={(event) => setNombre(event.target.value)}
          />
        </Field>
        <Field label="RUC o identificación">
          <Input
            value={identificacion}
            maxLength={40}
            placeholder="Opcional"
            onChange={(event) => setIdentificacion(event.target.value)}
          />
        </Field>
        <Field label="Sector">
          <Input
            value={sector}
            maxLength={60}
            placeholder="Opcional"
            onChange={(event) => setSector(event.target.value)}
          />
        </Field>
        <Button type="submit" disabled={guardando || !nombre.trim()}>
          <Plus size={15} aria-hidden="true" />
          {guardando ? 'Guardando…' : 'Añadir empresa'}
        </Button>
      </form>

      {cargando && empresas.length === 0 ? <Loading label="Cargando empresas…" /> : null}

      <ul className="crm-empresas">
        {empresas.map((empresa) => (
          <li key={empresa.id} className="crm-empresa">
            <button
              type="button"
              className="crm-empresa-nombre"
              aria-expanded={abierta === empresa.id}
              onClick={() => setAbierta(abierta === empresa.id ? null : empresa.id)}
            >
              <strong>{empresa.nombre}</strong>
              <span>
                {empresa.identificacion ? `${empresa.identificacion} · ` : ''}
                {empresa.sector || 'Sin sector'}
              </span>
              <span className="crm-empresa-cuentas">
                {empresa.contactos}{' '}
                {empresa.contactos === 1 ? 'contacto' : 'contactos'}
                {empresa.negociosAbiertos > 0
                  ? ` · ${empresa.negociosAbiertos} ${
                      empresa.negociosAbiertos === 1 ? 'negocio' : 'negocios'
                    }`
                  : ''}
              </span>
            </button>
            <button
              type="button"
              className="crm-icono-boton"
              aria-label={`Archivar ${empresa.nombre}`}
              onClick={() => void borrar(empresa)}
            >
              <Trash2 size={14} aria-hidden="true" />
            </button>
            {abierta === empresa.id ? <ContactosDeEmpresa id={empresa.id} /> : null}
          </li>
        ))}
      </ul>

      {!cargando && empresas.length === 0 ? (
        <p className="crm-vacio">
          Todavía no hay empresas. Añade la primera arriba y asígnasela a un contacto desde la
          pestaña de contactos.
        </p>
      ) : null}
    </section>
  );
}

function ContactosDeEmpresa({ id }: { id: string }) {
  const [contactos, setContactos] = useState<ContactoCrm[] | null>(null);

  useEffect(() => {
    let vivo = true;
    api<{ contactos: ContactoCrm[] }>(`/api/crm/empresas/${id}/contactos`)
      .then((datos) => {
        if (vivo) setContactos(datos.contactos ?? []);
      })
      .catch(() => {
        if (vivo) setContactos([]);
      });
    return () => {
      vivo = false;
    };
  }, [id]);

  if (!contactos) return <p className="crm-vacio crm-vacio-chico">Cargando contactos…</p>;
  if (contactos.length === 0) {
    return <p className="crm-vacio crm-vacio-chico">Esta empresa no tiene contactos.</p>;
  }
  return (
    <ul className="crm-empresa-contactos">
      {contactos.map((contacto) => (
        <li key={contacto.jid}>
          <button
            type="button"
            onClick={() => navigate(`/contactos/${encodeURIComponent(contacto.jid)}`)}
          >
            {contacto.nombre || contacto.alias || contacto.numero || contacto.jid}
          </button>
          {contacto.numero ? <span>{contacto.numero}</span> : null}
        </li>
      ))}
    </ul>
  );
}
