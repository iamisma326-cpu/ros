import { useEffect, useLayoutEffect, useMemo, useRef, useState, type ChangeEvent } from 'react';
import Recorder from 'opus-recorder';
import encoderWorker from 'opus-recorder/dist/encoderWorker.min.js?url';
import {
  ArrowLeft,
  Bot,
  Check,
  ChevronDown,
  CircleCheck,
  CornerUpLeft,
  Download,
  FileText,
  Clock,
  Ellipsis,
  Filter,
  Flag,
  ImageOff,
  MessageSquareText,
  Mic,
  Paperclip,
  Plus,
  Search,
  Send,
  Smile,
  Sparkles,
  Square,
  Trash2,
  UserRound,
  Users,
  X,
} from '../components/icons';
import {
  Button,
  Dialog,
  DialogContent,
  DialogTitle,
  Field,
  Input,
  Loading,
  Notice,
} from '../components/ui';
import { api, errorMessage } from '../lib/api';
import { downloadExport } from '../lib/download';
import { emitInboxChange, subscribeInboxChanges } from '../lib/inbox-events';
import { marcarVolverAlChat } from '../lib/volver-al-chat';
import { navigate } from '../lib/navigation';
import { textoDeMensaje } from '../shared/mensajes';
import './inbox.css';

type Estado = 'abierta' | 'pendiente' | 'cerrada';

const EMOJIS_RAPIDOS = [
  '😀', '😄', '😊', '🙂', '😉', '😍', '🤩', '😘',
  '😎', '🤔', '😅', '😂', '🤣', '🙈', '😮', '😢',
  '😭', '😡', '🙏', '👍', '👎', '👏', '🙌', '🤝',
  '💪', '👋', '❤️', '💕', '🔥', '✨', '🎉', '🎁',
  '✅', '❌', '⭐', '💯', '📦', '🛍️', '💰', '💳',
  '📅', '⏰', '📍', '🚚', '📷', '📎', '☕', '🌹',
];

interface Fila {
  jid: string;
  nombre: string;
  numero: string;
  estado: Estado;
  noLeidos: number;
  ultimoTexto: string;
  ultimoMomento: string;
  ultimoDeMi: boolean;
  pausado: boolean;
  fijada: boolean;
  pospuestoHasta?: string;
  etiquetas: string[];
}

interface Pagina {
  conversaciones: Fila[];
  hayMas: boolean;
  siguiente?: { fecha: string; jid: string; fijada: boolean };
}

interface Resumen {
  abiertas: number;
  pendientes: number;
  cerradas: number;
  noLeidos: number;
  pospuestas: number;
  conversacionesSinLeer?: number;
}

interface Media {
  tipo: string;
  mime: string;
  nombre: string;
  tamano: number;
}

interface Mensaje {
  id: number;
  msgId: string;
  chatJid: string;
  autorJid: string;
  desdeMi: boolean;
  momento: string;
  tipo: string;
  texto: string;
  caption: string;
  citaMsgId?: string;
  reenviado: boolean;
  efimero: boolean;
  estado: string;
  error: string;
  media?: Media;
}

interface Nota {
  id: number;
  texto: string;
  autor: string;
  creado: string;
}

interface Negocio {
  id: number;
  titulo: string;
  valorCentavos?: number;
  moneda: string;
  estado: string;
}

interface Contacto {
  jid: string;
  nombre: string;
  numero: string;
  alias: string;
  notas: string;
  bloqueado: boolean;
  recusa?: string;
  etiquetas: string[];
}

interface Conversacion {
  jid: string;
  nombre: string;
  numero: string;
  estado: Estado;
  noLeidos: number;
  pausado: boolean;
  fijada: boolean;
  pausadoMotivo: string;
  pospuestoHasta?: string;
  etiquetas: string[];
  ultimoTexto: string;
  ultimoMomento: string;
  ultimoDeMi: boolean;
  /** Qué agente atiende esta conversación. Sin asignar, el agente por defecto. */
  agenteId: number | null;
  agenteNombre: string;
}

interface Detalle {
  conversacion: Conversacion;
  contacto: Contacto;
  mensajes: Mensaje[];
  notas: Nota[];
  negocios: Negocio[];
  hayMas: boolean;
  puedeResponder: boolean;
  motivoDelVeto: string;
  /** La ventana de 24 h de WhatsApp: si está cerrada hay que mandar plantilla. */
  ventana?: VentanaDeWhatsApp;
}

interface VentanaDeWhatsApp {
  abierta: boolean;
  cierraEn?: string;
  motivo: string;
  aplica: boolean;
}

interface PlantillaWA {
  id: number;
  nombre: string;
  idioma: string;
  categoria: string;
  cuerpo: string;
  variables: number;
  estado: string;
}

interface Etiqueta {
  nombre: string;
  total: number;
}

interface Plantilla {
  id: number;
  titulo: string;
  texto: string;
  actualizado: string;
}

interface TareaContacto {
  id: number;
  titulo: string;
  vence?: string;
  estado: string;
}

const estados: { valor: '' | Estado; texto: string }[] = [
  { valor: '', texto: 'Todas' },
  { valor: 'abierta', texto: 'Abiertas' },
  { valor: 'pendiente', texto: 'Pendientes' },
  { valor: 'cerrada', texto: 'Cerradas' },
];

function iniciales(nombre: string, numero: string) {
  const partes = nombre.trim().split(/\s+/).filter(Boolean);
  if (partes.length >= 2) return (partes[0][0] + partes[1][0]).toUpperCase();
  if (partes.length === 1) return partes[0].slice(0, 2).toUpperCase();
  const digitos = numero.replace(/\D/g, '');
  return digitos.slice(-2) || 'WA';
}

function numeroVisible(fila: Pick<Fila, 'numero' | 'jid'>) {
  if (fila.numero) return fila.numero;
  if (fila.jid.endsWith('@lid')) return 'Número oculto';
  const digitos = fila.jid.split('@')[0].replace(/\D/g, '');
  return digitos ? `+${digitos}` : fila.jid;
}

function hora(iso: string) {
  if (!iso) return '';
  const fecha = new Date(iso);
  if (Number.isNaN(fecha.getTime())) return '';
  return fecha.toLocaleTimeString('es-PE', { hour: '2-digit', minute: '2-digit' });
}

function dia(iso: string) {
  if (!iso) return '';
  const fecha = new Date(iso);
  if (Number.isNaN(fecha.getTime())) return '';
  const hoy = new Date();
  const ayer = new Date();
  ayer.setDate(hoy.getDate() - 1);
  if (fecha.toDateString() === hoy.toDateString()) return 'Hoy';
  if (fecha.toDateString() === ayer.toDateString()) return 'Ayer';
  return fecha.toLocaleDateString('es-PE', { weekday: 'long', day: 'numeric', month: 'long' });
}

function fechaCorta(iso: string) {
  if (!iso) return '';
  const fecha = new Date(iso);
  if (Number.isNaN(fecha.getTime())) return '';
  const hoy = new Date();
  if (fecha.toDateString() === hoy.toDateString()) return hora(iso);
  return fecha.toLocaleDateString('es-PE', { day: '2-digit', month: '2-digit' });
}

function fechaHora(iso: string) {
  if (!iso) return '';
  const fecha = new Date(iso);
  if (Number.isNaN(fecha.getTime())) return '';
  return fecha.toLocaleString('es-PE', {
    day: '2-digit',
    month: 'short',
    hour: '2-digit',
    minute: '2-digit',
  });
}

function fechaParaInput(fecha: Date) {
  const dos = (valor: number) => String(valor).padStart(2, '0');
  return `${fecha.getFullYear()}-${dos(fecha.getMonth() + 1)}-${dos(fecha.getDate())}T${dos(
    fecha.getHours(),
  )}:${dos(fecha.getMinutes())}`;
}

function tiempoAudio(segundos: number) {
  return `${Math.floor(segundos / 60)}:${String(segundos % 60).padStart(2, '0')}`;
}

// En desarrollo Vite entrega el worker como módulo ?url; el Worker necesita
// el archivo crudo. En producción ya viene con su nombre definitivo.
const rutaWorkerAudio = encoderWorker.replace(/\?url$/, '');

function dinero(centavos: number | undefined, moneda: string) {
  if (centavos == null) return 'Sin monto';
  try {
    return new Intl.NumberFormat('es-PE', {
      style: 'currency',
      currency: moneda || 'PEN',
      maximumFractionDigits: 2,
    }).format(centavos / 100);
  } catch {
    return `S/ ${(centavos / 100).toFixed(2)}`;
  }
}

