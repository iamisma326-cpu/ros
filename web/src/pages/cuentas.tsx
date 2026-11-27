import { useEffect, useState } from 'react';
import { Plus, Trash2 } from '../components/icons';
import { Button, Field, Input, Loading, Notice } from '../components/ui';
import { PageTitle } from '../components/page-title';
import { api, errorMessage } from '../lib/api';
import './cuentas.css';

// Las cuentas de canal.
//
// Es el registro de por dónde entra y sale cada conversación. Con una sola
// sesión de WhatsApp parece un detalle; el día que hay dos números es lo único
// que permite saber de dónde salió un chat.
//
// Lo que esto NO hace todavía: tener dos sesiones de WhatsApp por QR vivas a
// la vez. Eso necesita un worker por sesión, y la pantalla lo dice en vez de
// aparentar que ya está.

interface Cuenta {
  id: number;
  proveedor: string;
  nombre: string;
  telefono: string;
  identificador: string;
  estado: string;
  conversaciones: number;
}

export function Cuentas() {
  const [cuentas, setCuentas] = useState<Cuenta[]>([]);
  const [proveedores, setProveedores] = useState<Record<string, string>>({});
  const [cargando, setCargando] = useState(true);
  const [error, setError] = useState('');
  const [aviso, setAviso] = useState('');
  const [proveedor, setProveedor] = useState('whatsapp');
  const [nombre, setNombre] = useState('');
  const [telefono, setTelefono] = useState('');
  const [identificador, setIdentificador] = useState('');

  async function cargar() {
    try {
      const datos = await api<{ cuentas: Cuenta[] }>('/api/cuentas');
      setCuentas(datos.cuentas ?? []);
      setError('');
    } catch (fallo) {
      setError(errorMessage(fallo));
    } finally {
      setCargando(false);
    }
  }

  useEffect(() => {
    void cargar();
    api<{ proveedores: Record<string, string> }>('/api/cuentas/proveedores')
      .then((datos) => setProveedores(datos.proveedores ?? {}))
      .catch(() => {
        /* el catálogo es una ayuda */
      });
  }, []);

  async function crear() {
    try {
      const creada = await api<Cuenta>('/api/cuentas', {
        method: 'POST',
        body: JSON.stringify({ proveedor, nombre, telefono, identificador }),
      });
      setNombre('');
      setTelefono('');
      setIdentificador('');
      setAviso(`Cuenta «${creada.nombre}» registrada.`);
      await cargar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  }

  async function borrar(cuenta: Cuenta) {
    try {
      await api(`/api/cuentas/${cuenta.id}`, { method: 'DELETE' });
      setAviso(`«${cuenta.nombre}» borrada. Sus conversaciones quedan sin cuenta.`);
      await cargar();
    } catch (fallo) {
      setError(errorMessage(fallo));
    }
  }

  return (
    <section className="content-page secondary-page pagina">
      <a className="migas" href="/settings/conexiones">
        Ajustes › Cuentas y conexiones
      </a>
      <header className="page-heading secondary-heading">
        <PageTitle path="/channels/cuentas" />
      </header>

      <p className="pagina-bajada">
        De dónde entra cada conversación. Cada chat queda ligado a la cuenta por la que llegó, y la
        bandeja se puede filtrar por ella.
      </p>

      {error && <Notice kind="error">{error}</Notice>}
      {aviso && <Notice kind="success">{aviso}</Notice>}

      <Notice kind="info">
        Puedes tener a la vez un número de WhatsApp enlazado con el QR, otro de WhatsApp con
        credenciales de Meta y un bot de Telegram. Dos números del mismo tipo todavía no: hace
        falta una sesión por número.
      </Notice>

      <div className="pagina-columnas">
        <article className="panel">
          <div className="panel-cabecera">
            <h2 className="panel-titulo">
              <Plus size={16} aria-hidden="true" /> Registrar una cuenta
            </h2>
          </div>

          <Field label="Proveedor">
            <select
              className="input"
              value={proveedor}
              onChange={(evento) => setProveedor(evento.target.value)}
            >
              {Object.entries(proveedores).map(([clave, descripcion]) => (
                <option key={clave} value={clave}>
                  {descripcion}
                </option>
              ))}
            </select>
          </Field>

          <Field label="Nombre" hint="Para reconocerla: «Ventas Lima», «WhatsApp principal»…">
            <Input
              value={nombre}
              placeholder="Ventas Lima"
              onChange={(evento) => setNombre(evento.target.value)}
            />
          </Field>

          <Field label="Teléfono">
            <Input
              value={telefono}
              placeholder="+51 999 888 777"
              onChange={(evento) => setTelefono(evento.target.value)}
            />
          </Field>

          <Field
            label="Código de la cuenta"
            hint="Solo si lo tienes a mano. En WhatsApp oficial es el phone_number_id; en Telegram, el nombre del bot con @. No hace falta para empezar."
          >
            <Input
              value={identificador}
              placeholder="phone_number_id"
              onChange={(evento) => setIdentificador(evento.target.value)}
            />
          </Field>

          <Button onClick={() => void crear()} disabled={!nombre.trim()}>
            <Plus size={16} aria-hidden="true" /> Registrar
          </Button>
        </article>

        <article className="panel">
          <div className="panel-cabecera">
            <h2 className="panel-titulo">Cuentas</h2>
            <span className="panel-cifra">
              {cuentas.length} {cuentas.length === 1 ? 'cuenta' : 'cuentas'}
            </span>
          </div>

          {cargando ? (
            <Loading />
          ) : cuentas.length === 0 ? (
            <div className="vacio">
              <strong>Todavía no hay ninguna cuenta</strong>
              <p>
                La primera se registra sola en cuanto llegue un mensaje por un canal conectado.
              </p>
            </div>
          ) : (
            <ul className="fichas">
              {cuentas.map((cuenta) => (
                <li key={cuenta.id} className="ficha">
                  <div className="ficha-cabecera">
                    <span className="ficha-titulo">
                      {cuenta.nombre}
                      <span className="insignia insignia-neutra">
                        {proveedores[cuenta.proveedor] ?? cuenta.proveedor}
                      </span>
                    </span>
                    <div className="ficha-acciones">
                      <Button
                        size="sm"
                        variant="ghost"
                        aria-label={`Borrar ${cuenta.nombre}`}
                        onClick={() => void borrar(cuenta)}
                      >
                        <Trash2 size={14} aria-hidden="true" />
                      </Button>
                    </div>
                  </div>
                  <span className="ficha-meta">
                    {cuenta.telefono ? cuenta.telefono : 'sin teléfono'}
                    {cuenta.identificador ? ` · ${cuenta.identificador}` : ''}
                    {` · ${cuenta.conversaciones} ${
                      cuenta.conversaciones === 1 ? 'conversación' : 'conversaciones'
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
