import { useEffect, useState } from 'react';
import { Check, Pencil, Plus, Trash2, Workflow, X } from '../components/icons';
import { Button, Field, Input, Loading, Notice } from '../components/ui';
import { PageTitle } from '../components/page-title';
import { api, errorMessage } from '../lib/api';
import { usePageData } from '../hooks/use-page-data';
import type { Agente } from '../shared/agentes';
import './automatizaciones.css';

// Las reglas del dueño.
//
// «Si el cliente dice esto, haz lo otro». No gastan un token porque son
// reglas: una regla que depende del modelo deja de ser una regla. Con dos o
// más agentes, también pueden decidir qué agente contesta: era lo que hacía
// el «reparto», que quedó absorbido aquí.

interface Automatizacion {
  id: number;
  nombre: string;
  activo: boolean;
  palabras: string[];
  etiquetas: string[];
  desde: string;
  hasta: string;
  dias: number[];
  accion: string;
  valor: string;
  veces: number;
  ultimaVez?: string;
}

interface Accion {
  [clave: string]: string;
}

/** Cómo se llama el valor que pide cada acción. */
const VALOR_DE: Record<string, { etiqueta: string; ejemplo: string; pista: string }> = {
  etiquetar: {
    etiqueta: 'Etiqueta',
    ejemplo: 'pidio-precio',
    pista: 'La etiqueta que se le pone al chat. Sirve para filtrar la bandeja después.',
  },
  pausar: {
    etiqueta: 'Motivo de la pausa',
    ejemplo: 'pidió hablar con una persona',
    pista: 'El motivo se le enseña al cliente cuando se pausa la IA.',
  },
  abrir_caso: {
    etiqueta: 'Resumen para quien lo tome',
    ejemplo: 'pidió precio de un pedido grande',
    pista: 'Lo que verá la persona que abra el caso.',
  },
  responder: {
    etiqueta: 'Texto de la respuesta',
    ejemplo: 'Te paso el catálogo en un momento.',
    pista: 'Se manda tal cual, sin mirar nada más.',
  },
};

// Los días con su nombre, igual que en el horario.
const DIAS = [
  { valor: 1, nombre: 'Lun' },
  { valor: 2, nombre: 'Mar' },
  { valor: 3, nombre: 'Mié' },
  { valor: 4, nombre: 'Jue' },
  { valor: 5, nombre: 'Vie' },
  { valor: 6, nombre: 'Sáb' },
  { valor: 0, nombre: 'Dom' },
];

