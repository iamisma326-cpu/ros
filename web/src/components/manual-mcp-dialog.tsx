import { useEffect, useRef, useState, type FormEvent } from "react";
import { Link2 } from "./icons";
import { api, errorMessage } from "../lib/api";
import {
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
  Field,
  Input,
  Notice,
} from "./ui";

export function ManualMcpDialog({
  onClose,
  onCreated,
  returnFocus,
}: {
  onClose(): void;
  onCreated(): void;
  returnFocus(): HTMLElement | null;
}) {
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  // un servidor propio no puede autenticarse por oauth: harían falta
  // credenciales del proveedor y no hay registro dinámico de clientes
  const [auth, setAuth] = useState("bearer");
  const request = useRef<AbortController | null>(null);
  const continuing = useRef(false);
  useEffect(() => () => request.current?.abort(), []);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (request.current) return;
    const values = new FormData(event.currentTarget);
    const controller = new AbortController();
    request.current = controller;
    setSaving(true);
    setError("");
    try {
      const result = await api<{ id: string }>("/api/apps/mcp", {
        method: "POST",
        body: JSON.stringify(Object.fromEntries(values)),
        signal: controller.signal,
      });
      if (controller.signal.aborted) return;
      continuing.current = true;
      // el servidor devuelve la conexión ya comprobada: no queda nada por
      // descubrir, así que no se abre el diálogo de emparejamiento
      void result;
      onCreated();
    } catch (cause) {
      if (!controller.signal.aborted) setError(errorMessage(cause));
    } finally {
      if (request.current === controller) request.current = null;
      if (!controller.signal.aborted) setSaving(false);
    }
  }

  return (
    <Dialog open onOpenChange={(open) => !open && !saving && onClose()}>
      <DialogContent
        className="app-discovery-dialog"
        aria-busy={saving}
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          if (!continuing.current)
            returnFocus()?.focus({ preventScroll: true });
        }}
      >
        <div className="app-discovery-heading">
          <span className="app-discovery-logo">
            <Link2 size={24} aria-hidden="true" />
          </span>
          <div>
            <DialogTitle>Conectar un servidor MCP</DialogTitle>
            <DialogDescription>
              Añade un servidor para usar sus herramientas en Rous ✨.
            </DialogDescription>
          </div>
        </div>
        <form onSubmit={(event) => void submit(event)} autoComplete="off">
          {/* el token se comprueba contra el servidor antes de guardar nada:
              el botón dice qué está pasando mientras tanto */}
          <Field label="Nombre">
            <Input
              name="name"
              placeholder="Mi espacio de trabajo"
              required
              minLength={2}
              maxLength={80}
              pattern="[A-Za-z0-9][A-Za-z0-9 .&amp;'_\-]{1,79}"
              disabled={saving}
            />
          </Field>
          <Field label="URL del servidor">
            <Input
              name="endpoint"
              type="url"
              placeholder="https://example.com/mcp"
              pattern="[Hh][Tt][Tt][Pp][Ss]://.*"
              required
              maxLength={2048}
              spellCheck={false}
              disabled={saving}
            />
          </Field>
          <Field label="Autenticación">
            <select
              className="input"
              name="auth"
              value={auth}
              onChange={(event) => setAuth(event.target.value)}
              disabled={saving}
            >
              <option value="bearer">Token de acceso (Bearer)</option>
              <option value="x-api-key">Clave de API (X-Api-Key)</option>
              <option value="ninguna">Sin autenticación</option>
            </select>
          </Field>
          <Field label="Token">
            <Input
              name="token"
              type="password"
              placeholder={
                auth === "ninguna"
                  ? "Este servidor no pide token"
                  : "Pega aquí el token del servidor"
              }
              required={auth !== "ninguna"}
              disabled={saving || auth === "ninguna"}
              maxLength={4096}
              autoComplete="off"
              spellCheck={false}
            />
          </Field>
          {error && <Notice>{error}</Notice>}
          <Button type="submit" disabled={saving}>
            {saving ? "Comprobando el servidor…" : "Conectar"}
          </Button>
        </form>
      </DialogContent>
    </Dialog>
  );
}
