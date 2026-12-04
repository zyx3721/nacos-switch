let lastCapturedError: { error: unknown; at: number } | undefined;
const ttlMs = 5_000;

function record(error: unknown) {
  lastCapturedError = { error, at: Date.now() };
}

if (typeof globalThis.addEventListener === 'function') {
  globalThis.addEventListener('error', event => record((event as ErrorEvent).error ?? event));
  globalThis.addEventListener('unhandledrejection', event =>
    record((event as PromiseRejectionEvent).reason)
  );
}

export function consumeLastCapturedError(): unknown {
  if (!lastCapturedError) return undefined;
  if (Date.now() - lastCapturedError.at > ttlMs) {
    lastCapturedError = undefined;
    return undefined;
  }
  const { error } = lastCapturedError;
  lastCapturedError = undefined;
  return error;
}