function tamano(bytes: number) {
  if (!bytes) return '';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${Math.round(bytes / 1024)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

// Los grupos de WhatsApp (@g.us), canales y estados no son personas: se
// apartan por defecto en la bandeja y solo aparecen si el dueño los pide.
function esGrupoDeChat(jid: string): boolean {
  const bajo = (jid || '').toLowerCase();
  return (
    bajo.endsWith('@g.us') ||
    bajo.endsWith('@broadcast') ||
    bajo.endsWith('@newsletter') ||
    bajo === 'status@broadcast'
  );
}

const CLAVE_VER_GRUPOS = 'ros-bandeja-grupos';

function verGruposGuardada(): boolean {
  try {
    return localStorage.getItem(CLAVE_VER_GRUPOS) === '1';
  } catch {
    return false;
  }
}

function etiquetaEstado(estado: Estado) {
  if (estado === 'pendiente') return 'Pendiente';
  if (estado === 'cerrada') return 'Cerrada';
  return 'Abierta';
}

// En los datos reales hay conversaciones cuyo nombre es el identificador
// crudo («5191…@s.whatsapp.net»). Eso no le dice nada a nadie: se muestra el
// número, que al menos se puede leer y buscar.
function nombreBonito(nombre: string, numero?: string): string {
  const limpio = (nombre || '').trim();
  if (limpio && !limpio.includes('@')) return limpio;
  const digitos = (numero || limpio).replace(/\D/g, '');
  if (!digitos) return limpio || 'Conversación sin nombre';
  if (digitos.length === 11 && digitos.startsWith('51')) {
    return `+${digitos.slice(0, 2)} ${digitos.slice(2)}`;
  }
  if (digitos.length >= 8) return `+${digitos}`;
  return limpio || 'Conversación sin nombre';
}

function esImagen(media?: Media) {
  return Boolean(media && (media.tipo === 'imagen' || media.mime.startsWith('image/')));
}

function esAudio(media?: Media) {
  return Boolean(media && (media.tipo === 'audio' || media.mime.startsWith('audio/')));
}

export function Inbox({ jid }: { jid?: string }) {
  const [filtro, setFiltro] = useState<'' | Estado>('');
  const [busqueda, setBusqueda] = useState('');
  const [busquedaAplicada, setBusquedaAplicada] = useState('');
  const [soloNoLeidos, setSoloNoLeidos] = useState(false);
  const [atencion, setAtencion] = useState<'' | 'humano' | 'ia'>('');
  const [verGrupos, setVerGrupos] = useState(verGruposGuardada);
  const [pausandoDe, setPausandoDe] = useState('');
  const [etiqueta, setEtiqueta] = useState('');
  const [pagina, setPagina] = useState<Pagina | null>(null);
  const [resumen, setResumen] = useState<Resumen | null>(null);
  const [etiquetas, setEtiquetas] = useState<Etiqueta[]>([]);
  const [cargando, setCargando] = useState(true);
  const [cargandoMas, setCargandoMas] = useState(false);
  const [error, setError] = useState('');
  const [recarga, setRecarga] = useState(0);
  const [detalle, setDetalle] = useState<Detalle | null>(null);
  const [cargandoDetalle, setCargandoDetalle] = useState(false);
  const [errorDetalle, setErrorDetalle] = useState('');
  const [recargaDetalle, setRecargaDetalle] = useState(0);
  const [texto, setTexto] = useState('');
  const [adjunto, setAdjunto] = useState<File | null>(null);
  const [enviando, setEnviando] = useState(false);
  const [aviso, setAviso] = useState('');
  const [avisoBueno, setAvisoBueno] = useState('');
  const [programarAbierto, setProgramarAbierto] = useState(false);
  const [programarCuando, setProgramarCuando] = useState('');
  const [programarError, setProgramarError] = useState('');
  const [programando, setProgramando] = useState(false);
  const [emojiAbierto, setEmojiAbierto] = useState(false);
  const [plantillasAbierto, setPlantillasAbierto] = useState(false);
  // Las plantillas de Meta: el único camino cuando la ventana de 24 h cerró.
  const [plantillaWA, setPlantillaWA] = useState(false);
  const [plantillasWA, setPlantillasWA] = useState<PlantillaWA[]>([]);
  const [plantillaElegida, setPlantillaElegida] = useState<number | null>(null);
  const [variablesWA, setVariablesWA] = useState<string[]>([]);
  const [errorWA, setErrorWA] = useState('');
  const [enviandoWA, setEnviandoWA] = useState(false);
  // La sugerencia de huecos: Rous ✨ lee la conversación y propone los
  // valores; quedan editables y el envío siempre lo da el dueño.
  const [sugiriendoHuecos, setSugiriendoHuecos] = useState(false);
  const [sugerenciaLista, setSugerenciaLista] = useState(false);
  // selección múltiple, reenvío y sugerencia: lo que hace utilizable una
  // bandeja con doscientos chats.
  const [seleccion, setSeleccion] = useState<string[]>([]);
  const [loteOcupado, setLoteOcupado] = useState(false);
  const [etiquetaLote, setEtiquetaLote] = useState('');
  const [sugiriendo, setSugiriendo] = useState(false);
  const [reenviarDe, setReenviarDe] = useState<number | null>(null);
  const [reenviarDestino, setReenviarDestino] = useState('');
  const [reenviarError, setReenviarError] = useState('');
  const [reenviando, setReenviando] = useState(false);
  const [plantillas, setPlantillas] = useState<Plantilla[]>([]);
  const [plantillasCargando, setPlantillasCargando] = useState(false);
  const [plantillasError, setPlantillasError] = useState('');
  const [plantillaTitulo, setPlantillaTitulo] = useState('');
  const [plantillaTexto, setPlantillaTexto] = useState('');
  const [guardandoPlantilla, setGuardandoPlantilla] = useState(false);
  const [borrandoPlantilla, setBorrandoPlantilla] = useState<number | null>(null);
  const [tareasContacto, setTareasContacto] = useState<TareaContacto[]>([]);
  const [tareasCargando, setTareasCargando] = useState(false);
  const [tareaTitulo, setTareaTitulo] = useState('');
  const [tareaVence, setTareaVence] = useState('');
  const [guardandoTarea, setGuardandoTarea] = useState(false);
  const [terminandoTarea, setTerminandoTarea] = useState<number | null>(null);
  const [tareaError, setTareaError] = useState('');
  const [recargaTareas, setRecargaTareas] = useState(0);
  const [grabando, setGrabando] = useState(false);
  const [preparandoAudio, setPreparandoAudio] = useState(false);
  const [segundosAudio, setSegundosAudio] = useState(0);
  const grabador = useRef<Recorder | null>(null);
  const trozosAudio = useRef<ArrayBuffer[]>([]);
  const descartarAudio = useRef(false);
  const relojAudio = useRef<number | null>(null);
  const emojiCaja = useRef<HTMLDivElement | null>(null);
  const emojiPanel = useRef<HTMLDivElement | null>(null);

  useEffect(
    () => () => {
      descartarAudio.current = true;
      if (relojAudio.current !== null) window.clearInterval(relojAudio.current);
      const actual = grabador.current;
      grabador.current = null;
      if (actual) void actual.close().catch(() => {});
    },
    [],
  );
  // La mascota flotante se aparta en la bandeja: con la columna de contacto
  // abierta tapaba el panel de tareas y notas.
  useEffect(() => {
    document.documentElement.dataset.mascotaOculta = '1';
    return () => {
      delete document.documentElement.dataset.mascotaOculta;
    };
  }, []);
  const [contextoAbierto, setContextoAbierto] = useState(false);
  const [modoNota, setModoNota] = useState(false);
  // Los adjuntos que no se pudieron bajar: se muestran como una tarjeta con
  // explicación, no como una imagen rota.
  const [adjuntosFallidos, setAdjuntosFallidos] = useState<Record<string, string>>({});
  // Estado del canal de WhatsApp: si no está conectado se avisa arriba, porque
  // si no la bandeja parece simplesmente muerta.
  const [whatsappEstado, setWhatsappEstado] = useState<string | null>(null);
  const [nota, setNota] = useState('');
  const [nuevaEtiqueta, setNuevaEtiqueta] = useState('');
  // Abrir un negocio con el cliente que se está viendo en la conversación.
  const [negocioAbierto, setNegocioAbierto] = useState(false);
  // Los agentes de IA y cuál atiende esta conversación.
  const [agentes, setAgentes] = useState<{ id: number; nombre: string; esDefecto: boolean }[]>([]);
  const [negocioTitulo, setNegocioTitulo] = useState('');
  const [negocioValor, setNegocioValor] = useState('');
  const [accion, setAccion] = useState('');
  const scroller = useRef<HTMLDivElement>(null);
  const composer = useRef<HTMLTextAreaElement>(null);
  const archivoInput = useRef<HTMLInputElement>(null);
  const pegado = useRef(true);
  const alturaAnterior = useRef<number | null>(null);
  const jidAnterior = useRef<string | undefined>(undefined);

  useEffect(() => {
    const timer = window.setTimeout(() => setBusquedaAplicada(busqueda.trim()), 250);
    return () => window.clearTimeout(timer);
  }, [busqueda]);

  useEffect(() => {
    const controller = new AbortController();
    api<{ channels?: { provider: string; connectionState?: string }[] }>('/api/channel-settings', {
      signal: controller.signal,
    })
      .then((datos) => {
        const canal = datos.channels?.find((item) => item.provider === 'whatsapp');
        setWhatsappEstado(canal?.connectionState ?? null);
      })
      .catch(() => {
        /* si no se puede saber, no se molesta al usuario con un aviso */
      });
    return () => controller.abort();
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    const consulta = new URLSearchParams({ limite: '45' });
    if (filtro) consulta.set('estado', filtro);
    if (busquedaAplicada) consulta.set('q', busquedaAplicada);
    if (soloNoLeidos) consulta.set('noLeidos', '1');
    if (atencion) consulta.set('atencion', atencion);
    if (etiqueta) consulta.set('etiqueta', etiqueta);
    if (!verGrupos) consulta.set('grupos', 'ocultar');
    setCargando(true);
    setError('');
    Promise.all([
      api<Pagina>(`/api/bandeja?${consulta.toString()}`, { signal: controller.signal }),
      api<Resumen>('/api/bandeja/resumen', { signal: controller.signal }),
      api<Etiqueta[]>('/api/bandeja/etiquetas', { signal: controller.signal }),
    ])
      .then(([lista, conteo, tags]) => {
        setPagina(lista);
        setResumen(conteo);
        setEtiquetas(tags);
      })
      .catch((fallo: unknown) => {
        if (fallo instanceof DOMException && fallo.name === 'AbortError') return;
        setError(fallo instanceof Error ? fallo.message : 'No pude leer la bandeja.');
      })
      .finally(() => {
        if (!controller.signal.aborted) setCargando(false);
      });
    return () => controller.abort();
  }, [filtro, busquedaAplicada, soloNoLeidos, atencion, etiqueta, verGrupos, recarga]);

  useEffect(() => {
    const controller = new AbortController();
    if (!jid) {
      setDetalle(null);
      setErrorDetalle('');
      return () => controller.abort();
    }
    if (jidAnterior.current !== jid) {
      jidAnterior.current = jid;
      if (grabador.current) {
        descartarAudio.current = true;
        grabador.current.stop();
      }
      setDetalle(null);
      setTexto('');
      setAdjunto(null);
      setAviso('');
      pegado.current = true;
    }
    setCargandoDetalle(true);
    setErrorDetalle('');
    api<Detalle>(`/api/bandeja/${encodeURIComponent(jid)}?limite=90`, {
      signal: controller.signal,
    })
      .then((datos) => setDetalle(datos))
      .catch((fallo: unknown) => {
        if (fallo instanceof DOMException && fallo.name === 'AbortError') return;
        setErrorDetalle(fallo instanceof Error ? fallo.message : 'No pude abrir la conversación.');
      })
      .finally(() => {
        if (!controller.signal.aborted) setCargandoDetalle(false);
      });
    return () => controller.abort();
  }, [jid, recargaDetalle]);

  useEffect(() => {
    let vivo = true;
    api<{ agentes: { id: number; nombre: string; esDefecto: boolean }[] }>('/api/agentes')
      .then((datos) => {
        if (vivo) setAgentes(datos.agentes ?? []);
      })
      .catch(() => {
        /* si no hay agentes, el panel sigue igual */
      });
    return () => {
      vivo = false;
    };
  }, []);

  useEffect(() => {
    if (!jid) return;
    return subscribeInboxChanges((cambiado) => {
      setRecarga((valor) => valor + 1);
      if (!cambiado || cambiado === jid) setRecargaDetalle((valor) => valor + 1);
    });
  }, [jid]);

  const noLeidos = detalle?.conversacion.noLeidos ?? 0;
  useEffect(() => {
    if (!jid || noLeidos <= 0) return;
    let vigente = true;
    void api(`/api/bandeja/${encodeURIComponent(jid)}/leido`, { method: 'POST' })
      .then(() => {
        if (!vigente) return;
        setDetalle((actual) =>
          actual
            ? {
                ...actual,
                conversacion: { ...actual.conversacion, noLeidos: 0 },
              }
            : actual,
        );
        emitInboxChange();
      })
      .catch(() => undefined);
    return () => {
      vigente = false;
    };
  }, [jid, noLeidos]);

  useLayoutEffect(() => {
    if (!detalle || !scroller.current) return;
    if (alturaAnterior.current != null) {
      scroller.current.scrollTop = scroller.current.scrollHeight - alturaAnterior.current;
      alturaAnterior.current = null;
      return;
    }
    if (pegado.current) scroller.current.scrollTop = scroller.current.scrollHeight;
  }, [detalle]);

  useEffect(() => {
    if (composer.current) {
      composer.current.style.height = 'auto';
      composer.current.style.height = `${Math.min(composer.current.scrollHeight, 150)}px`;
    }
  }, [texto]);

  useEffect(() => {
    if (!emojiAbierto) return;
    const fuera = (evento: PointerEvent) => {
      if (!emojiCaja.current?.contains(evento.target as Node)) setEmojiAbierto(false);
    };
    const escape = (evento: KeyboardEvent) => {
      if (evento.key === 'Escape') {
        setEmojiAbierto(false);
        composer.current?.focus();
      }
    };
    document.addEventListener('pointerdown', fuera);
    document.addEventListener('keydown', escape);
    const foco = requestAnimationFrame(() =>
      emojiPanel.current?.querySelector<HTMLButtonElement>('button')?.focus(),
    );
    return () => {
      document.removeEventListener('pointerdown', fuera);
      document.removeEventListener('keydown', escape);
      cancelAnimationFrame(foco);
    };
  }, [emojiAbierto]);

  useEffect(() => {
    if (!plantillasAbierto) return;
    const controller = new AbortController();
    setPlantillasCargando(true);
    setPlantillasError('');
    api<Plantilla[]>('/api/bandeja/plantillas', { signal: controller.signal })
      .then(setPlantillas)
      .catch((fallo: unknown) => {
        if (fallo instanceof DOMException && fallo.name === 'AbortError') return;
        setPlantillasError(fallo instanceof Error ? fallo.message : 'No pude leer las plantillas.');
      })
      .finally(() => {
        if (!controller.signal.aborted) setPlantillasCargando(false);
      });
    return () => controller.abort();
  }, [plantillasAbierto]);

  useEffect(() => {
    if (!jid) {
      setTareasContacto([]);
      setTareaError('');
      return;
    }
    const controller = new AbortController();
    setTareasCargando(true);
    setTareasContacto([]);
    setTareaError('');
    api<{ tareas: TareaContacto[] }>(
      `/api/tareas?abiertas=true&contacto=${encodeURIComponent(jid)}`,
      { signal: controller.signal },
    )
      .then((respuesta) => setTareasContacto(respuesta.tareas))
      .catch((fallo: unknown) => {
        if (fallo instanceof DOMException && fallo.name === 'AbortError') return;
        setTareaError(fallo instanceof Error ? fallo.message : 'No pude leer las tareas.');
      })
      .finally(() => {
        if (!controller.signal.aborted) setTareasCargando(false);
      });
    return () => controller.abort();
  }, [jid, recargaTareas]);

  const total = useMemo(
    () => (resumen ? resumen.abiertas + resumen.cerradas : 0),
    [resumen],
  );

  async function cargarMas() {
    if (!pagina?.siguiente || cargandoMas) return;
    setCargandoMas(true);
    try {
      const consulta = new URLSearchParams({
        limite: '45',
        antes: pagina.siguiente.fecha,
        antesJid: pagina.siguiente.jid,
        antesFijada: pagina.siguiente.fijada ? '1' : '0',
      });
      if (filtro) consulta.set('estado', filtro);
        if (busquedaAplicada) consulta.set('q', busquedaAplicada);
      if (soloNoLeidos) consulta.set('noLeidos', '1');
      if (atencion) consulta.set('atencion', atencion);
      if (etiqueta) consulta.set('etiqueta', etiqueta);
    if (!verGrupos) consulta.set('grupos', 'ocultar');
      const siguiente = await api<Pagina>(`/api/bandeja?${consulta.toString()}`);
      setPagina((actual) =>
        actual
          ? {
              ...siguiente,
              conversaciones: [...actual.conversaciones, ...siguiente.conversaciones],
            }
          : siguiente,
      );
    } catch (fallo) {
      setError(fallo instanceof Error ? fallo.message : 'No pude cargar más conversaciones.');
    } finally {
      setCargandoMas(false);
    }
  }

  async function cargarAnteriores() {
    if (!jid || !detalle?.mensajes.length || !detalle.hayMas || accion === 'anteriores') return;
    setAccion('anteriores');
    alturaAnterior.current = scroller.current?.scrollHeight ?? null;
    try {
      const primero = detalle.mensajes[0];
      const anteriores = await api<Detalle>(
        `/api/bandeja/${encodeURIComponent(jid)}?limite=90&antes=${primero.id}`,
      );
      setDetalle((actual) =>
        actual
          ? {
              ...actual,
              mensajes: [...anteriores.mensajes, ...actual.mensajes],
              hayMas: anteriores.hayMas,
            }
          : actual,
      );
    } catch (fallo) {
      setAviso(fallo instanceof Error ? fallo.message : 'No pude cargar los mensajes anteriores.');
    } finally {
      setAccion('');
    }
  }

  // Las plantillas de Meta se eligen de una lista que ya está aprobada; aquí
  // no se escriben, solo se mandan con sus variables.
  async function abrirPlantillasWA() {
    setPlantillaWA(true);
    setErrorWA('');
    setPlantillaElegida(null);
    setVariablesWA([]);
    try {
      const datos = await api<{ plantillas: PlantillaWA[] }>('/api/plantillas');
      setPlantillasWA(datos.plantillas ?? []);
    } catch (fallo) {
      setErrorWA(fallo instanceof Error ? fallo.message : 'No pude leer las plantillas.');
    }
  }

  async function enviarPlantillaWA() {
    if (!jid || !plantillaElegida) return;
    setEnviandoWA(true);
    setErrorWA('');
    try {
      await api(`/api/bandeja/${encodeURIComponent(jid)}/plantilla`, {
        method: 'POST',
        body: JSON.stringify({ plantillaId: plantillaElegida, variables: variablesWA }),
      });
      setPlantillaWA(false);
      setAvisoBueno('Plantilla enviada.');
      setRecargaDetalle((n) => n + 1);
    } catch (fallo) {
      setErrorWA(fallo instanceof Error ? fallo.message : 'No pude enviar la plantilla.');
    } finally {
      setEnviandoWA(false);
    }
  }

  // Rous ✨ lee la conversación y propone los valores de los huecos. Lo que
  // no se sabe de la conversación queda vacío, y lo que el dueño ya escribió
  // no se pisa. Si el agente está apagado o falla, no pasa nada: a mano.
  async function sugerirVariables(plantillaID: number) {
    if (!jid) return;
    setSugiriendoHuecos(true);
    try {
      const datos = await api<{ variables: string[] }>(
        `/api/bandeja/${encodeURIComponent(jid)}/plantilla/sugerencia`,
        {
          method: 'POST',
          body: JSON.stringify({ plantillaId: plantillaID }),
        },
      );
      setVariablesWA((prev) =>
        (datos.variables ?? []).map((valor, indice) => valor.trim() || prev[indice] || ''),
      );
      setSugerenciaLista(true);
    } catch {
      setSugerenciaLista(false);
    } finally {
      setSugiriendoHuecos(false);
    }
  }

  // Las acciones en lote. Se manda la lista entera y el servidor devuelve
  // cuántas cambiaron y cuáles no: si algo falla, el dueño se entera.
  async function aplicarLote(accion: string, valor = '') {
    if (seleccion.length === 0) return;
    setLoteOcupado(true);
    try {
      const resultado = await api<{ aplicados: number; fallos: { chat: string; motivo: string }[] }>(
        '/api/bandeja/lote',
        { method: 'POST', body: JSON.stringify({ accion, chats: seleccion, valor }) },
      );
      const fallos = resultado.fallos?.length ?? 0;
      setAvisoBueno(
        `${resultado.aplicados} conversación${resultado.aplicados === 1 ? '' : 'es'} actualizada${
          resultado.aplicados === 1 ? '' : 's'
        }${fallos ? ` · ${fallos} sin cambios` : ''}.`,
      );
      setSeleccion([]);
      setEtiquetaLote('');
      setRecarga((n) => n + 1);
      setRecargaDetalle((n) => n + 1);
    } catch (fallo) {
      setAviso(errorMessage(fallo));
    } finally {
      setLoteOcupado(false);
    }
  }

  function alternarSeleccion(chatJID: string) {
    setSeleccion((actuales) =>
      actuales.includes(chatJID)
        ? actuales.filter((uno) => uno !== chatJID)
        : [...actuales, chatJID],
    );
  }

  // La sugerencia no se manda: rellena el compositor para que el dueño la
  // edite. Mandarla sola sería poner palabras en su boca.
  async function pedirSugerencia() {
    if (!jid || sugiriendo) return;
    setSugiriendo(true);
    setAviso('');
    try {
      const sugerencia = await api<{ texto: string; agente: string; costeUSD: number }>(
        `/api/bandeja/${encodeURIComponent(jid)}/sugerencia`,
        { method: 'POST' },
      );
      if (sugerencia.texto) {
        setTexto(sugerencia.texto);
        setAvisoBueno(`Borrador de ${sugerencia.agente}. Edítalo antes de enviar.`);
      } else {
        setAviso('El agente no propuso nada para este chat.');
      }
    } catch (fallo) {
      setAviso(errorMessage(fallo));
    } finally {
      setSugiriendo(false);
    }
  }

  async function reenviar() {
    if (!jid || !reenviarDe || !reenviarDestino.trim()) return;
    setReenviando(true);
    setReenviarError('');
    try {
      await api(`/api/bandeja/${encodeURIComponent(jid)}/reenviar`, {
        method: 'POST',
        body: JSON.stringify({ mensajeId: reenviarDe, destino: reenviarDestino.trim() }),
      });
      setReenviarDe(null);
      setReenviarDestino('');
      setAvisoBueno('Mensaje reenviado.');
    } catch (fallo) {
      setReenviarError(errorMessage(fallo));
    } finally {
      setReenviando(false);
    }
  }

  // Atajos. Son tres y no más: los que se usan a diario en una bandeja.
  // Cualquier tecla dentro de un campo de texto se respeta.
  useEffect(() => {
    function alPulsar(evento: KeyboardEvent) {
      const destino = evento.target as HTMLElement | null;
      const escribiendo =
        destino &&
        (destino.tagName === 'INPUT' ||
          destino.tagName === 'TEXTAREA' ||
          destino.isContentEditable);

      if (evento.key === '/' && !escribiendo) {
        evento.preventDefault();
        document
          .querySelector<HTMLInputElement>('.inbox-search input')
          ?.focus();
        return;
      }
      if (evento.key === 'Escape' && !escribiendo) {
        setSeleccion([]);
        return;
      }
      if (evento.key === 's' && !escribiendo && jid) {
        evento.preventDefault();
        alternarSeleccion(jid);
      }
    }
    window.addEventListener('keydown', alPulsar);
    return () => window.removeEventListener('keydown', alPulsar);
  }, [jid]);

  async function enviar() {
    if (grabando || preparandoAudio) return;
    if (adjunto) return enviarAdjunto();
    const cuerpo = texto.trim();
    if (!jid || !cuerpo || enviando) return;
    setEnviando(true);
    setAviso('');
    try {
      await api('/api/mensajes', {
        method: 'POST',
        body: JSON.stringify({ chatJid: jid, texto: cuerpo }),
      });
      setTexto('');
      pegado.current = true;
      setRecargaDetalle((valor) => valor + 1);
      emitInboxChange();
      window.setTimeout(() => composer.current?.focus(), 0);
    } catch (fallo) {
      setAviso(fallo instanceof Error ? fallo.message : 'No pude enviar el mensaje.');
    } finally {
      setEnviando(false);
    }
  }

  async function guardarNota() {
    const cuerpo = texto.trim();
    if (!jid || !cuerpo || enviando) return;
    setEnviando(true);
    setAviso('');
    try {
      await api(`/api/bandeja/${encodeURIComponent(jid)}/nota`, {
        method: 'POST',
        body: JSON.stringify({ texto: cuerpo }),
      });
      setTexto('');
      setRecargaDetalle((valor) => valor + 1);
      emitInboxChange();
      window.setTimeout(() => composer.current?.focus(), 0);
    } catch (fallo) {
      setAviso(fallo instanceof Error ? fallo.message : 'No pude guardar la nota.');
    } finally {
      setEnviando(false);
    }
  }

  async function enviarAdjunto() {
    if (!jid || !adjunto || enviando || grabando || preparandoAudio) return;
    const esAudio = adjunto.type.startsWith('audio/');
    const pie = esAudio ? '' : texto.trim();
    if (Array.from(pie).length > 1024) {
      setAviso('El pie del archivo no puede pasar de 1024 caracteres.');
      return;
    }
    setEnviando(true);
    setAviso('');
    let audioEnviado = false;
    try {
      const datos = new FormData();
      datos.set('chatJid', jid);
      if (pie) datos.set('pie', pie);
      datos.set('archivo', adjunto);
      await api('/api/mensajes/archivo', { method: 'POST', body: datos });
      audioEnviado = esAudio;
      setAdjunto(null);
      if (esAudio && texto.trim()) {
        await api('/api/mensajes', {
          method: 'POST',
          body: JSON.stringify({ chatJid: jid, texto: texto.trim() }),
        });
      }
      setTexto('');
      pegado.current = true;
      setRecargaDetalle((valor) => valor + 1);
      emitInboxChange();
      window.setTimeout(() => composer.current?.focus(), 0);
    } catch (fallo) {
      const detalle = fallo instanceof Error ? fallo.message : 'No pude enviar el archivo.';
      setAviso(
        audioEnviado
          ? `El audio se envió, pero el texto no: ${detalle}`
          : esAudio
            ? `No pude enviar el audio: ${detalle}`
            : detalle,
      );
    } finally {
      setEnviando(false);
    }
  }

  function elegirArchivo(event: ChangeEvent<HTMLInputElement>) {
    const archivo = event.target.files?.[0];
    event.target.value = '';
    if (!archivo) return;
    if (archivo.size > 25 * 1024 * 1024) {
      setAviso('El archivo pasa de 25 MB.');
      return;
    }
    setAdjunto(archivo);
    setAviso('');
    window.setTimeout(() => composer.current?.focus(), 0);
  }

  function abrirProgramar() {
    if (!texto.trim()) return;
    const cuando = new Date(Date.now() + 10 * 60 * 1000);
    setProgramarCuando(fechaParaInput(cuando));
    setProgramarError('');
    setProgramarAbierto(true);
  }

  function insertarEmoji(emoji: string) {
    const campo = composer.current;
    const inicio = campo?.selectionStart ?? texto.length;
    const fin = campo?.selectionEnd ?? inicio;
    setTexto(texto.slice(0, inicio) + emoji + texto.slice(fin));
    setEmojiAbierto(false);
    requestAnimationFrame(() => {
      campo?.focus();
      campo?.setSelectionRange(inicio + emoji.length, inicio + emoji.length);
    });
  }

  function insertarPlantilla(plantilla: Plantilla) {
    const campo = composer.current;
    const nombre = detalle?.contacto.nombre || detalle?.conversacion.nombre || '';
    const limpio = plantilla.texto.replaceAll('{{nombre}}', nombre);
    const inicio = campo?.selectionStart ?? texto.length;
    const fin = campo?.selectionEnd ?? inicio;
    const siguiente = texto.slice(0, inicio) + limpio + texto.slice(fin);
    setTexto(siguiente);
    setPlantillasAbierto(false);
    // Radix devuelve el foco a su disparador al cerrar; esperamos a que termine
    // para que el cursor quede en el mensaje y se pueda seguir escribiendo.
    window.setTimeout(() => {
      campo?.focus();
      campo?.setSelectionRange(inicio + limpio.length, inicio + limpio.length);
    }, 180);
  }

  async function guardarPlantilla() {
    if (guardandoPlantilla) return;
    const titulo = plantillaTitulo.trim();
    const contenido = plantillaTexto.trim();
    if (!titulo || !contenido) {
      setPlantillasError('Ponle un título y un texto a la plantilla.');
      return;
    }
    setGuardandoPlantilla(true);
    setPlantillasError('');
    try {
      const nueva = await api<Plantilla>('/api/bandeja/plantillas', {
        method: 'POST',
        body: JSON.stringify({ titulo, texto: contenido }),
      });
      setPlantillas((actual) => [nueva, ...actual]);
      setPlantillaTitulo('');
      setPlantillaTexto('');
    } catch (fallo) {
      setPlantillasError(fallo instanceof Error ? fallo.message : 'No pude guardar la plantilla.');
    } finally {
      setGuardandoPlantilla(false);
    }
  }

  async function borrarPlantilla(id: number) {
    if (borrandoPlantilla !== null) return;
    setBorrandoPlantilla(id);
    setPlantillasError('');
    try {
      await api(`/api/bandeja/plantillas/${id}`, { method: 'DELETE' });
      setPlantillas((actual) => actual.filter((item) => item.id !== id));
    } catch (fallo) {
      setPlantillasError(fallo instanceof Error ? fallo.message : 'No pude borrar la plantilla.');
    } finally {
      setBorrandoPlantilla(null);
    }
  }


  async function crearTareaContacto() {
    if (!jid || guardandoTarea) return;
    const titulo = tareaTitulo.trim();
    if (!titulo) return;
    setGuardandoTarea(true);
    setTareaError('');
    try {
      await api('/api/tareas', {
        method: 'POST',
        body: JSON.stringify({ titulo, vence: tareaVence, chatJid: jid }),
      });
      setTareaTitulo('');
      setTareaVence('');
      setRecargaTareas((valor) => valor + 1);
    } catch (fallo) {
      setTareaError(fallo instanceof Error ? fallo.message : 'No pude crear la tarea.');
    } finally {
      setGuardandoTarea(false);
    }
  }

  async function terminarTareaContacto(id: number) {
    if (terminandoTarea !== null) return;
    setTerminandoTarea(id);
    setTareaError('');
    try {
      await api(`/api/tareas/${id}/terminar`, { method: 'POST' });
      setRecargaTareas((valor) => valor + 1);
    } catch (fallo) {
      setTareaError(fallo instanceof Error ? fallo.message : 'No pude terminar la tarea.');
    } finally {
      setTerminandoTarea(null);
    }
  }

  function cerrarGrabador() {
    const actual = grabador.current;
    grabador.current = null;
    if (actual) void actual.close().catch(() => {});
  }

  async function grabarAudio() {
    if (grabando || preparandoAudio || enviando) return;
    if (!Recorder.isRecordingSupported()) {
      setAviso('Tu navegador no puede grabar audio.');
      return;
    }
    setPreparandoAudio(true);
    setAviso('');
    try {
      const rec = new Recorder({
        encoderPath: rutaWorkerAudio,
        numberOfChannels: 1,
        encoderSampleRate: 48000,
        encoderApplication: 2048,
        encoderBitRate: 32000,
        streamPages: false,
      });
      grabador.current = rec;
      trozosAudio.current = [];
      descartarAudio.current = false;
      rec.ondataavailable = (datos) => trozosAudio.current.push(datos);
      rec.onstop = () => {
        rec.onstop = null;
        if (relojAudio.current !== null) {
          window.clearInterval(relojAudio.current);
          relojAudio.current = null;
        }
        setGrabando(false);
        setSegundosAudio(0);
        cerrarGrabador();
        if (descartarAudio.current) {
          descartarAudio.current = false;
          trozosAudio.current = [];
          return;
        }
        const audio = new Blob(trozosAudio.current, { type: 'audio/ogg' });
        trozosAudio.current = [];
        if (!audio.size) {
          setAviso('La grabación quedó vacía. Inténtalo otra vez.');
          return;
        }
        const archivo = new File([audio], `nota-de-voz-${Date.now()}.ogg`, {
          type: 'audio/ogg',
        });
        setAdjunto(archivo);
        setAviso('');
        window.setTimeout(() => composer.current?.focus(), 0);
      };
      await rec.start();
      setGrabando(true);
      setSegundosAudio(0);
      relojAudio.current = window.setInterval(() => {
        setSegundosAudio((segundos) => {
          if (segundos >= 299) {
            rec.stop();
            return 300;
          }
          return segundos + 1;
        });
      }, 1000);
    } catch {
      descartarAudio.current = true;
      cerrarGrabador();
      setAviso('No pude acceder al micrófono. Revisa el permiso del navegador.');
    } finally {
      setPreparandoAudio(false);
    }
  }

  function detenerGrabacion() {
    grabador.current?.stop();
  }

  function cancelarGrabacion() {
    descartarAudio.current = true;
    grabador.current?.stop();
  }

  async function programarMensaje() {
    if (!jid || !detalle || !texto.trim() || programando) return;
    const cuando = new Date(programarCuando);
    if (Number.isNaN(cuando.getTime()) || cuando.getTime() <= Date.now() + 30_000) {
      setProgramarError('Elige una fecha y hora futuras.');
      return;
    }
    setProgramando(true);
    setProgramarError('');
    try {
      await api('/api/schedules', {
        method: 'POST',
        body: JSON.stringify({
          title: `Mensaje a ${detalle.conversacion.nombre}`.slice(0, 120),
          prompt: texto.trim(),
          kind: 'once',
          runAt: cuando.toISOString(),
          timeZone: Intl.DateTimeFormat().resolvedOptions().timeZone || 'America/Lima',
          chatJid: jid,
        }),
      });
      setProgramarAbierto(false);
      setTexto('');
      setAvisoBueno(`Mensaje programado para ${fechaHora(cuando.toISOString())}`);
      window.setTimeout(() => composer.current?.focus(), 0);
    } catch (fallo) {
      setProgramarError(fallo instanceof Error ? fallo.message : 'No pude programar el mensaje.');
    } finally {
      setProgramando(false);
    }
  }

  async function cambiarEstado(estado: Estado) {
    if (!jid) return;
    setAccion('estado');
    setAviso('');
    try {
      await api(`/api/bandeja/${encodeURIComponent(jid)}/estado`, {
        method: 'POST',
        body: JSON.stringify({ estado }),
      });
      setRecargaDetalle((valor) => valor + 1);
      emitInboxChange();
    } catch (fallo) {
      setAviso(fallo instanceof Error ? fallo.message : 'No pude cambiar el estado.');
    } finally {
      setAccion('');
    }
  }

  // La pausa es por chat: apagar al agente en uno no toca a los demás.
  async function alternarPausaDe(fila: Fila) {
    setPausandoDe(fila.jid);
    try {
      await api<{ pausado: boolean }>(`/api/bandeja/${encodeURIComponent(fila.jid)}/pausar`, {
        method: 'POST',
        body: JSON.stringify({
          pausado: !fila.pausado,
          motivo: fila.pausado ? '' : 'La IA queda en silencio; respondo yo.',
        }),
      });
      setPagina((actual) =>
        actual
          ? {
              ...actual,
              conversaciones: actual.conversaciones.map((una) =>
                una.jid === fila.jid
                  ? {
                      ...una,
                      pausado: !fila.pausado,
                      ...(fila.pausado ? { pospuestoHasta: una.pospuestoHasta } : {}),
                    }
                  : una,
              ),
            }
          : actual,
      );
      emitInboxChange();
    } catch (fallo) {
      setError(errorMessage(fallo));
    } finally {
      setPausandoDe('');
    }
  }

  async function alternarPausa() {
    if (!jid || !detalle) return;
    setAccion('pausa');
    setAviso('');
    try {
      await api(`/api/bandeja/${encodeURIComponent(jid)}/pausar`, {
        method: 'POST',
        body: JSON.stringify({
          pausado: !detalle.conversacion.pausado,
          motivo: detalle.conversacion.pausado ? '' : 'La IA queda en silencio; respondo yo.',
        }),
      });
      setRecargaDetalle((valor) => valor + 1);
      emitInboxChange();
    } catch (fallo) {
      setAviso(fallo instanceof Error ? fallo.message : 'No pude cambiar la pausa.');
    } finally {
      setAccion('');
    }
  }

  async function alternarFijada() {
    if (!jid || !detalle) return;
    setAccion('fijar');
    try {
      await api(`/api/bandeja/${encodeURIComponent(jid)}/fijar`, {
        method: 'POST',
        body: JSON.stringify({ fijada: !detalle.conversacion.fijada }),
      });
      setRecargaDetalle((valor) => valor + 1);
      emitInboxChange();
    } catch (fallo) {
      setAviso(fallo instanceof Error ? fallo.message : 'No pude fijar la conversación.');
    } finally {
      setAccion('');
    }
  }

  async function exportarConversacion() {
    if (!jid) return;
    setAccion('exportar');
    setAviso('');
    try {
      await downloadExport(
        `/api/bandeja/${encodeURIComponent(jid)}/exportar`,
        'conversacion.csv',
        'la conversación',
      );
    } catch (fallo) {
      setAviso(fallo instanceof Error ? fallo.message : 'No pude exportar la conversación.');
    } finally {
      setAccion('');
    }
  }

  async function posponer(horas: number | null) {
    if (!jid) return;
    setAccion('posponer');
    setAviso('');
    try {
      const hasta =
        horas == null ? null : new Date(Date.now() + horas * 60 * 60 * 1000).toISOString();
      await api(`/api/bandeja/${encodeURIComponent(jid)}/posponer`, {
        method: 'POST',
        body: JSON.stringify({ hasta }),
      });
      setRecargaDetalle((valor) => valor + 1);
      emitInboxChange();
    } catch (fallo) {
      setAviso(fallo instanceof Error ? fallo.message : 'No pude posponer la conversación.');
    } finally {
      setAccion('');
    }
  }

  async function guardarEtiquetas(siguientes: string[]) {
    if (!jid) return;
    setAccion('etiquetas');
    setAviso('');
    try {
      const respuesta = await api<{ etiquetas: string[] }>(
        `/api/bandeja/${encodeURIComponent(jid)}/etiquetas`,
        { method: 'POST', body: JSON.stringify({ etiquetas: siguientes }) },
      );
      setDetalle((actual) =>
        actual
          ? {
              ...actual,
              conversacion: { ...actual.conversacion, etiquetas: respuesta.etiquetas },
              contacto: { ...actual.contacto, etiquetas: respuesta.etiquetas },
            }
          : actual,
      );
      emitInboxChange();
    } catch (fallo) {
      setAviso(fallo instanceof Error ? fallo.message : 'No pude guardar las etiquetas.');
    } finally {
      setAccion('');
    }
  }

  async function agregarEtiqueta() {
    const limpia = nuevaEtiqueta.trim().toLowerCase();
    if (!limpia || !detalle) return;
    if (detalle.conversacion.etiquetas.includes(limpia)) {
      setNuevaEtiqueta('');
      return;
    }
    setNuevaEtiqueta('');
    await guardarEtiquetas([...detalle.conversacion.etiquetas, limpia]);
  }

  // Cambia el agente que atiende esta conversación. Con el valor en cero
  // vuelve el agente por defecto.
  async function cambiarAgente(agenteId: number) {
    if (!jid) return;
    setAccion('agente');
    setAviso('');
    try {
      await api('/api/agentes/asignar', {
        method: 'POST',
        body: JSON.stringify({ chatJid: jid, agenteId }),
      });
      setRecargaDetalle((valor) => valor + 1);
    } catch (fallo) {
      setAviso(fallo instanceof Error ? fallo.message : 'No pude cambiar el agente.');
    } finally {
      setAccion('');
    }
  }

  // Abre un negocio para el contacto de esta conversacion. El titulo se
  // inventa el sistema si se deja en blanco: el nombre del contacto.
  async function abrirNegocio() {
    if (!jid) return;
    setAccion('negocio');
    setAviso('');
    const valor = negocioValor.trim();
    try {
      await api(`/api/bandeja/${encodeURIComponent(jid)}/negocio`, {
        method: 'POST',
        body: JSON.stringify({
          titulo: negocioTitulo.trim(),
          valorCentavos: valor ? Math.round(Number(valor) * 100) : null,
        }),
      });
      setNegocioTitulo('');
      setNegocioValor('');
      setNegocioAbierto(false);
      setRecargaDetalle((valor) => valor + 1);
      emitInboxChange();
    } catch (fallo) {
      setAviso(fallo instanceof Error ? fallo.message : 'No pude abrir el negocio.');
    } finally {
      setAccion('');
    }
  }

  async function agregarNota() {
    const cuerpo = nota.trim();
    if (!jid || !cuerpo) return;
    setAccion('nota');
    setAviso('');
    try {
      await api(`/api/bandeja/${encodeURIComponent(jid)}/nota`, {
        method: 'POST',
        body: JSON.stringify({ texto: cuerpo }),
      });
      setNota('');
      setRecargaDetalle((valor) => valor + 1);
      emitInboxChange();
    } catch (fallo) {
      setAviso(fallo instanceof Error ? fallo.message : 'No pude guardar la nota.');
    } finally {
      setAccion('');
    }
  }

  async function borrarNota(id: number) {
    if (!jid) return;
    setAccion(`nota-${id}`);
    try {
      await api(`/api/bandeja/${encodeURIComponent(jid)}/notas/${id}`, { method: 'DELETE' });
      setDetalle((actual) =>
        actual ? { ...actual, notas: actual.notas.filter((item) => item.id !== id) } : actual,
      );
      emitInboxChange();
    } catch (fallo) {
      setAviso(fallo instanceof Error ? fallo.message : 'No pude borrar la nota.');
    } finally {
      setAccion('');
    }
  }

  const abrir = (destino: string) => {
    setContextoAbierto(false);
    navigate(destino);
  };
  const activas = resumen ? Math.max(0, resumen.abiertas - resumen.pendientes) : 0;
  const cuenta = (valor: '' | Estado) => {
    if (valor === '') return total;
    if (valor === 'abierta') return activas;
    if (valor === 'pendiente') return resumen?.pendientes ?? 0;
    return resumen?.cerradas ?? 0;
  };

  return (
    <div className={`inbox-page ${jid ? 'has-thread' : ''}`}>
      <aside className="inbox-list" aria-label="Conversaciones de WhatsApp">
        <header className="inbox-list-head">
          <div>
            <p className="inbox-kicker">WhatsApp</p>
            <h1>Bandeja</h1>
          </div>
          <span className="inbox-total" title="Conversaciones guardadas">
            {total}
          </span>
        </header>

        {whatsappEstado && whatsappEstado !== 'connected' && (
          <div className="inbox-aviso-canal">
            <Notice kind="info">
              WhatsApp no está conectado: se puede leer el historial, pero no
              mandar mensajes ni bajar adjuntos.{' '}
              <button
                type="button"
                className="inbox-aviso-enlace"
                onClick={() => navigate('/channels')}
              >
                Conectar WhatsApp
              </button>
            </Notice>
          </div>
        )}

        <div className="inbox-tabs" role="group" aria-label="Filtrar por estado">
          {estados.map((item) => (
            <button
              key={item.valor || 'todas'}
              type="button"
              className={`inbox-tab ${filtro === item.valor ? 'is-active' : ''}`}
              aria-pressed={filtro === item.valor}
              onClick={() => setFiltro(item.valor)}
            >
              {item.texto}
              <span>{cuenta(item.valor)}</span>
            </button>
          ))}
        </div>

        <div className="inbox-search">
          <Search size={16} aria-hidden="true" />
          <Input
            type="search"
            aria-label="Buscar por nombre, número o mensaje"
            placeholder="Buscar conversación…"
            value={busqueda}
            onChange={(event) => setBusqueda(event.target.value)}
          />
          {busqueda && (
            <button
              type="button"
              className="inbox-search-clear"
              aria-label="Limpiar búsqueda"
              onClick={() => setBusqueda('')}
            >
              <X size={14} aria-hidden="true" />
            </button>
          )}
        </div>

        <div className="inbox-filters">
          <button
            type="button"
            className={`inbox-filter-chip ${soloNoLeidos ? 'is-active' : ''}`}
            aria-pressed={soloNoLeidos}
            onClick={() => setSoloNoLeidos((valor) => !valor)}
          >
            <Filter size={14} aria-hidden="true" />
            Sin leer
            {resumen && (resumen.conversacionesSinLeer ?? resumen.noLeidos) > 0 ? (
              <span>{resumen.conversacionesSinLeer ?? resumen.noLeidos}</span>
            ) : null}
          </button>
          <button
            type="button"
            className={`inbox-filter-chip ${atencion === 'humano' ? 'is-active' : ''}`}
            aria-pressed={atencion === 'humano'}
            aria-label="Conversaciones que atiendo yo"
            onClick={() => setAtencion((valor) => (valor === 'humano' ? '' : 'humano'))}
          >
            <UserRound size={14} aria-hidden="true" />
            Míos
          </button>
          <button
            type="button"
            className={`inbox-filter-chip ${atencion === 'ia' ? 'is-active' : ''}`}
            aria-pressed={atencion === 'ia'}
            aria-label="Conversaciones atendidas por la IA"
            onClick={() => setAtencion((valor) => (valor === 'ia' ? '' : 'ia'))}
          >
            <Bot size={14} aria-hidden="true" />
            Del agente
          </button>
          <button
            type="button"
            className={`inbox-filter-chip ${verGrupos ? 'is-active' : ''}`}
            aria-pressed={verGrupos}
            aria-label="Mostrar también los grupos de WhatsApp"
            onClick={() => {
              const siguientes = !verGrupos;
              setVerGrupos(siguientes);
              try {
                if (siguientes) localStorage.setItem(CLAVE_VER_GRUPOS, '1');
                else localStorage.removeItem(CLAVE_VER_GRUPOS);
              } catch {
                /* sin localStorage igual funciona en la sesión */
              }
            }}
          >
            <Users size={14} aria-hidden="true" />
            Grupos
          </button>
          <label className="inbox-tag-select">
            <span className="sr-only">Filtrar por etiqueta</span>
            <select value={etiqueta} onChange={(event) => setEtiqueta(event.target.value)}>
              <option value="">Todas las etiquetas</option>
              {etiquetas.map((item) => (
                <option key={item.nombre} value={item.nombre}>
                  {item.nombre} ({item.total})
                </option>
              ))}
            </select>
            <ChevronDown size={14} aria-hidden="true" />
          </label>
        </div>

        {error && (
          <div className="inbox-list-notice">
            <Notice kind="error" onDismiss={() => setError('')}>
              {error}
            </Notice>
          </div>
        )}

        <div className="inbox-list-scroll">
          {cargando && !pagina ? (
            <Loading label="Cargando conversaciones…" />
          ) : !pagina?.conversaciones.length ? (
            <div className="inbox-empty-list">
              <MessageSquareText size={26} aria-hidden="true" />
              <p>No hay conversaciones con este filtro.</p>
              {(busqueda || filtro || soloNoLeidos || atencion || verGrupos || etiqueta) && (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    setBusqueda('');
                    setFiltro('');
                    setSoloNoLeidos(false);
                    setAtencion('');
                    setVerGrupos(false);
                    try {
                      localStorage.removeItem(CLAVE_VER_GRUPOS);
                    } catch {
                      /* igual funciona en la sesión */
                    }
                    setEtiqueta('');
                  }}
                >
                  Limpiar filtros
                </Button>
              )}
            </div>
          ) : (
            <>
              {seleccion.length > 0 && (
                <div className="inbox-lote" role="region" aria-label="Acciones en lote">
                  <strong>{seleccion.length} seleccionadas</strong>
                  <Button size="sm" variant="ghost" disabled={loteOcupado}
                    onClick={() => void aplicarLote('leido')}>
                    Leído
                  </Button>
                  <Button size="sm" variant="ghost" disabled={loteOcupado}
                    onClick={() => void aplicarLote('pausar')}>
                    Pausar IA
                  </Button>
                  <Button size="sm" variant="ghost" disabled={loteOcupado}
                    onClick={() => void aplicarLote('reanudar')}>
                    Reanudar
                  </Button>
                  <Button size="sm" variant="ghost" disabled={loteOcupado}
                    onClick={() => void aplicarLote('archivar')}>
                    Archivar
                  </Button>
                  <Input
                    value={etiquetaLote}
                    placeholder="etiqueta"
                    aria-label="Etiqueta para las seleccionadas"
                    onChange={(evento) => setEtiquetaLote(evento.target.value)}
                  />
                  <Button
                    size="sm"
                    variant="ghost"
                    disabled={loteOcupado || !etiquetaLote.trim()}
                    onClick={() => void aplicarLote('etiquetar', etiquetaLote)}
                  >
                    Etiquetar
                  </Button>
                  <Button size="sm" variant="ghost" onClick={() => setSeleccion([])}>
                    Limpiar
                  </Button>
                </div>
              )}

              <ul className="inbox-rows">
                {pagina.conversaciones.map((fila) => {
                  const activa = fila.jid === jid;
                  return (
                    <li key={fila.jid}>
                      <a
                        href={`/inbox/${encodeURIComponent(fila.jid)}`}
                        className={`inbox-row ${activa ? 'is-active' : ''} ${
                          fila.noLeidos > 0 ? 'has-unread' : ''
                        }`}
                        aria-current={activa ? 'page' : undefined}
                        onClick={(event) => {
                          if (
                            event.metaKey ||
                            event.ctrlKey ||
                            event.shiftKey ||
                            event.altKey ||
                            event.button !== 0
                          )
                            return;
                          event.preventDefault();
                          abrir(`/inbox/${encodeURIComponent(fila.jid)}`);
                        }}
                      >
                        <input
                          type="checkbox"
                          className="inbox-seleccion"
                          aria-label={`Seleccionar ${nombreBonito(fila.nombre, fila.numero)}`}
                          checked={seleccion.includes(fila.jid)}
                          onClick={(event) => event.preventDefault()}
                          onChange={() => alternarSeleccion(fila.jid)}
                        />
                        <span className="inbox-avatar" aria-hidden="true">
                          {iniciales(fila.nombre, fila.numero)}
                        </span>
                        <span className="inbox-row-body">
                          <span className="inbox-row-top">
                            <strong>{nombreBonito(fila.nombre, fila.numero)}</strong>
                            <span className="inbox-row-top-derecha">
                              <time dateTime={fila.ultimoMomento}>{fechaCorta(fila.ultimoMomento)}</time>
                              <button
                                type="button"
                                className={`inbox-row-pausa ${fila.pausado ? 'is-activo' : ''}`}
                                aria-pressed={fila.pausado}
                                aria-label={
                                  fila.pausado
                                    ? 'Reanudar la IA en este chat'
                                    : 'Tomar este chat: la IA deja de contestar'
                                }
                                title={
                                  fila.pausado
                                    ? 'Reanudar la IA en este chat'
                                    : 'Tomar este chat: la IA deja de contestar'
                                }
                                disabled={pausandoDe === fila.jid}
                                onClick={(evento) => {
                                  evento.preventDefault();
                                  evento.stopPropagation();
                                  void alternarPausaDe(fila);
                                }}
                              >
                                <Clock size={14} aria-hidden="true" />
                              </button>
                            </span>
                          </span>
                          <span className="inbox-row-preview">
                            <span>
                              {fila.ultimoDeMi ? 'Tú: ' : ''}
                              {fila.ultimoTexto ? textoDeMensaje(fila.ultimoTexto) : 'Sin mensajes todavía'}
                            </span>
                            {fila.noLeidos > 0 && (
                              <span className="inbox-unread" aria-label={`${fila.noLeidos} sin leer`}>
                                {fila.noLeidos > 99 ? '99+' : fila.noLeidos}
                              </span>
                            )}
                          </span>
                          {(esGrupoDeChat(fila.jid) ||
                            fila.fijada ||
                            fila.pausado ||
                            fila.estado !== 'abierta' ||
                            fila.etiquetas.length > 0) && (
                            <span className="inbox-row-meta">
                              {esGrupoDeChat(fila.jid) && (
                                <span className="inbox-mini-tag is-group">
                                  <Users size={11} aria-hidden="true" /> Grupo
                                </span>
                              )}
                              {fila.fijada && (
                                <span className="inbox-mini-tag is-pin">
                                  <Flag size={11} aria-hidden="true" /> Fijada
                                </span>
                              )}
                              {fila.pausado && (
                                <span className="inbox-mini-tag is-muted">IA en pausa</span>
                              )}
                              {fila.estado !== 'abierta' && (
                                <span className={`inbox-mini-tag is-${fila.estado}`}>
                                  {etiquetaEstado(fila.estado)}
                                </span>
                              )}
                              {fila.etiquetas.slice(0, 2).map((tag) => (
                                <span className="inbox-mini-tag is-tag" key={tag}>
                                  {tag}
                                </span>
                              ))}
                            </span>
                          )}
                        </span>
                      </a>
                    </li>
                  );
                })}
              </ul>
              {pagina.hayMas && (
                <button
                  type="button"
                  className="inbox-more"
                  onClick={() => void cargarMas()}
                  disabled={cargandoMas}
                >
                  {cargandoMas ? 'Cargando…' : 'Ver conversaciones anteriores'}
                </button>
              )}
            </>
          )}
        </div>
      </aside>

      <section className="inbox-thread" aria-label="Conversación">
        {!jid ? (
          <div className="inbox-empty-thread">
            <span className="inbox-empty-icon">
              <MessageSquareText size={30} aria-hidden="true" />
            </span>
            <h2>Tu bandeja, en orden.</h2>
            <p>
              Elige una conversación para leerla, responder y dejar la ficha del contacto lista.
            </p>
          </div>
        ) : cargandoDetalle && !detalle ? (
          <Loading label="Abriendo la conversación…" />
        ) : errorDetalle ? (
          <div className="inbox-error-thread">
            <Notice kind="error">{errorDetalle}</Notice>
            <Button variant="outline" onClick={() => abrir('/inbox')}>
              <ArrowLeft size={16} aria-hidden="true" />
              Volver a la bandeja
            </Button>
          </div>
        ) : detalle ? (
          <>
            <header className="inbox-thread-head">
              <button
                type="button"
                className="inbox-icon-button inbox-back"
                aria-label="Volver a la lista"
                onClick={() => abrir('/inbox')}
              >
                <ArrowLeft size={18} aria-hidden="true" />
              </button>
              <span className="inbox-avatar is-small" aria-hidden="true">
                {iniciales(
                    nombreBonito(detalle.conversacion.nombre, detalle.conversacion.numero),
                    detalle.conversacion.numero,
                  )}
              </span>
              <div className="inbox-thread-title">
                <h2>{nombreBonito(detalle.conversacion.nombre, detalle.conversacion.numero)}</h2>
                <p>
                  {numeroVisible({
                    numero: detalle.conversacion.numero,
                    jid: detalle.conversacion.jid,
                  })}
                  <span aria-hidden="true"> · </span>
                  <span className={`inbox-estado is-${detalle.conversacion.estado}`}>
                    {etiquetaEstado(detalle.conversacion.estado)}
                  </span>
                  {detalle.conversacion.pausado && (
                    <>
                      <span aria-hidden="true"> · </span>
                      <span>IA en pausa</span>
                    </>
                  )}
                </p>
              </div>
              <div className="inbox-thread-actions">
                <button
                  type="button"
                  className={`inbox-icon-button ${detalle.conversacion.fijada ? 'is-active' : ''}`}
                  aria-label={detalle.conversacion.fijada ? 'Soltar conversación' : 'Fijar arriba'}
                  title={detalle.conversacion.fijada ? 'Soltar conversación' : 'Fijar arriba'}
                  aria-pressed={detalle.conversacion.fijada}
                  disabled={accion === 'fijar'}
                  onClick={() => void alternarFijada()}
                >
                  <Flag size={18} aria-hidden="true" />
                </button>
                <button
                  type="button"
                  className={`inbox-icon-button ${detalle.conversacion.pausado ? 'is-active' : ''}`}
                  aria-label={detalle.conversacion.pausado ? 'Reanudar la IA' : 'Pausar la IA'}
                  title={detalle.conversacion.pausado ? 'Reanudar la IA' : 'Pausar la IA'}
                  aria-pressed={detalle.conversacion.pausado}
                  disabled={accion === 'pausa'}
                  onClick={() => void alternarPausa()}
                >
                  <Clock size={18} aria-hidden="true" />
                </button>
                <button
                  type="button"
                  className="inbox-icon-button inbox-context-toggle"
                  aria-label="Ver la ficha del contacto en Clientes"
                  title="Ficha del contacto en Clientes"
                  disabled={!detalle?.contacto.jid}
                  onClick={() => {
                    marcarVolverAlChat(detalle.contacto.jid);
                    navigate(`/contactos/${encodeURIComponent(detalle.contacto.jid)}`);
                  }}
                >
                  <UserRound size={18} aria-hidden="true" />
                </button>
                <details className="inbox-menu">
                  <summary className="inbox-icon-button" aria-label="Más acciones">
                    <Ellipsis size={18} aria-hidden="true" />
                  </summary>
                  <div className="inbox-menu-panel">
                    <button
                      type="button"
                      onClick={(event) => {
                        event.currentTarget.closest('details')?.removeAttribute('open');
                        setContextoAbierto(true);
                      }}
                    >
                      Panel del contacto (aquí)
                    </button>
                    <button
                      type="button"
                      onClick={(event) => {
                        event.currentTarget.closest('details')?.removeAttribute('open');
                        void posponer(1);
                      }}
                    >
                      Posponer 1 hora
                    </button>
                    <button
                      type="button"
                      onClick={(event) => {
                        event.currentTarget.closest('details')?.removeAttribute('open');
                        void posponer(24);
                      }}
                    >
                      Posponer hasta mañana
                    </button>
                    <button
                      type="button"
                      onClick={(event) => {
                        event.currentTarget.closest('details')?.removeAttribute('open');
                        void posponer(72);
                      }}
                    >
                      Posponer 3 días
                    </button>
                    {detalle.conversacion.pospuestoHasta && (
                      <button
                        type="button"
                        onClick={(event) => {
                          event.currentTarget.closest('details')?.removeAttribute('open');
                          void posponer(null);
                        }}
                      >
                        Quitar posposición
                      </button>
                    )}
                    <button
                      type="button"
                      onClick={(event) => {
                        event.currentTarget.closest('details')?.removeAttribute('open');
                        void cambiarEstado(
                          detalle.conversacion.estado === 'cerrada' ? 'abierta' : 'cerrada',
                        );
                      }}
                    >
                      {detalle.conversacion.estado === 'cerrada'
                        ? 'Reabrir conversación'
                        : 'Cerrar conversación'}
                    </button>
                    {detalle.conversacion.estado !== 'pendiente' && (
                      <button
                        type="button"
                        onClick={(event) => {
                          event.currentTarget.closest('details')?.removeAttribute('open');
                          void cambiarEstado('pendiente');
                        }}
                      >
                        Marcar como pendiente
                      </button>
                    )}
                    <button
                      type="button"
                      disabled={accion === 'exportar'}
                      onClick={(event) => {
                        event.currentTarget.closest('details')?.removeAttribute('open');
                        void exportarConversacion();
                      }}
                    >
                      <Download size={14} aria-hidden="true" />
                      {accion === 'exportar' ? 'Exportando…' : 'Exportar conversación'}
                    </button>
                  </div>
                </details>
              </div>
            </header>

            {detalle.conversacion.pausado && (
              <div className="inbox-banner">
                <Clock size={16} aria-hidden="true" />
                <span>
                  La IA no responde aquí
                  {detalle.conversacion.pausadoMotivo
                    ? `: ${detalle.conversacion.pausadoMotivo}`
                    : '.'}
                </span>
                <button type="button" onClick={() => void alternarPausa()}>
                  Reanudar
                </button>
              </div>
            )}
            {detalle.conversacion.pospuestoHasta && (
              <div className="inbox-banner is-soft">
                <Clock size={16} aria-hidden="true" />
                <span>
                  Pospuesta hasta {fechaHora(detalle.conversacion.pospuestoHasta)}
                </span>
                <button type="button" onClick={() => void posponer(null)}>
                  Quitar
                </button>
              </div>
            )}

            <div
              className="inbox-messages"
              ref={scroller}
              onScroll={(event) => {
                const el = event.currentTarget;
                pegado.current = el.scrollHeight - el.scrollTop - el.clientHeight < 120;
              }}
            >
              {detalle.hayMas && (
                <button
                  type="button"
                  className="inbox-more is-center"
                  onClick={() => void cargarAnteriores()}
                  disabled={accion === 'anteriores'}
                >
                  {accion === 'anteriores' ? 'Cargando…' : 'Ver mensajes anteriores'}
                </button>
              )}
              {!detalle.mensajes.length && (
                <div className="inbox-empty-messages">
                  <MessageSquareText size={24} aria-hidden="true" />
                  <p>Todavía no hay mensajes en esta conversación.</p>
                </div>
              )}
              {detalle.mensajes.map((mensaje, indice) => {
                const previo = detalle.mensajes[indice - 1];
                const nuevoDia =
                  !previo ||
                  new Date(previo.momento).toDateString() !==
                    new Date(mensaje.momento).toDateString();
                const urlMedia = mensaje.media
                  ? `/api/media/${encodeURIComponent(mensaje.chatJid)}/${encodeURIComponent(
                      mensaje.msgId,
                    )}`
                  : '';
                return (
                  <div
                    key={mensaje.id}
                    className={`inbox-msg-row ${mensaje.desdeMi ? 'is-out-row' : 'is-in-row'}`}
                  >
                    {nuevoDia && <div className="inbox-day">{dia(mensaje.momento)}</div>}
                    <article
                      className={`inbox-message ${mensaje.desdeMi ? 'is-out' : 'is-in'} ${
                        mensaje.error ? 'is-failed' : ''
                      }`}
                    >
                      {!mensaje.desdeMi && (
                        <span className="inbox-avatar is-tiny" aria-hidden="true">
                          {iniciales(
                    nombreBonito(detalle.conversacion.nombre, detalle.conversacion.numero),
                    detalle.conversacion.numero,
                  )}
                        </span>
                      )}
                      <div className="inbox-bubble">
                        {mensaje.citaMsgId && (
                          <span className="inbox-quoted">Respondiendo a un mensaje anterior</span>
                        )}
                        {mensaje.media && esImagen(mensaje.media) && (
                          <a
                            className="inbox-media-image"
                            href={urlMedia}
                            target="_blank"
                            rel="noreferrer"
                          >
                            {adjuntosFallidos[mensaje.msgId] ? (
                              <span className="inbox-media-fallido">
                                <ImageOff size={18} aria-hidden="true" />
                                <span>
                                  <strong>
                                    {mensaje.media.nombre || 'Imagen adjunta'}
                                  </strong>
                                  <small>{adjuntosFallidos[mensaje.msgId]}</small>
                                </span>
                              </span>
                            ) : (
                              <img
                                src={urlMedia}
                                alt={mensaje.media.nombre || 'Imagen adjunta'}
                                onError={() =>
                                  setAdjuntosFallidos((valor) => ({
                                    ...valor,
                                    [mensaje.msgId]:
                                      'No se pudo descargar. Se necesita WhatsApp vinculado.',
                                  }))
                                }
                              />
                            )}
                          </a>
                        )}
                        {mensaje.media && esAudio(mensaje.media) && (
                          <audio className="inbox-media-audio" controls src={urlMedia}>
                            Tu navegador no puede reproducir este audio.
                          </audio>
                        )}
                        {mensaje.media &&
                          !esImagen(mensaje.media) &&
                          !esAudio(mensaje.media) && (
                            <a
                              className="inbox-media-file"
                              href={urlMedia}
                              target="_blank"
                              rel="noreferrer"
                            >
                              <Paperclip size={16} aria-hidden="true" />
                              <span>
                                {mensaje.media.nombre || mensaje.media.tipo || 'Archivo'}
                                {mensaje.media.tamano ? ` · ${tamano(mensaje.media.tamano)}` : ''}
                              </span>
                            </a>
                          )}
                        {(mensaje.texto || mensaje.caption) && (
                          <p>{mensaje.texto || mensaje.caption}</p>
                        )}
                        {!modoNota && (mensaje.texto || mensaje.caption) && (
                          <button
                            type="button"
                            className="inbox-bubble-reenviar"
                            aria-label="Reenviar este mensaje"
                            onClick={() => {
                              setReenviarDe(mensaje.id);
                              setReenviarDestino('');
                              setReenviarError('');
                            }}
                          >
                            <CornerUpLeft size={12} aria-hidden="true" /> Reenviar
                          </button>
                        )}
                        <span className="inbox-bubble-meta">
                          {mensaje.reenviado && <span>Reenviado</span>}
                          <time dateTime={mensaje.momento}>{hora(mensaje.momento)}</time>
                          {mensaje.desdeMi &&
                            (mensaje.estado === 'leido' || mensaje.estado === 'entregado' ? (
                              <CircleCheck size={13} aria-label="Entregado" />
                            ) : (
                              <Check size={13} aria-label="Enviado" />
                            ))}
                          {mensaje.error && <span className="inbox-failed">{mensaje.error}</span>}
                        </span>
                      </div>
                    </article>
                  </div>
                );
              })}
            </div>

            {avisoBueno && (
              <div className="inbox-composer-notice">
                <Notice kind="success" onDismiss={() => setAvisoBueno('')}>
                  {avisoBueno}
                </Notice>
              </div>
            )}

            {aviso && (
              <div className="inbox-composer-notice">
                <Notice kind="error" onDismiss={() => setAviso('')}>
                  {aviso}
                </Notice>
              </div>
            )}

            {detalle.ventana?.aplica && !detalle.ventana.abierta && (
              <div className="inbox-composer-notice">
                <Notice kind="info">
                  {detalle.ventana.motivo}. WhatsApp solo deja escribir texto libre dentro de las
                  24 horas: usa una plantilla aprobada.
                </Notice>
              </div>
            )}

            {!detalle.puedeResponder ? (
              <div className="inbox-composer is-blocked">
                <Notice kind="error">
                  No puedes escribirle: {detalle.motivoDelVeto || 'el contacto no acepta mensajes.'}
                </Notice>
              </div>
            ) : (
              <footer className="inbox-composer">
                <textarea
                  ref={composer}
                  rows={1}
                  value={texto}
                  aria-label={`Escribir a ${detalle.conversacion.nombre}`}
                      onChange={(event) => setTexto(event.target.value)}
                  placeholder={
                modoNota
                  ? 'Escribe una nota interna…'
                  : `Escribe a ${detalle.conversacion.nombre || 'este contacto'}…`
              }
              onKeyDown={(event) => {
                if (
                  event.key === 'Enter' &&
                  !event.shiftKey &&
                  !event.nativeEvent.isComposing
                ) {
                  event.preventDefault();
                  if (modoNota) void guardarNota();
                  else void enviar();
                }
              }}
                />
                {adjunto && (
                  <div className="inbox-adjunto">
                    {adjunto.type.startsWith('audio/') ? (
                      <Mic size={15} aria-hidden="true" />
                    ) : (
                      <Paperclip size={15} aria-hidden="true" />
                    )}
                    <span>
                      <strong title={adjunto.name}>
                        {adjunto.type.startsWith('audio/') ? 'Nota de voz' : adjunto.name}
                      </strong>
                      <small>
                        {tamano(adjunto.size)}
                        {adjunto.type.startsWith('audio/')
                          ? texto.trim()
                            ? ' · el texto irá aparte'
                            : ' · audio OGG'
                          : texto.trim()
                            ? ' · el texto será el pie'
                            : ''}
                      </small>
                    </span>
                    <button
                      type="button"
                      aria-label={`Quitar ${adjunto.name}`}
                      onClick={() => setAdjunto(null)}
                    >
                      <X size={14} aria-hidden="true" />
                    </button>
                  </div>
                )}
                <div className="inbox-composer-foot">
                  <div className="inbox-composer-tools">
                    <input
                      ref={archivoInput}
                      type="file"
                      hidden
                      accept="image/*,audio/*,.pdf,.doc,.docx,.xls,.xlsx,.csv,.txt,.zip"
                      onChange={elegirArchivo}
                    />
                    {grabando ? (
                      <span className="inbox-recording" role="status" aria-live="polite">
                        <span className="inbox-recording-dot" aria-hidden="true" />
                        <span className="inbox-recording-time">
                          <span className="inbox-recording-label">Grabando </span>
                          {tiempoAudio(segundosAudio)}
                        </span>
                        <button
                          type="button"
                          className="inbox-attach inbox-recording-stop"
                          aria-label="Detener grabación"
                          onClick={detenerGrabacion}
                        >
                          <Square size={12} aria-hidden="true" />
                          <span>Detener</span>
                        </button>
                        <button
                          type="button"
                          className="inbox-attach"
                          aria-label="Cancelar grabación"
                          onClick={cancelarGrabacion}
                        >
                          <X size={14} aria-hidden="true" />
                          <span>Cancelar</span>
                        </button>
                      </span>
                    ) : (
                      <>
                        <button
                          type="button"
                          className="inbox-attach"
                          aria-label="Adjuntar imagen o documento"
                          onClick={() => archivoInput.current?.click()}
                          disabled={enviando || preparandoAudio}
                        >
                          <Paperclip size={15} aria-hidden="true" />
                          <span>Adjuntar</span>
                        </button>
                        <div className="inbox-emoji" ref={emojiCaja}>
                          <button
                            type="button"
                            className="inbox-attach"
                            aria-label="Insertar un emoji"
                            aria-haspopup="dialog"
                            aria-expanded={emojiAbierto}
                            onClick={() => setEmojiAbierto((abierto) => !abierto)}
                            disabled={enviando || preparandoAudio}
                          >
                            <Smile size={15} aria-hidden="true" />
                            <span>Emoji</span>
                          </button>
                          {emojiAbierto && (
                            <div
                              className="inbox-emoji-panel"
                              role="dialog"
                              aria-label="Elegir un emoji"
                              ref={emojiPanel}
                            >
                              {EMOJIS_RAPIDOS.map((emoji) => (
                                <button
                                  key={emoji}
                                  type="button"
                                  aria-label={`Insertar ${emoji}`}
                                  onClick={() => insertarEmoji(emoji)}
                                >
                                  {emoji}
                                </button>
                              ))}
                            </div>
                          )}
                        </div>
                        <button
                          type="button"
                          className="inbox-attach"
                          aria-label="Grabar nota de voz"
                          onClick={() => void grabarAudio()}
                          disabled={enviando || preparandoAudio}
                        >
                          <Mic size={15} aria-hidden="true" />
                          <span>{preparandoAudio ? 'Preparando…' : 'Grabar'}</span>
                        </button>
                        <button
                          type="button"
                          className="inbox-attach"
                          aria-label="Insertar una respuesta rápida"
                          onClick={() => setPlantillasAbierto(true)}
                          disabled={enviando || preparandoAudio}
                        >
                          <FileText size={15} aria-hidden="true" />
                          <span>Plantillas</span>
                        </button>
                        <button
                          type="button"
                          className="inbox-attach"
                          aria-label="Programar este mensaje"
                          onClick={abrirProgramar}
                          disabled={!texto.trim() || Boolean(adjunto) || enviando || preparandoAudio}
                        >
                          <Clock size={15} aria-hidden="true" />
                          <span>Programar</span>
                        </button>
                        <button
                          type="button"
                          className="inbox-attach"
                          aria-label="Pedir una sugerencia al agente"
                          onClick={() => void pedirSugerencia()}
                          disabled={sugiriendo || enviando || preparandoAudio}
                        >
                          <Sparkles size={15} aria-hidden="true" />
                          <span>{sugiriendo ? 'Pensando…' : 'Sugerir'}</span>
                        </button>
                        <button
                          type="button"
                          className="inbox-attach"
                          aria-label="Enviar una plantilla de WhatsApp"
                          onClick={() => void abrirPlantillasWA()}
                          disabled={enviando || preparandoAudio}
                        >
                          <Send size={15} aria-hidden="true" />
                          <span>Plantilla</span>
                        </button>
                        <span className="inbox-composer-hint">
                          {modoNota ? 'Enter guarda la nota' : 'Enter envía · Shift + Enter salta de línea'}
                        </span>
                      </>
                    )}
                  </div>
                  <Button
                    type="button"
                    size="sm"
                    variant={modoNota ? 'outline' : 'ghost'}
                    aria-pressed={modoNota}
                    onClick={() => setModoNota((valor) => !valor)}
                    disabled={enviando || grabando || preparandoAudio}
                  >
                    <FileText size={15} aria-hidden="true" />
                    Nota
                  </Button>
                  <Button
                    type="button"
                    size="sm"
                    onClick={() => void (modoNota ? guardarNota() : enviar())}
                    disabled={
                      (modoNota ? !texto.trim() : !texto.trim() && !adjunto) ||
                      enviando ||
                      grabando ||
                      preparandoAudio
                    }
                  >
                    <Send size={15} aria-hidden="true" />
                    {enviando
                      ? modoNota
                        ? 'Guardando…'
                        : 'Enviando…'
                      : modoNota
                        ? 'Guardar nota'
                        : adjunto
                          ? adjunto.type.startsWith('audio/')
                            ? 'Enviar audio'
                            : 'Enviar archivo'
                          : 'Enviar'}
                  </Button>
                </div>
              </footer>
            )}
          </>
        ) : null}
      </section>

      {contextoAbierto && (
        <button
          type="button"
          className="inbox-context-backdrop"
          aria-label="Cerrar ficha del contacto"
          onClick={() => setContextoAbierto(false)}
        />
      )}
      <aside
        className={`inbox-context ${contextoAbierto ? 'is-open' : ''}`}
        aria-label="Ficha del contacto"
      >
        {detalle ? (
          <>
            <header className="inbox-context-head">
              <h2>Contacto</h2>
              <button
                type="button"
                className="inbox-icon-button inbox-context-close"
                aria-label="Cerrar ficha"
                onClick={() => setContextoAbierto(false)}
              >
                <X size={16} aria-hidden="true" />
              </button>
            </header>

            <div className="inbox-contact-card">
              <span className="inbox-avatar is-large" aria-hidden="true">
                {iniciales(detalle.contacto.nombre, detalle.contacto.numero)}
              </span>
              <h3>{detalle.contacto.nombre}</h3>
              <p>{numeroVisible({ numero: detalle.contacto.numero, jid: detalle.contacto.jid })}</p>
              {detalle.contacto.alias && <span>Alias: {detalle.contacto.alias}</span>}
              {detalle.contacto.bloqueado && <span className="inbox-warning">Contacto bloqueado</span>}
              {detalle.contacto.recusa && <span>No acepta marketing</span>}
            </div>

            <div className="inbox-context-actions">
              <Button variant="outline" size="sm" onClick={() => void alternarFijada()}>
                <Flag size={14} aria-hidden="true" />
                {detalle.conversacion.fijada ? 'Desfijar' : 'Fijar'}
              </Button>
              <Button
                variant="outline"
                size="sm"
                aria-label={
                  detalle.conversacion.pausado
                    ? 'Devolver la conversación a la IA'
                    : 'Tomar la conversación: la IA deja de contestar'
                }
                onClick={() => void alternarPausa()}
              >
                <Clock size={14} aria-hidden="true" />
                {detalle.conversacion.pausado ? 'Soltar a la IA' : 'Tomar'}
              </Button>
              <Button
                variant="outline"
                size="sm"
                onClick={() => {
                  marcarVolverAlChat(detalle.contacto.jid);
                  navigate(`/contactos/${encodeURIComponent(detalle.contacto.jid)}`);
                }}
              >
                <Users size={14} aria-hidden="true" />
                Ficha
              </Button>
            </div>

            <section className="inbox-context-section">
              <h3>Etiquetas</h3>
              <div className="inbox-tag-list">
                {detalle.conversacion.etiquetas.map((tag) => (
                  <span className="inbox-tag" key={tag}>
                    {tag}
                    <button
                      type="button"
                      aria-label={`Quitar etiqueta ${tag}`}
                      disabled={accion === 'etiquetas'}
                      onClick={() =>
                        void guardarEtiquetas(
                          detalle.conversacion.etiquetas.filter((item) => item !== tag),
                        )
                      }
                    >
                      <X size={11} aria-hidden="true" />
                    </button>
                  </span>
                ))}
                {!detalle.conversacion.etiquetas.length && (
                  <span className="inbox-context-muted">Sin etiquetas</span>
                )}
              </div>
              <div className="inbox-tag-form">
                <Input
                  aria-label="Nueva etiqueta"
                  placeholder="Añadir etiqueta"
                  maxLength={24}
                  value={nuevaEtiqueta}
                  onChange={(event) => setNuevaEtiqueta(event.target.value)}
                  onKeyDown={(event) => {
                    if (event.key === 'Enter') {
                      event.preventDefault();
                      void agregarEtiqueta();
                    }
                  }}
                />
                <Button
                  type="button"
                  variant="outline"
                  size="icon"
                  aria-label="Añadir etiqueta"
                  disabled={!nuevaEtiqueta.trim() || accion === 'etiquetas'}
                  onClick={() => void agregarEtiqueta()}
                >
                  <Plus size={15} aria-hidden="true" />
                </Button>
              </div>
            </section>

            <section className="inbox-context-section">
              <h3>Negocios</h3>
              {detalle.negocios.length ? (
                <ul className="inbox-deals">
                  {detalle.negocios.map((negocio) => (
                    <li key={negocio.id}>
                      <button
                        type="button"
                        onClick={() => abrir(`/negocios/${negocio.id}`)}
                      >
                        <strong>{negocio.titulo}</strong>
                        <span>{dinero(negocio.valorCentavos, negocio.moneda)}</span>
                        <small>{negocio.estado}</small>
                      </button>
                    </li>
                  ))}
                </ul>
              ) : (
                <p className="inbox-context-muted">Aún no hay un negocio abierto.</p>
              )}
              {negocioAbierto ? (
                <form
                  className="inbox-negocio-form"
                  onSubmit={(evento) => {
                    evento.preventDefault();
                    void abrirNegocio();
                  }}
                >
                  <input
                    className="input"
                    placeholder="¿Qué se está vendiendo?"
                    value={negocioTitulo}
                    onChange={(evento) => setNegocioTitulo(evento.target.value)}
                    aria-label="Título del negocio"
                  />
                  <input
                    className="input"
                    placeholder="Monto (opcional)"
                    inputMode="decimal"
                    value={negocioValor}
                    onChange={(evento) => setNegocioValor(evento.target.value)}
                    aria-label="Monto del negocio"
                  />
                  <div className="inbox-negocio-acciones">
                    <Button type="submit" size="sm" disabled={accion === 'negocio'}>
                      {accion === 'negocio' ? 'Abriendo…' : 'Abrir negocio'}
                    </Button>
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      onClick={() => setNegocioAbierto(false)}
                    >
                      Cancelar
                    </Button>
                  </div>
                </form>
              ) : (
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() => setNegocioAbierto(true)}
                >
                  <Plus size={15} aria-hidden="true" />
                  Abrir negocio
                </Button>
              )}
            </section>

            {agentes.length > 0 && (
              <section className="inbox-context-section">
                <h3>Agente</h3>
                <label className="inbox-agente">
                  <span className="sr-only">Agente que atiende esta conversación</span>
                  <select
                    className="input"
                    value={detalle.conversacion.agenteId ?? 0}
                    disabled={accion === 'agente'}
                    onChange={(evento) => void cambiarAgente(Number(evento.target.value))}
                  >
                    <option value={0}>Agente por defecto</option>
                    {agentes.map((agente) => (
                      <option key={agente.id} value={agente.id}>
                        {agente.nombre}
                      </option>
                    ))}
                  </select>
                </label>
                {detalle.conversacion.agenteNombre && (
                  <p className="inbox-context-muted">
                    Ahora mismo contesta {detalle.conversacion.agenteNombre}.
                  </p>
                )}
              </section>
            )}

            <section className="inbox-context-section">
              <h3>Actividad reciente</h3>
              {detalle.mensajes.length ? (
                <ul className="inbox-actividad">
                  {detalle.mensajes.slice(-5).map((mensaje) => (
                    <li key={mensaje.id}>
                      <span className={mensaje.desdeMi ? 'es-mio' : 'es-otro'}>
                        {mensaje.desdeMi ? 'Tú' : (detalle.contacto.nombre || 'Ellos')}
                      </span>
                      <p>
                        {mensaje.texto ||
                          (mensaje.tipo === 'audio' ? 'Nota de voz' : `Mensaje de ${mensaje.tipo}`)}
                      </p>
                      <time dateTime={mensaje.momento}>{fechaHora(mensaje.momento)}</time>
                    </li>
                  ))}
                </ul>
              ) : (
                <p className="inbox-context-muted">Todavía no hay mensajes.</p>
              )}
            </section>

            <section className="inbox-context-section">
              <h3>Tareas</h3>
              <form
                className="inbox-task-form"
                onSubmit={(event) => {
                  event.preventDefault();
                  void crearTareaContacto();
                }}
              >
                <Input
                  aria-label="Nueva tarea del contacto"
                  placeholder="Qué hay que hacer"
                  maxLength={200}
                  value={tareaTitulo}
                  onChange={(event) => setTareaTitulo(event.target.value)}
                />
                <div className="inbox-task-form-row">
                  <Input
                    type="date"
                    aria-label="Para cuándo es la tarea"
                    value={tareaVence}
                    onChange={(event) => setTareaVence(event.target.value)}
                  />
                  <Button
                    type="submit"
                    size="icon"
                    variant="outline"
                    aria-label="Añadir tarea"
                    disabled={!tareaTitulo.trim() || guardandoTarea}
                  >
                    <Plus size={15} aria-hidden="true" />
                  </Button>
                </div>
              </form>
              {tareaError && <p className="inbox-task-error">{tareaError}</p>}
              {tareasCargando ? (
                <p className="inbox-context-muted">Cargando tareas…</p>
              ) : tareasContacto.length ? (
                <ul className="inbox-tasks">
                  {tareasContacto.map((item) => (
                    <li key={item.id}>
                      <button
                        type="button"
                        className="inbox-task-done"
                        aria-label={`Terminar la tarea ${item.titulo}`}
                        disabled={terminandoTarea !== null}
                        onClick={() => void terminarTareaContacto(item.id)}
                      >
                        <CircleCheck size={14} aria-hidden="true" />
                      </button>
                      <div>
                        <strong>{item.titulo}</strong>
                        {item.vence && <span>Vence {fechaHora(item.vence)}</span>}
                      </div>
                    </li>
                  ))}
                </ul>
              ) : (
                <p className="inbox-context-muted">Sin tareas abiertas.</p>
              )}
            </section>

            <section className="inbox-context-section">
              <h3>Notas internas</h3>
              <div className="inbox-note-form">
                <textarea
                  rows={2}
                  aria-label="Nueva nota interna"
                  placeholder="Lo que Rous debe recordar de esta conversación…"
                  value={nota}
                  onChange={(event) => setNota(event.target.value)}
                />
                <Button
                  type="button"
                  size="sm"
                  disabled={!nota.trim() || accion === 'nota'}
                  onClick={() => void agregarNota()}
                >
                  Guardar nota
                </Button>
              </div>
              {detalle.notas.length ? (
                <ul className="inbox-notes">
                  {detalle.notas.map((item) => (
                    <li key={item.id}>
                      <p>{item.texto}</p>
                      <span>
                        {item.autor} · {fechaHora(item.creado)}
                      </span>
                      <button
                        type="button"
                        aria-label={`Borrar nota: ${item.texto.slice(0, 40)}`}
                        disabled={accion === `nota-${item.id}`}
                        onClick={() => void borrarNota(item.id)}
                      >
                        <X size={12} aria-hidden="true" />
                      </button>
                    </li>
                  ))}
                </ul>
              ) : (
                <p className="inbox-context-muted">Sin notas todavía.</p>
              )}
            </section>
          </>
        ) : (
          <div className="inbox-context-empty">
            <UserRound size={24} aria-hidden="true" />
            <p>La ficha del contacto aparece al abrir una conversación.</p>
          </div>
        )}
      </aside>

      <Dialog
        open={plantillasAbierto}
        onOpenChange={(abierto) => {
          if (!abierto && !guardandoPlantilla) setPlantillasAbierto(false);
        }}
      >
        <DialogContent className="inbox-plantillas" aria-describedby={undefined}>
          <DialogTitle>Respuestas rápidas</DialogTitle>
          <p className="inbox-programar-hint">
            Inserta una respuesta en el mensaje. Puedes escribir <code>{'{{nombre}}'}</code> y se
            cambiará por el nombre del contacto.
          </p>
          {plantillasError && (
            <Notice kind="error" onDismiss={() => setPlantillasError('')}>
              {plantillasError}
            </Notice>
          )}
          {plantillasCargando && !plantillas.length ? (
            <p className="inbox-plantillas-vacio">Cargando plantillas…</p>
          ) : !plantillas.length ? (
            <p className="inbox-plantillas-vacio">
              Todavía no hay respuestas guardadas. Crea la primera abajo.
            </p>
          ) : (
            <ul className="inbox-plantillas-lista">
              {plantillas.map((plantilla) => (
                <li key={plantilla.id}>
                  <button
                    type="button"
                    className="inbox-plantilla-usar"
                    onClick={() => insertarPlantilla(plantilla)}
                  >
                    <strong>{plantilla.titulo}</strong>
                    <span>{plantilla.texto}</span>
                  </button>
                  <button
                    type="button"
                    className="inbox-plantilla-borrar"
                    aria-label={`Borrar la plantilla ${plantilla.titulo}`}
                    disabled={borrandoPlantilla !== null}
                    onClick={() => void borrarPlantilla(plantilla.id)}
                  >
                    <Trash2 size={14} aria-hidden="true" />
                  </button>
                </li>
              ))}
            </ul>
          )}
          <form
            className="inbox-plantillas-form"
            onSubmit={(event) => {
              event.preventDefault();
              void guardarPlantilla();
            }}
          >
            <Field label="Título">
              <Input
                value={plantillaTitulo}
                maxLength={80}
                placeholder="Ej. Saludo inicial"
                onChange={(event) => setPlantillaTitulo(event.target.value)}
                required
              />
            </Field>
            <Field label="Texto">
              <textarea
                className="inbox-plantilla-texto"
                rows={3}
                maxLength={2000}
                value={plantillaTexto}
                placeholder="Hola {{nombre}}, ¿en qué te ayudo?"
                onChange={(event) => setPlantillaTexto(event.target.value)}
                required
              />
            </Field>
            <div className="inbox-programar-actions">
              <Button type="submit" disabled={guardandoPlantilla}>
                {guardandoPlantilla ? 'Guardando…' : 'Guardar plantilla'}
              </Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>

      <Dialog        open={programarAbierto}
        onOpenChange={(abierto) => {
          if (!abierto && !programando) setProgramarAbierto(false);
        }}
      >
        <DialogContent className="inbox-programar" aria-describedby={undefined}>
          <DialogTitle>Programar mensaje</DialogTitle>
          <p className="inbox-programar-hint">
            Se enviará solo, aunque cierres Rous. Puedes verlo o cancelarlo en Agenda.
          </p>
          <form
            onSubmit={(event) => {
              event.preventDefault();
              void programarMensaje();
            }}
          >
            <Field
              label="Cuándo"
              hint={`Hora de tu equipo: ${Intl.DateTimeFormat().resolvedOptions().timeZone || 'America/Lima'}`}
            >
              <Input
                type="datetime-local"
                value={programarCuando}
                min={fechaParaInput(new Date(Date.now() + 60_000))}
                onChange={(event) => setProgramarCuando(event.target.value)}
                required
              />
            </Field>
            <div className="inbox-programar-mensaje">
              <span>Se enviará</span>
              <p>{texto.trim()}</p>
            </div>
            {programarError && <Notice kind="error">{programarError}</Notice>}
            <div className="inbox-programar-actions">
              <Button
                type="button"
                variant="ghost"
                onClick={() => setProgramarAbierto(false)}
                disabled={programando}
              >
                Cancelar
              </Button>
              <Button type="submit" disabled={programando || !programarCuando}>
                {programando ? 'Programando…' : 'Programar'}
              </Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>

      <Dialog
        open={reenviarDe !== null}
        onOpenChange={(abierto) => {
          if (!abierto && !reenviando) setReenviarDe(null);
        }}
      >
        <DialogContent className="inbox-programar" aria-describedby={undefined}>
          <DialogTitle>Reenviar mensaje</DialogTitle>
          <p className="inbox-programar-hint">
            Elige a qué conversación va. Solo se reenvían mensajes de texto.
          </p>
          {reenviarError && (
            <Notice kind="error" onDismiss={() => setReenviarError('')}>
              {reenviarError}
            </Notice>
          )}
          <label className="inbox-campo">
            <span>Conversación</span>
            <input
              className="input"
              list="inbox-destinos"
              value={reenviarDestino}
              placeholder="Nombre o número"
              onChange={(evento) => setReenviarDestino(evento.target.value)}
            />
            <datalist id="inbox-destinos">
              {(pagina?.conversaciones ?? [])
                .filter((fila) => fila.jid !== jid)
                .map((fila) => (
                  <option key={fila.jid} value={fila.jid}>
                    {nombreBonito(fila.nombre, fila.numero)}
                  </option>
                ))}
            </datalist>
          </label>
          <div className="inbox-programar-actions">
            <Button
              type="button"
              size="sm"
              onClick={() => void reenviar()}
              disabled={reenviando || !reenviarDestino.trim()}
            >
              <CornerUpLeft size={15} aria-hidden="true" />
              {reenviando ? 'Reenviando…' : 'Reenviar'}
            </Button>
          </div>
        </DialogContent>
      </Dialog>

      <Dialog
        open={plantillaWA}
        onOpenChange={(abierto) => {
          if (!abierto && !enviandoWA) setPlantillaWA(false);
        }}
      >
        <DialogContent className="inbox-plantillas" aria-describedby={undefined}>
          <DialogTitle>Plantilla de WhatsApp</DialogTitle>
          <p className="inbox-programar-hint">
            Fuera de las 24 horas, WhatsApp solo acepta plantillas aprobadas. Las que ves aquí son
            las que creaste en Clientes › Plantillas.
          </p>
          {errorWA && (
            <Notice kind="error" onDismiss={() => setErrorWA('')}>
              {errorWA}
            </Notice>
          )}
          {plantillasWA.length === 0 ? (
            <p className="inbox-plantillas-vacio">
              No hay plantillas cargadas. Créalas en Clientes › Plantillas y vuelve aquí.
            </p>
          ) : (
            <>
              <label className="inbox-campo">
                <span>Plantilla</span>
                <select
                  className="input"
                  value={plantillaElegida ?? ''}
                  onChange={(evento) => {
                    const id = Number(evento.target.value) || null;
                    setPlantillaElegida(id);
                    const plantilla = plantillasWA.find((p) => p.id === id);
                    setVariablesWA(new Array(plantilla?.variables ?? 0).fill(''));
                    setSugerenciaLista(false);
                    if (id) void sugerirVariables(id);
                  }}
                >
                  <option value="">Elige una plantilla</option>
                  {plantillasWA
                    .filter((p) => p.estado !== 'rechazada')
                    .map((p) => (
                      <option key={p.id} value={p.id}>
                        {p.nombre} ({p.idioma})
                        {p.estado === 'borrador' ? ' · sin aprobar' : ''}
                      </option>
                    ))}
                </select>
              </label>
              {sugiriendoHuecos && (
                <p className="inbox-plantilla-sugerencia">
                  Rous ✨ está leyendo la conversación para rellenar los huecos…
                </p>
              )}
              {!sugiriendoHuecos && sugerenciaLista && (
                <p className="inbox-plantilla-sugerencia">
                  Relleno con lo que leyó del chat. Revísalo antes de enviar.
                </p>
              )}
              {variablesWA.map((valor, indice) => (
                <label className="inbox-campo" key={indice}>
                  <span className="inbox-variable">
                    Hueco <span className="hueco">{indice + 1}</span>
                  </span>
                  <input
                    className="input"
                    value={valor}
                    onChange={(evento) => {
                      const copia = [...variablesWA];
                      copia[indice] = evento.target.value;
                      setVariablesWA(copia);
                    }}
                  />
                </label>
              ))}
              <div className="inbox-programar-actions">
                {plantillaElegida && (
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => void sugerirVariables(plantillaElegida)}
                    disabled={sugiriendoHuecos || enviandoWA}
                  >
                    Que Rous ✨ los rellene
                  </Button>
                )}
                <Button
                  type="button"
                  size="sm"
                  onClick={() => void enviarPlantillaWA()}
                  disabled={
                    enviandoWA ||
                    !plantillaElegida ||
                    variablesWA.some((valor) => !valor.trim())
                  }
                >
                  <Send size={15} aria-hidden="true" />
                  {enviandoWA ? 'Enviando…' : 'Enviar plantilla'}
                </Button>
              </div>
            </>
          )}
        </DialogContent>
      </Dialog>
    </div>
  );
}
