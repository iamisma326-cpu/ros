import { useEffect, useState } from 'react';
import { Plus, Send, Trash2 } from '../components/icons';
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
// Lo que esto NO hace todavía: tener dos sesiones de WhatsApp por QR vivas a la
// vez. Eso necesita un worker por sesión, y la pantalla lo dice en vez de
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
      setAviso(`«${creada.nombre}» registrada.`);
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
    <section className="cuentas">
      <PageTitle path="/cuentas" />
      <p className="muted">
        Los números y canales por los que entra cada conversación. Cada chat queda ligado a la
        cuenta por la que llegó, y la bandeja se puede filtrar por ella.
      </p>

      {error && <Notice kind="error">{error}</Notice>}
      {aviso && <Notice kind="success">{aviso}</Notice>}

      <Notice kind="info">
        Una sesión de WhatsApp por QR, una configuración de Meta y un bot de Telegram a la vez. Dos
        números del mismo proveedor funcionando a la vez todavía no: hace falta una sesión por
        número.
      </Notice>

      <article className="cuentas-alta">
        <h2>
          <Plus size={16} aria-hidden="true" /> Registrar una cuenta
        </h2>
        <div className="cuentas-fila">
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
          <Field label="Nombre">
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
          <Field label="Id del proveedor">
            <Input
              value={identificador}
              placeholder="phone_number_id (Meta)"
              onChange={(evento) => setIdentificador(evento.target.value)}
            />
          </Field>
        </div>
        <Button onClick={() => void crear()} disabled={!nombre.trim()}>
          <Plus size={16} aria-hidden="true" /> Registrar
        </Button>
      </article>

      <article className="cuentas-lista">
        <h2>
          <Send size={16} aria-hidden="true" /> Cuentas
        </h2>
        {cargando ? (
          <Loading />
        ) : cuentas.length === 0 ? (
          <p className="muted">
            Ninguna todavía. La primera se registra sola en cuanto llegue un mensaje.
          </p>
        ) : (
          <ul>
            {cuentas.map((cuenta) => (
              <li key={cuenta.id}>
                <div className="cuentas-datos">
                  <strong>{cuenta.nombre}</strong>
                  <small>
                    {proveedores[cuenta.proveedor] ?? cuenta.proveedor}
                    {cuenta.telefono ? ` · ${cuenta.telefono}` : ''}
                    {cuenta.identificador ? ` · ${cuenta.identificador}` : ''}
                  </small>
                  <small>
                    {cuenta.conversaciones}{' '}
                    {cuenta.conversaciones === 1 ? 'conversación' : 'conversaciones'}
                  </small>
                </div>
                <Button variant="ghost" onClick={() => void borrar(cuenta)}>
                  <Trash2 size={14} aria-hidden="true" /> Borrar
                </Button>
              </li>
            ))}
          </ul>
        )}
      </article>
    </section>
  );
}
