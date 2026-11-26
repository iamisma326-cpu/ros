import { useRef, useState } from 'react';
import { AlertCircle, CircleCheck, FileText, Upload } from '../components/icons';
import {
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
  DialogTrigger,
  Notice,
} from '../components/ui';
import { api, errorMessage } from '../lib/api';

// Importar contactos desde un CSV.
//
// El archivo nunca se importa a ciegas: primero se lee y se enseña qué va a
// pasar (nuevos, repetidos y filas con problemas). Solo después de verlo se
// decide. Un contacto repetido es peor que un contacto que falta, porque
// duplica la conversación sin que nadie lo note.

interface FilaImportada {
  linea: number;
  nombre: string;
  telefono: string;
  empresa: string;
  notas: string;
  correo: string;
  nuevo: boolean;
  duplicado: boolean;
  problema: string;
  contacto: string;
  existente: string;
  advertencias: string[];
}

interface VistaImportacion {
  columnas: string[];
  filas: FilaImportada[];
  nuevas: number;
  repetidas: number;
  conError: number;
}

interface ResultadoImportacion {
  vista: VistaImportacion;
  total: number;
  importados: string[];
  saltados: string[];
}

export function ImportarCsv({ onListo }: { onListo: () => void }) {
  const [abierto, setAbierto] = useState(false);
  const [contenido, setContenido] = useState('');
  const [nombreArchivo, setNombreArchivo] = useState('');
  const [vista, setVista] = useState<VistaImportacion | null>(null);
  const [resultado, setResultado] = useState<ResultadoImportacion | null>(null);
  const [error, setError] = useState('');
  const [ocupado, setOcupado] = useState(false);
  const archivoInput = useRef<HTMLInputElement>(null);

  const cerrar = () => {
    setAbierto(false);
    setContenido('');
    setNombreArchivo('');
    setVista(null);
    setResultado(null);
    setError('');
  };

  const elegir = async (archivo: File) => {
    setError('');
    setResultado(null);
    setVista(null);
    setNombreArchivo(archivo.name);
    setOcupado(true);
    try {
      const texto = await archivo.text();
      setContenido(texto);
      const previa = await api<VistaImportacion>('/api/crm/importar/vista', {
        method: 'POST',
        body: JSON.stringify({ contenido: texto }),
      });
      setVista(previa);
    } catch (fallo) {
      setError(errorMessage(fallo));
    } finally {
      setOcupado(false);
    }
  };

  const importar = async () => {
    setOcupado(true);
    setError('');
    try {
      const hecho = await api<ResultadoImportacion>('/api/crm/importar', {
        method: 'POST',
        body: JSON.stringify({ contenido }),
      });
      setResultado(hecho);
      setVista(hecho.vista);
      onListo();
    } catch (fallo) {
      setError(errorMessage(fallo));
    } finally {
      setOcupado(false);
    }
  };

  return (
    <Dialog
      open={abierto}
      onOpenChange={(abierto: boolean) => (abierto ? setAbierto(true) : cerrar())}
    >
      <DialogTrigger asChild>
        <Button variant="outline" size="sm">
          <Upload size={15} aria-hidden="true" />
          Importar CSV
        </Button>
      </DialogTrigger>
      <DialogContent className="crm-importar">
        <DialogTitle>Importar contactos desde un CSV</DialogTitle>
        <DialogDescription>
          El archivo necesita una columna de <strong>telefono</strong>. También se entienden
          <strong> nombre</strong>, <strong>empresa</strong>, <strong>notas</strong> y
          <strong>correo</strong>, en cualquier orden.
        </DialogDescription>

        <input
          ref={archivoInput}
          type="file"
          hidden
          accept=".csv,text/csv,text/plain"
          onChange={(evento) => {
            const archivo = evento.target.files?.[0];
            if (archivo) void elegir(archivo);
          }}
        />
        <div className="crm-importar-accion">
          <Button variant="outline" onClick={() => archivoInput.current?.click()}>
            <FileText size={15} aria-hidden="true" />
            {nombreArchivo || 'Elegir archivo'}
          </Button>
          {ocupado && <span className="crm-importar-estado">Leyendo…</span>}
        </div>

        {error && <Notice kind="error">{error}</Notice>}

        {vista && !resultado && (
          <>
            <div className="crm-importar-cuentas">
              <span data-tipo="nuevas">{vista.nuevas} nuevos</span>
              <span data-tipo="repetidas">{vista.repetidas} repetidos</span>
              <span data-tipo="error">{vista.conError} con problema</span>
            </div>
            <div className="crm-importar-tabla" role="table" aria-label="Vista previa">
              {vista.filas.map((fila) => (
                <div
                  key={fila.linea}
                  role="row"
                  className="crm-importar-fila"
                  data-estado={fila.problema ? 'error' : fila.duplicado ? 'repetida' : 'nueva'}
                >
                  <span>{fila.linea}</span>
                  <span>{fila.nombre || '—'}</span>
                  <span>{fila.telefono || '—'}</span>
                  <span>
                    {fila.problema ? (
                      <span className="crm-importar-problema">
                        <AlertCircle size={13} aria-hidden="true" />
                        {fila.problema}
                      </span>
                    ) : fila.duplicado ? (
                      <>Ya existe{fila.existente ? ` (${fila.existente})` : ''}</>
                    ) : (
                      <span className="crm-importar-nueva">
                        <CircleCheck size={13} aria-hidden="true" />
                        Nuevo
                      </span>
                    )}
                  </span>
                </div>
              ))}
            </div>
            <div className="crm-importar-pie">
              <Button variant="outline" onClick={cerrar}>
                Cancelar
              </Button>
              <Button onClick={() => void importar()} disabled={ocupado || vista.nuevas === 0}>
                {ocupado ? 'Importando…' : `Importar ${vista.nuevas} contactos`}
              </Button>
            </div>
          </>
        )}

        {resultado && (
          <Notice kind="success">
            Importados {resultado.total} contactos.
            {resultado.saltados.length > 0
              ? ` Se saltaron ${resultado.saltados.length} filas.`
              : ''}
          </Notice>
        )}
        {resultado && resultado.saltados.length > 0 && (
          <div className="crm-importar-saltados">
            {resultado.saltados.map((linea) => (
              <span key={linea}>{linea}</span>
            ))}
          </div>
        )}
      </DialogContent>
    </Dialog>
  );
}
