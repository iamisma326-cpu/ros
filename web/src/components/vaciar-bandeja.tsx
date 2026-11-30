import { useState } from 'react';
import { Trash2 } from './icons';
import { Button, Dialog, DialogContent, DialogTitle, Field, Input, Notice } from './ui';
import { api, errorMessage } from '../lib/api';
import { emitInboxChange } from '../lib/inbox-events';

interface Resumen {
  mensajes: number;
  conversaciones: number;
  contactos: number;
  tareas: number;
  negocios: number;
}

// Vaciar la bandeja: borra chats, mensajes y (opcional) contactos con sus
// negocios y tareas. Para cuando el dueño conecta un número nuevo y no
// quiere arrastrar datos viejos. Irreversible, así que pide escribir
// «VACIAR» aparte de la confirmación del diálogo.
export function VaciarBandeja({ etiqueta = 'Vaciar la bandeja' }: { etiqueta?: string }) {
  const [abierto, setAbierto] = useState(false);
  const [contactos, setContactos] = useState(false);
  const [palabra, setPalabra] = useState('');
  const [borrando, setBorrando] = useState(false);
  const [error, setError] = useState('');
  const [hecho, setHecho] = useState<Resumen | null>(null);

  async function vaciar() {
    setBorrando(true);
    setError('');
    try {
      const resumen = await api<Resumen>('/api/bandeja/vaciar', {
        method: 'POST',
        body: JSON.stringify({ palabra, contactos }),
      });
      setHecho(resumen);
      emitInboxChange();
    } catch (fallo) {
      setError(errorMessage(fallo));
    } finally {
      setBorrando(false);
    }
  }

  function cerrar() {
    setAbierto(false);
    setHecho(null);
    setPalabra('');
    setContactos(false);
    setError('');
  }

  return (
    <>
      <Button variant="outline" onClick={() => setAbierto(true)}>
        <Trash2 size={15} aria-hidden="true" /> {etiqueta}
      </Button>
      <Dialog
        open={abierto}
        onOpenChange={(open) => {
          if (!open && !borrando) cerrar();
        }}
      >
        <DialogContent className="vaciar-bandeja" aria-describedby={undefined}>
          {hecho ? (
            <>
              <DialogTitle>Bandeja vaciada</DialogTitle>
              <p className="vaciar-bandeja-texto">
                Se borraron {hecho.mensajes} mensajes en {hecho.conversaciones} conversaciones.
                {hecho.contactos > 0 &&
                  ` También ${hecho.contactos} contactos, ${hecho.negocios} negocios y ${hecho.tareas} tareas.`}
                {hecho.contactos === 0 && contactos
                  ? ' Los contactos que pidieron que no les escribas se quedaron, como debe ser.'
                  : ''}
              </p>
              <Notice kind="info">
                Lo que se conserva: los que pidieron no recibir mensajes, los bloqueados, la
                agenda programada, las reglas, los agentes y las métricas de uso.
              </Notice>
              <Button onClick={cerrar}>Listo</Button>
            </>
          ) : (
            <>
              <DialogTitle>Vaciar la bandeja</DialogTitle>
              <p className="vaciar-bandeja-texto">
                Borra <strong>todos</strong> los chats, mensajes y notas de la bandeja. No hay
                vuelta atrás. Úsalo si vas a conectar un número nuevo y no quieres arrastrar lo
                viejo.
              </p>
              <Notice kind="info">
                Se conserva lo importante: los que pidieron no recibir mensajes, los bloqueados,
                la agenda programada, las reglas, los agentes y las métricas de uso.
              </Notice>
              <label className="vaciar-bandeja-contactos">
                <input
                  type="checkbox"
                  checked={contactos}
                  onChange={(evento) => setContactos(evento.target.checked)}
                />
                <span>
                  También borrar los <strong>contactos</strong> con sus negocios y sus tareas
                  (los que pidieron no les escribas se quedan igual)
                </span>
              </label>
              <Field label="Para confirmar, escribe VACIAR">
                <Input
                  value={palabra}
                  onChange={(evento) => setPalabra(evento.target.value)}
                  placeholder="VACIAR"
                  aria-label="Escribe VACIAR para confirmar"
                />
              </Field>
              {error && <Notice kind="error">{error}</Notice>}
              <div className="vaciar-bandeja-acciones">
                <Button variant="ghost" onClick={cerrar} disabled={borrando}>
                  Cancelar
                </Button>
                <Button
                  variant="destructive"
                  onClick={() => void vaciar()}
                  disabled={palabra.trim().toUpperCase() !== 'VACIAR' || borrando}
                >
                  {borrando ? 'Borrando…' : 'Vaciar todo'}
                </Button>
              </div>
            </>
          )}
        </DialogContent>
      </Dialog>
    </>
  );
}
