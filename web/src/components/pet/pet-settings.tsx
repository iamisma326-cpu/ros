import { useEffect, useId, useState } from 'react';
import { Button, Field, Input, Notice, Switch } from '../ui';
import { Check } from '../icons';
import { errorMessage } from '../../lib/api';
import { PET_CATALOG, type PetOption } from '../../lib/pet/catalog';
import { nextMute } from '../../lib/pet/model';
import { ACHIEVEMENTS, levelInfo } from '../../lib/pet/progress';
import { loadSpritePack } from '../../lib/pet/sprite';
import { updatePet, usePetSave } from '../../lib/pet/store';
import type { PetSave, PetVoice } from '../../lib/pet/types';
import { RousCat } from './rous-cat';

function muteMode(save: PetSave): 'none' | 'hour' | 'tomorrow' {
  if (!save.mutedUntil || save.mutedUntil <= Date.now()) return 'none';
  return save.mutedUntil - Date.now() > 6 * 60 * 60 * 1000 ? 'tomorrow' : 'hour';
}

export function PetSettingsSection({ ownerId }: { ownerId: string }) {
  const id = useId();
  const save = usePetSave(ownerId);
  const [name, setName] = useState(save.name);
  const [spriteUrl, setSpriteUrl] = useState(save.spriteUrl ?? '');
  const [spriteBusy, setSpriteBusy] = useState(false);
  const [spriteError, setSpriteError] = useState('');
  const [confirmReset, setConfirmReset] = useState(false);
  const level = levelInfo(save.xp);
  const activePetId = save.spriteUrl ? 'custom' : save.petId;

  useEffect(() => setName(save.name), [save.name]);
  useEffect(() => setSpriteUrl(save.spriteUrl ?? ''), [save.spriteUrl]);

  const set = (patch: Partial<PetSave>) =>
    updatePet(ownerId, (current) => ({ ...current, ...patch }));

  function choosePet(option: PetOption) {
    setSpriteError('');
    set({ petId: option.id, spriteUrl: null });
  }

  async function applySprite() {
    const url = spriteUrl.trim();
    setSpriteError('');
    if (!url) {
      set({ petId: 'rous', spriteUrl: null });
      return;
    }
    setSpriteBusy(true);
    try {
      await loadSpritePack(url);
      set({ petId: 'custom', spriteUrl: url });
    } catch (cause) {
      setSpriteError(errorMessage(cause));
    } finally {
      setSpriteBusy(false);
    }
  }

  return (
    <section className="account-region" aria-labelledby={`${id}-pet`}>
      <div className="account-preference-row">
        <span id={`${id}-pet`}>Compañero flotante</span>
        <Switch
          checked={save.enabled}
          aria-labelledby={`${id}-pet`}
          onCheckedChange={(enabled) => set({ enabled })}
        />
      </div>
      <p className="field-hint">
        Te recuerda tareas, agenda y avisos del chat. Vive solo en este navegador: su
        posición y su progreso no se sincronizan.
      </p>

      {save.enabled && (
        <>
          <div className="pet-picker">
            <div className="pet-picker-head">
              <span className="pet-picker-title">Elige tu mascota</span>
              <span className="pet-picker-count">{PET_CATALOG.length} opciones</span>
            </div>
            <div className="pet-picker-grid" role="group" aria-label="Mascota de Rous">
              {PET_CATALOG.map((option) => {
                const active = activePetId === option.id;
                return (
                  <button
                    key={option.id}
                    type="button"
                    className="pet-choice"
                    data-active={active}
                    aria-pressed={active}
                    title={`${option.name} · ${option.kind} · arte de ${option.credit}`}
                    onClick={() => choosePet(option)}
                  >
                    <span className="pet-choice-art" aria-hidden="true">
                      {option.id === 'rous' ? (
                        <RousCat mood="idle" size={96} />
                      ) : (
                        <img src={option.previewUrl ?? ''} alt="" decoding="async" />
                      )}
                    </span>
                    <span className="pet-choice-name">{option.name}</span>
                    <span className="pet-choice-kind">{option.kind}</span>
                    {active && (
                      <span className="pet-choice-check" aria-hidden="true">
                        <Check size={12} />
                      </span>
                    )}
                  </button>
                );
              })}
            </div>
            <p className="pet-picker-credit">
              Arte de la comunidad de{' '}
              <a
                href="https://agentpet.thenightwatcher.online/gallery"
                target="_blank"
                rel="noreferrer"
              >
                AgentPet
              </a>
              . Cada pack conserva la autoría de quien lo subió.
            </p>
            {activePetId === 'custom' && save.spriteUrl && (
              <p className="pet-settings-note">Pack importado activo: {save.spriteUrl}</p>
            )}
          </div>

          <div className="pet-settings-grid">
            <Field label="Nombre">
              <Input
                value={name}
                maxLength={24}
                onChange={(event) => setName(event.target.value)}
                onBlur={() => set({ name: name.trim() || 'Michi' })}
              />
            </Field>
            <Field label="Tono">
              <select
                className="input"
                value={save.voice}
                onChange={(event) => set({ voice: event.target.value as PetVoice })}
              >
                <option value="calida">Cálida</option>
                <option value="juguetona">Juguetona</option>
                <option value="breve">Breve</option>
              </select>
            </Field>
          </div>

          <div className="account-preference-row">
            <span>Tareas con fecha</span>
            <Switch
              checked={save.integrations.tareas}
              aria-label="Avisar de tareas con fecha"
              onCheckedChange={(tareas) =>
                set({ integrations: { ...save.integrations, tareas } })
              }
            />
          </div>
          <div className="account-preference-row">
            <span>Agenda y programaciones</span>
            <Switch
              checked={save.integrations.schedules}
              aria-label="Avisar de la agenda"
              onCheckedChange={(schedules) =>
                set({ integrations: { ...save.integrations, schedules } })
              }
            />
          </div>
          <div className="account-preference-row">
            <span>Avisos del chat</span>
            <Switch
              checked={save.integrations.chat}
              aria-label="Avisar de turnos que te esperan"
              onCheckedChange={(chat) => set({ integrations: { ...save.integrations, chat } })}
            />
          </div>
          <div className="account-preference-row">
            <span>Silencio</span>
            <select
              className="input"
              aria-label="Silenciar la mascota"
              value={muteMode(save)}
              onChange={(event) =>
                set({
                  mutedUntil: nextMute(
                    new Date(),
                    event.target.value as 'none' | 'hour' | 'tomorrow',
                  ),
                })
              }
            >
              <option value="none">Sin silencio</option>
              <option value="hour">Una hora</option>
              <option value="tomorrow">Hasta mañana a las 8</option>
            </select>
          </div>

          <div className="pet-settings-actions">
            <Button
              type="button"
              variant="ghost"
              onClick={() => set({ position: { x: 0.94, y: 0.72 }, collapsed: false })}
            >
              Volver a la esquina
            </Button>
            {confirmReset ? (
              <Button
                type="button"
                variant="outline"
                onClick={() => {
                  updatePet(ownerId, (current) => ({
                    ...current,
                    xp: 0,
                    streakDays: 0,
                    lastActiveDay: null,
                    awarded: [],
                    achievements: [],
                    hadPending: false,
                  }));
                  setConfirmReset(false);
                }}
              >
                Sí, reiniciar
              </Button>
            ) : (
              <Button type="button" variant="ghost" onClick={() => setConfirmReset(true)}>
                Reiniciar progreso
              </Button>
            )}
          </div>

          <Field
            label="Pack personalizado"
            hint="URL del pet.json de un pack compatible. El spritesheet se corta por filas, una animación por fila."
          >
            <Input
              value={spriteUrl}
              onChange={(event) => setSpriteUrl(event.target.value)}
              placeholder="https://ejemplo.com/pet.json"
              spellCheck={false}
              disabled={spriteBusy}
            />
          </Field>
          <div className="pet-settings-actions">
            <Button
              type="button"
              variant="outline"
              disabled={spriteBusy}
              onClick={() => void applySprite()}
            >
              {spriteBusy ? 'Comprobando…' : 'Usar este pack'}
            </Button>
            <Button
              type="button"
              variant="ghost"
              onClick={() => {
                setSpriteUrl('');
                setSpriteError('');
                set({ petId: 'rous', spriteUrl: null });
              }}
            >
              Gato de Rous
            </Button>
          </div>
          {spriteError && <Notice>{spriteError}</Notice>}

          <div className="pet-progress">
            <div className="pet-progress-head">
              <span>
                <strong>
                  Nivel {level.level} · {level.name}
                </strong>
              </span>
              <span>{save.streakDays} días de racha</span>
            </div>
            <div
              className="pet-level-track"
              role="progressbar"
              aria-label="Progreso de la mascota"
              aria-valuemin={0}
              aria-valuemax={100}
              aria-valuenow={Math.round(level.progress * 100)}
            >
              <span style={{ width: `${Math.round(level.progress * 100)}%` }} />
            </div>
            <div className="pet-progress-meta">
              <span>{save.xp} XP</span>
              <span>
                {level.nextName ? `${level.xpToNext} para ${level.nextName}` : 'Nivel máximo'}
              </span>
            </div>
            <ul className="pet-achievements" aria-label="Logros">
              {ACHIEVEMENTS.map((achievement) => (
                <li
                  key={achievement.id}
                  data-unlocked={save.achievements.includes(achievement.id)}
                  title={achievement.hint}
                >
                  {achievement.label}
                </li>
              ))}
            </ul>
          </div>
        </>
      )}
    </section>
  );
}