export function Automatizaciones() {
  const agentes = usePageData<{ agentes: Agente[] }>('/api/agentes');
  const [reglas, setReglas] = useState<Automatizacion[]>([]);
  const [acciones, setAcciones] = useState<Accion>({});
  const [cargando, setCargando] = useState(true);
  const [error, setError] = useState('');
  const [aviso, setAviso] = useState('');
  const [nombre, setNombre] = useState('');
  const [palabras, setPalabras] = useState('');
  const [etiquetas, setEtiquetas] = useState('');
  const [desde, setDesde] = useState('');
  const [hasta, setHasta] = useState('');
  const [dias, setDias] = useState<number[]>([]);
  const [accion, setAccion] = useState('etiquetar');
  const [valor, setValor] = useState('');
  // la regla que se está corrigiendo ahora mismo (null = se crea una nueva)
  const [editando, setEditando] = useState<Automatizacion | null>(null);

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

  const listaAgentes = agentes.data?.agentes ?? [];
  // «Que conteste un agente» solo tiene sentido con dos o más.
  const hayReparto = listaAgentes.length >= 2;

  async function guardar() {
    try {
      const cuerpo = JSON.stringify({ nombre, palabras, etiquetas, desde, hasta, dias, accion, valor });
      if (editando) {
        const corregida = await api<Automatizacion>(`/api/automatizaciones/${editando.id}`, {
          method: 'PATCH',
          body: cuerpo,
        });
        setAviso(`Regla «${corregida.nombre}» corregida.`);
      } else {
        const creada = await api<Automatizacion>('/api/automatizaciones', {
          method: 'POST',
          body: cuerpo,
        });
        setAviso(`Regla «${creada.nombre}» creada y activa.`);
      }
      setNombre('');
      setPalabras('');
      setEtiquetas('');
      setDesde('');
      setHasta('');
      setDias([]);
      setValor('');
      setEditando(null);
      await cargar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  }

  // cargar una regla en el formulario para corregirla
  function empezarACorregir(regla: Automatizacion) {
    setEditando(regla);
    setNombre(regla.nombre);
    setPalabras(regla.palabras.join(', '));
    setEtiquetas(regla.etiquetas?.join(', ') ?? '');
    setDesde(regla.desde ?? '');
    setHasta(regla.hasta ?? '');
    setDias(regla.dias ?? []);
    setAccion(regla.accion);
    setValor(regla.valor);
    setAviso('');
    setError('');
    document.querySelector('.automatizaciones-formulario')?.scrollIntoView({ behavior: 'smooth' });
  }

  function cancelarEdicion() {
    setEditando(null);
    setNombre('');
    setPalabras('');
    setEtiquetas('');
    setDesde('');
    setHasta('');
    setDias([]);
    setValor('');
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
      setAviso(`Regla «${regla.nombre}» borrada.`);
      await cargar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  }

  const valorDe = VALOR_DE[accion] ?? {
    etiqueta: 'Valor',
    ejemplo: '',
    pista: 'Es lo que se le pasa a la acción.',
  };
  const hayDisparo = palabras.trim() || etiquetas.trim() || desde || hasta || dias.length > 0;
  const valorOk =
    accion === 'agente'
      ? valor !== '' && valor !== '0'
      : accion === 'pausar' || accion === 'abrir_caso'
        ? true
        : Boolean(valor.trim());

  return (
    <section className="content-page secondary-page pagina">
      <header className="page-heading secondary-heading">
        <PageTitle path="/agentes/reglas" />
      </header>

      <p className="pagina-bajada">
        Si el cliente escribe esto, haz lo otro. <strong>No cuestan nada</strong>: son reglas
        escritas por ti, no preguntas al modelo. Se miran antes que «A quién responde», así que
        una regla gana siempre.
      </p>

      {error && <Notice kind="error">{error}</Notice>}
      {aviso && <Notice kind="success">{aviso}</Notice>}

      <div className="pagina-columnas">
        <article className="panel automatizaciones-formulario">
          <div className="panel-cabecera">
            <h2 className="panel-titulo">
              {editando ? (
                <>
                  <Check size={16} aria-hidden="true" /> Corrigiendo «{editando.nombre}»
                </>
              ) : (
                <>
                  <Plus size={16} aria-hidden="true" /> Nueva regla
                </>
              )}
            </h2>
          </div>

          <Field label="Nombre" hint="Para que la reconozcas en la lista. Solo lo ves tú.">
            <Input
              value={nombre}
              placeholder="Clientes que preguntan precio"
              onChange={(evento) => setNombre(evento.target.value)}
            />
          </Field>

          <Field
            label="Cuando el mensaje diga"
            hint="Palabras sueltas, separadas por comas. Se comparan enteras y sin tildes: «precio» no salta con «precios»."
          >
            <Input
              value={palabras}
              placeholder="precio, catálogo, cuánto cuesta"
              onChange={(evento) => setPalabras(evento.target.value)}
            />
          </Field>

          <Field
            label="O si lleva la etiqueta"
            hint="Opcional. Por si el disparo es el estado del contacto, no lo que escribió."
          >
            <Input
              value={etiquetas}
              placeholder="moroso"
              onChange={(evento) => setEtiquetas(evento.target.value)}
            />
          </Field>

          <Field label="Entonces">
            <select
              className="input"
              value={accion}
              onChange={(evento) => setAccion(evento.target.value)}
            >
              {Object.entries(acciones)
                .filter(([clave]) => clave !== 'agente' || hayReparto)
                .map(([clave, descripcion]) => (
                  <option key={clave} value={clave}>
                    {descripcion}
                  </option>
                ))}
            </select>
          </Field>

          {accion === 'agente' ? (
            <Field label="Cuál agente" hint="Es quien atenderá los chats que cumplan esta regla.">
              <select
                className="input"
                value={valor}
                onChange={(evento) => setValor(evento.target.value)}
              >
                <option value="">Elige un agente…</option>
                {listaAgentes.map((agente) => (
                  <option key={agente.id} value={String(agente.id)}>
                    {agente.nombre}
                  </option>
                ))}
              </select>
            </Field>
          ) : (
            <Field label={valorDe.etiqueta} hint={valorDe.pista}>
              <Input
                value={valor}
                placeholder={valorDe.ejemplo}
                onChange={(evento) => setValor(evento.target.value)}
              />
            </Field>
          )}

          <Field label="Solo entre" hint="Opcional. Vacío es a toda hora y cualquier día.">
            <div className="automatizaciones-horas">
              <Input
                type="time"
                value={desde}
                onChange={(evento) => setDesde(evento.target.value)}
              />
              <Input
                type="time"
                value={hasta}
                onChange={(evento) => setHasta(evento.target.value)}
              />
            </div>
          </Field>

          <div className="automatizaciones-dias">
            <span>Días</span>
            <div>
              {DIAS.map((dia) => (
                <label key={dia.valor} className={dias.includes(dia.valor) ? 'es' : ''}>
                  <input
                    type="checkbox"
                    checked={dias.includes(dia.valor)}
                    onChange={(evento) => {
                      const actuales = evento.target.checked
                        ? [...dias, dia.valor]
                        : dias.filter((d) => d !== dia.valor);
                      setDias(actuales);
                    }}
                  />
                  <span>{dia.nombre}</span>
                </label>
              ))}
            </div>
          </div>

          {accion === 'responder' && (
            <Notice kind="info">
              Contesta sola al cliente. Úsalo solo con información que no cambia: lo que el agente
              diría con contexto, aquí se dice sin mirar nada.
            </Notice>
          )}

          <div className="automatizaciones-acciones">
            <Button
              onClick={() => void guardar()}
              disabled={!nombre.trim() || !hayDisparo || !valorOk}
            >
              {editando ? (
                <>
                  <Check size={16} aria-hidden="true" /> Guardar los cambios
                </>
              ) : (
                <>
                  <Plus size={16} aria-hidden="true" /> Crear regla
                </>
              )}
            </Button>
            {editando ? (
              <Button variant="ghost" onClick={cancelarEdicion}>
                <X size={16} aria-hidden="true" /> Dejar de corregir
              </Button>
            ) : null}
          </div>
        </article>

        <article className="panel">
          <div className="panel-cabecera">
            <h2 className="panel-titulo">
              <Workflow size={16} aria-hidden="true" /> Tus reglas
            </h2>
            <span className="panel-cifra">
              {reglas.length} {reglas.length === 1 ? 'regla' : 'reglas'}
            </span>
          </div>

          {cargando ? (
            <Loading />
          ) : reglas.length === 0 ? (
            <div className="vacio">
              <strong>No hay ninguna regla</strong>
              <p>
                Mientras no haya ninguna, nada etiqueta, pausa ni conteste sin que lo decida la IA.
              </p>
            </div>
          ) : (
            <ul className="fichas">
              {reglas.map((regla) => (
                <li key={regla.id} className="ficha">
                  <div className="ficha-cabecera">
                    <span className="ficha-titulo">
                      {regla.nombre}
                      <span
                        className={`insignia insignia-${regla.activo ? 'ok' : 'neutra'}`}
                      >
                        {regla.activo ? 'Activa' : 'Apagada'}
                      </span>
                    </span>
                    <div className="ficha-acciones">
                      <Button
                        size="sm"
                        variant="ghost"
                        aria-label={`Corregir la regla ${regla.nombre}`}
                        onClick={() => empezarACorregir(regla)}
                      >
                        <Pencil size={14} aria-hidden="true" />
                        Corregir
                      </Button>
                      <Button size="sm" variant="ghost" onClick={() => void alternar(regla)}>
                        {regla.activo ? 'Apagar' : 'Encender'}
                      </Button>
                      <Button
                        size="sm"
                        variant="ghost"
                        aria-label={`Borrar la regla ${regla.nombre}`}
                        onClick={() => void borrar(regla)}
                      >
                        <Trash2 size={14} aria-hidden="true" />
                      </Button>
                    </div>
                  </div>
                  <p className="ficha-texto">
                    Si el cliente dice {regla.palabras.map((p) => `«${p}»`).join(', ')}
                    {(regla.etiquetas ?? []).length > 0 && (
                      <>
                        {regla.palabras.length > 0 ? ' o lleva ' : 'lleva '}
                        {regla.etiquetas.map((e) => `«${e}»`).join(', ')}
                      </>
                    )}
                    {(!regla.palabras.length && !(regla.etiquetas ?? []).length) && 'cualquier cosa'}
                    {(regla.desde || regla.hasta) &&
                      ` · de ${regla.desde || '00:00'} a ${regla.hasta || '23:59'}`}
                    {(regla.dias ?? []).length > 0 &&
                      ` · ${DIAS.filter((d) => regla.dias.includes(d.valor)).map((d) => d.nombre).join(', ')}`}
                    {' → '}
                    <strong>{acciones[regla.accion] ?? regla.accion}</strong>
                    {regla.accion === 'agente'
                      ? `: ${listaAgentes.find((a) => String(a.id) === regla.valor)?.nombre ?? 'agente ' + regla.valor}`
                      : regla.valor
                        ? `: ${regla.valor}`
                        : ''}
                  </p>
                  <span className="ficha-meta">
                    {regla.veces === 0
                      ? 'todavía no se ha disparado'
                      : `se ha disparado ${regla.veces} ${
                          regla.veces === 1 ? 'vez' : 'veces'
                        }`}
                  </span>
                </li>
              ))}
            </ul>
          )}
        </article>
      </div>
    </section>
  );
}
