import { useMemo, useState } from 'react';
import Markdown from 'react-markdown';
import { ChevronDown, Search, Sparkles } from '../components/icons';
import { PageTitle } from '../components/page-title';
import { Button, Loading, Notice } from '../components/ui';
import { usePageData } from '../hooks/use-page-data';
import { api } from '../lib/api';

interface SkillSummary {
  name: string;
  description: string;
  category?: string;
  chars: number;
}

interface SkillDetail {
  name: string;
  description: string;
  markdown: string;
}

// las categorías salen del propio nombre del SKILL.md. se muestran con el
// nombre tal cual pero sin guiones, que en una lista se leen mal
function categoriaLegible(categoria: string) {
  return categoria.replaceAll('-', ' ');
}

export function Skills() {
  const lista = usePageData<SkillSummary[]>('/api/skills');
  const [consulta, setConsulta] = useState('');
  const [abierta, setAbierta] = useState<string | null>(null);

  const habilidades = lista.data ?? [];
  const filtradas = useMemo(() => {
    const q = consulta.trim().toLowerCase();
    if (!q) return habilidades;
    return habilidades.filter(
      (h) =>
        h.name.toLowerCase().includes(q) ||
        h.description.toLowerCase().includes(q) ||
        (h.category ?? '').toLowerCase().includes(q),
    );
  }, [habilidades, consulta]);

  const grupos = useMemo(() => {
    const mapa = new Map<string, SkillSummary[]>();
    for (const h of filtradas) {
      const clave = h.category || 'general';
      const actual = mapa.get(clave) ?? [];
      actual.push(h);
      mapa.set(clave, actual);
    }
    return [...mapa.entries()].sort(([a], [b]) => a.localeCompare(b, 'es'));
  }, [filtradas]);

  return (
    <section className="content-page secondary-page skills-page">
      <PageTitle path="/skills" />
      <p className="skills-intro">
        Lo que Ros sabe hacer. Cada guía se carga en la conversación cuando hace falta, así que
        puede explicarte cómo trabaja sin gastar contexto en todo a la vez.
      </p>

      <label className="skills-search">
        <Search size={16} aria-hidden="true" />
        <input
          type="search"
          value={consulta}
          onChange={(event) => setConsulta(event.target.value)}
          placeholder="Buscar una habilidad…"
          aria-label="Buscar habilidades"
        />
      </label>

      {lista.error ? (
        <Notice kind="error">No se pudieron cargar las habilidades.</Notice>
      ) : !lista.data ? (
        <Loading label="Cargando habilidades…" />
      ) : !habilidades.length ? (
        <Notice>Ros todavía no tiene guías instaladas.</Notice>
      ) : !filtradas.length ? (
        <Notice>Ninguna habilidad coincide con «{consulta}».</Notice>
      ) : (
        <div className="skills-groups">
          {grupos.map(([categoria, items]) => (
            <section key={categoria} className="skills-group">
              <h2 className="skills-group-title">{categoriaLegible(categoria)}</h2>
              <ul className="skills-list">
                {items.map((h) => {
                  const abierto = abierta === h.name;
                  return (
                    <li key={h.name} className={abierto ? 'skill open' : 'skill'}>
                      <button
                        type="button"
                        className="skill-row"
                        aria-expanded={abierto}
                        onClick={() => setAbierta(abierto ? null : h.name)}
                      >
                        <span className="skill-mark" aria-hidden="true">
                          <Sparkles size={15} />
                        </span>
                        <span className="skill-texts">
                          <strong>{h.name.replaceAll('-', ' ')}</strong>
                          <span className="skill-description">{h.description}</span>
                        </span>
                        <span className="skill-meta">{Math.round(h.chars / 100) / 10} k</span>
                        <ChevronDown
                          size={16}
                          aria-hidden="true"
                          className={abierto ? 'skill-chevron open' : 'skill-chevron'}
                        />
                      </button>
                      {abierto && <SkillBody nombre={h.name} />}
                    </li>
                  );
                })}
              </ul>
            </section>
          ))}
        </div>
      )}
    </section>
  );
}

function SkillBody({ nombre }: { nombre: string }) {
  const detalle = usePageData<SkillDetail>(`/api/skills/${nombre}`);
  if (detalle.error) {
    return (
      <div className="skill-body">
        <Notice kind="error">No se pudo leer la guía.</Notice>
        <Button variant="outline" size="sm" onClick={() => void detalle.refresh()}>
          Reintentar
        </Button>
      </div>
    );
  }
  if (!detalle.data) {
    return (
      <div className="skill-body">
        <Loading label="Leyendo la guía…" />
      </div>
    );
  }
  return (
    <div className="skill-body">
      <Markdown>{detalle.data.markdown}</Markdown>
    </div>
  );
}

// el router de la app pide el componente por ruta; se exporta también el
// nombre en inglés por consistencia con el resto de páginas del port
export { Skills as SkillsPage };
