import * as Sentry from '@sentry/nextjs';
import { filterSentryEvent } from './src/lib/sentry-filter';

const dsn = process.env.NEXT_PUBLIC_SENTRY_DSN || process.env.SENTRY_DSN;

if (dsn) {
  Sentry.init({
    dsn,
    tracesSampleRate: 0,
    beforeSend: filterSentryEvent,
  });
}
