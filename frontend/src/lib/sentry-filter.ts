import type { ErrorEvent, EventHint } from '@sentry/nextjs';

const HARMLESS_PATTERNS = [
  'failed to fetch',
  'networkerror',
  'load failed',
  'aborterror',
  'the user aborted a request',
  'next_not_found',
  'status code 404',
  '404 not found',
];

function isHarmlessMessage(text: string): boolean {
  const lower = text.toLowerCase();
  return HARMLESS_PATTERNS.some((pattern) => lower.includes(pattern));
}

/**
 * Filter out harmless 404s and client-side network/abort errors
 * to preserve Sentry Cloud Free quota (5,000 errors/month).
 */
export function filterSentryEvent(
  event: ErrorEvent,
  hint?: EventHint
): ErrorEvent | null {
  if (event.message && isHarmlessMessage(event.message)) {
    return null;
  }

  const values = event.exception?.values;
  if (values && values.length > 0) {
    const matched = values.some((ex) => {
      const combined = `${ex.type ?? ''} ${ex.value ?? ''}`;
      return isHarmlessMessage(combined);
    });
    if (matched) {
      return null;
    }
  }

  const orig = hint?.originalException;
  if (orig instanceof Error && isHarmlessMessage(`${orig.name} ${orig.message}`)) {
    return null;
  }

  return event;
}
