// Rous ✨ no envia telemetria. Este archivo conserva las firmas de la interfaz
// portada de nod para no tocar sus ~28 puntos de llamada, pero no hace nada.
//
// Si algun dia se quiere telemetria propia, se implementa aqui.

export type AnalyticsProperties<_Event extends string = string> = Record<string, unknown>;
export type AnalyticsSurvey = { id: string; questions?: AnalyticsSurveyQuestion[] };
export type AnalyticsSurveyQuestion = { id: string; title?: string };

type Capture = (event: string, properties?: unknown) => void;

export function analyticsForCurrentSession(): Capture {
  return () => {};
}

export function captureAnalytics(..._args: unknown[]): void {}
export function capturePageview(_path?: string): void {}
export function captureSurvey(..._args: unknown[]): void {}
export function captureEvent(..._args: unknown[]): void {}

export function observeAnalyticsView(
  _element: HTMLElement,
  _key: string,
  _event: string,
  _properties?: unknown,
): () => void {
  return () => {};
}

export function analyticsRoute(value: string): string {
  try {
    const path = new URL(value, 'https://ros.local').pathname.replace(/\/$/, '');
    return path || '/';
  } catch {
    return value;
  }
}

export function appConnectionAnalytics(
  _entry: unknown,
  _options?: unknown,
): {
  complete(entry?: unknown): void;
  fail(error?: unknown): void;
  transfer(id: string): void;
} {
  return { complete() {}, fail() {}, transfer() {} };
}

export function takeAppConnectionAnalytics(_id: string): (() => void) | undefined {
  return undefined;
}

export function watchAnalyticsSurvey(_listener: (survey?: AnalyticsSurvey) => void): () => void {
  return () => {};
}

export function sanitizedAnalyticsUrl(url: string): string {
  return url;
}

export type AnalyticsConfiguration = { enabled?: boolean };
export function configureAnalytics(..._args: unknown[]): void {}
