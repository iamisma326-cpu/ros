export function emitInboxChange() {
  window.dispatchEvent(new Event('ros:bandeja'));
}

export function subscribeInboxChanges(listener: (jid?: string) => void) {
  const message = (event: Event) => {
    const detail = (event as CustomEvent<{ jid?: string }>).detail;
    listener(typeof detail?.jid === 'string' ? detail.jid : undefined);
  };
  const change = () => listener();
  window.addEventListener('ros:mensaje', message);
  window.addEventListener('ros:bandeja', change);
  return () => {
    window.removeEventListener('ros:mensaje', message);
    window.removeEventListener('ros:bandeja', change);
  };
}