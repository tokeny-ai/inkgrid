import { useCallback, useEffect, useRef, useState } from 'react';
import {
  dropBucket,
  hasStoredBucket,
  isDraftScope,
  loadBucket,
  saveBucket,
  type SessionBucket,
} from '../../lib/copilotSessions';

const SAVE_DELAY_MS = 500;

interface ScopedBucket {
  key: string;
  bucket: SessionBucket;
  /** Draft scope these conversations were carried over from when the template was first saved. */
  carriedFrom?: string;
}

/**
 * Conversations of the template scope `scopeKey`, persisted to localStorage (debounced, flushed on
 * scope switch, unmount and page unload). Conversations of an unsaved template move to the
 * template's own scope when it is saved for the first time, and so do those of `carryFrom` (an
 * official sample that was saved as the user's own copy).
 */
export function useCopilotSessions(scopeKey: string, carryFrom?: string): {
  bucket: SessionBucket;
  /** Scope the bucket belongs to. */
  bucketKey: string;
  carriedFrom?: string;
  update: (fn: (b: SessionBucket) => SessionBucket) => void;
} {
  const [scoped, setScoped] = useState<ScopedBucket>(() => ({ key: scopeKey, bucket: loadBucket(localStorage, scopeKey) }));
  const pendingRef = useRef<ScopedBucket | null>(null);
  const timerRef = useRef<number | null>(null);

  let current = scoped;
  if (scoped.key !== scopeKey) {
    const carry =
      (isDraftScope(scoped.key) || scoped.key === carryFrom) && !hasStoredBucket(localStorage, scopeKey);
    if (carry) {
      // The draft's (or sample's) conversations now belong to the saved template; it starts empty again.
      if (pendingRef.current?.key === scoped.key) pendingRef.current = null;
      dropBucket(localStorage, scoped.key);
      current = { key: scopeKey, bucket: scoped.bucket, carriedFrom: scoped.key };
    } else {
      current = { key: scopeKey, bucket: loadBucket(localStorage, scopeKey) };
    }
    setScoped(current);
  }

  const flush = useCallback(() => {
    if (timerRef.current !== null) {
      window.clearTimeout(timerRef.current);
      timerRef.current = null;
    }
    const pending = pendingRef.current;
    pendingRef.current = null;
    if (pending) saveBucket(localStorage, pending.key, pending.bucket);
  }, []);

  useEffect(() => {
    if (pendingRef.current && pendingRef.current.key !== scoped.key) flush();
    pendingRef.current = scoped;
    if (timerRef.current === null) timerRef.current = window.setTimeout(flush, SAVE_DELAY_MS);
  }, [scoped, flush]);

  useEffect(() => {
    window.addEventListener('beforeunload', flush);
    return () => {
      window.removeEventListener('beforeunload', flush);
      flush();
    };
  }, [flush]);

  const update = useCallback((fn: (b: SessionBucket) => SessionBucket) => {
    setScoped((s) => {
      const bucket = fn(s.bucket);
      return bucket === s.bucket ? s : { ...s, bucket };
    });
  }, []);

  return { bucket: current.bucket, bucketKey: current.key, carriedFrom: current.carriedFrom, update };
}
