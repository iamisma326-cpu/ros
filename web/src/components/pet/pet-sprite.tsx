import { useEffect, useRef } from 'react';
import { clipFor, type SpritePack } from '../../lib/pet/sprite';
import type { PetMood } from '../../lib/pet/types';

/**
 * Pinta un pack importado en un canvas.
 *
 * El canvas evita que React se vuelva a renderizar por cada fotograma. El
 * temporizador baja a 2 fps en reposo y se apaga cuando la pestaña no se ve.
 */
export function PetSprite({
  pack,
  mood,
  size = 104,
}: {
  pack: SpritePack;
  mood: PetMood;
  size?: number;
}) {
  const canvas = useRef<HTMLCanvasElement>(null);

  useEffect(() => {
    const element = canvas.current;
    const context = element?.getContext('2d');
    if (!element || !context) return;
    const clip = clipFor(pack, mood);
    if (!clip.length) return;

    const dpr = Math.min(window.devicePixelRatio || 1, 2);
    const pixels = Math.round(size * dpr);
    element.width = pixels;
    element.height = pixels;
    context.imageSmoothingEnabled = false;
    context.clearRect(0, 0, pixels, pixels);

    const draw = (index: number) => {
      const bitmap = clip[index];
      if (!bitmap) return;
      const scale = Math.min(pixels / bitmap.width, pixels / bitmap.height);
      const width = bitmap.width * scale;
      const height = bitmap.height * scale;
      context.clearRect(0, 0, pixels, pixels);
      context.drawImage(
        bitmap,
        (pixels - width) / 2,
        (pixels - height) / 2,
        width,
        height,
      );
    };

    const reduced = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ?? false;
    if (reduced || clip.length < 2) {
      draw(0);
      return;
    }

    const fps = mood === 'idle' || mood === 'sleepy' ? 2 : mood === 'working' ? 8 : 6;
    let frame = 0;
    let last = 0;
    let stopped = false;
    let request = 0;
    const tick = (time: number) => {
      if (stopped) return;
      if (!document.hidden && time - last >= 1000 / fps) {
        last = time;
        draw(frame % clip.length);
        frame++;
      }
      request = window.requestAnimationFrame(tick);
    };
    request = window.requestAnimationFrame(tick);
    return () => {
      stopped = true;
      window.cancelAnimationFrame(request);
    };
  }, [pack, mood, size]);

  return (
    <canvas
      ref={canvas}
      className="pet-sprite"
      style={{ width: size, height: size }}
      aria-hidden="true"
    />
  );
}
