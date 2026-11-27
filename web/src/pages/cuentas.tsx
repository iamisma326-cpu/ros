import { useEffect, useState } from 'react';
import { Plus, Trash2 } from '../components/icons';
import { Button, Field, Input, Loading, Notice } from '../components/ui';
import { api, errorMessage } from '../lib/api';
import './cuentas.css';

// Las cuentas de canal.
//
// Es el registro de por dónde entra y sale cada conversación. Con una sola
// sesión de WhatsApp parece un detalle; el día que hay dos números es lo único
// que permite saber de dónde salió un chat.
//
// Vive dentro de la pantalla de los canales (Ajustes › Cuentas y conexiones):
// el dueño no va a buscar «mis cuentas» en un sitio y «mis canales» en otro.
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

export function CuentasConectadas() {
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
    <section className="cuentas-conectadas">
      <div className="panel-cabecera">
        <h2 className="panel-titulo">Los números que tienes</h2>
        <span className="panel-cifra">
          {cuentas.length} {cuentas.length === 1 ? 'cuenta' : 'cuentas'}
        </span>
      </div>
      <p className="pagina-bajada">
        Cada chat queda ligado a la cuenta por la que llegó, y la bandeja se puede filtrar por
        ella.
      </p>

      {error && <Notice kind="error">{error}</Notice>}
      {aviso && <Notice kind="success">{aviso}</Notice>}

      {cargando ? (
        <Loading />
      ) : cuentas.length === 0 ? (
        <div className="vacio">
          <strong>Todavía no hay ninguna cuenta</strong>
          <p>La primera se registra sola en cuanto llegue un mensaje por un canal conectado.</p>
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
              <div className="ficha-datos">
                {cuenta.telefono && <span>{cuenta.telefono}</span>}
                <span>
                  {cuenta.conversaciones} {cuenta.conversaciones === 1 ? 'conversación' : 'conversaciones'}
                </span>
              </div>
            </li>
          ))}
        </ul>
      )}

      {/* Registrar una cuenta a mano es lo raro: la cuenta se registra sola
       * cuando llega un mensaje. Por eso va escondido. */}
      <details className="cuentas-registro">
        <summary>Añadir una cuenta a mano</summary>
        <p className="pagina-bajada">
          Solo hace falta si quieres que un número aparezca antes de que llegue el primer mensaje.
        </p>
        <div className="pagina-columnas">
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
            label="Identificador (opcional)"
            hint="Solo si lo tienes a mano: en WhatsApp oficial es el número de la cuenta (phone_number_id); en Telegram, el nombre del bot con @."
          >
            <Input
              value={identificador}
              placeholder="phone_number_id"
              onChange={(evento) => setIdentificador(evento.target.value)}
            />
          </Field>
        </div>
        <Button onClick={() => void crear()} disabled={!nombre.trim()}>
          <Plus size={16} aria-hidden="true" /> Registrar
        </Button>
      </details>
    </section>
  );
}
