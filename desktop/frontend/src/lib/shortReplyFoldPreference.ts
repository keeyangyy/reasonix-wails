// Frontend-only preference for folding short intermediate replies into the
// surrounding process block. Final replies never use this preference.
import { useSyncExternalStore } from "react";

export const SHORT_REPLY_WIDTH_MIN = 30;
export const SHORT_REPLY_WIDTH_MAX = 480;
export const SHORT_REPLY_WIDTH_STEP = 10;
export const SHORT_REPLY_WIDTH_DEFAULT = 240;

export interface ShortReplyFold {
  enabled: boolean;
  width: number;
}

const ENABLED_KEY = "reasonix-short-reply-filter";
const WIDTH_KEY = "reasonix-short-reply-threshold";
const EVENT = "reasonix:short-reply-fold";

function normalizeEnabled(value: unknown): boolean {
  return value === "0" || value === "false" ? false : true;
}

function normalizeWidth(value: unknown): number {
  // An absent key must keep the 240-column default; Number(null) is 0 and
  // would otherwise clamp a fresh install down to the 30-column minimum.
  if (value === null || value === undefined || value === "") return SHORT_REPLY_WIDTH_DEFAULT;
  const numeric = typeof value === "number" ? value : Number(value);
  if (!Number.isFinite(numeric)) return SHORT_REPLY_WIDTH_DEFAULT;
  const stepped = Math.round(numeric / SHORT_REPLY_WIDTH_STEP) * SHORT_REPLY_WIDTH_STEP;
  return Math.min(SHORT_REPLY_WIDTH_MAX, Math.max(SHORT_REPLY_WIDTH_MIN, stepped));
}

function storedState(): ShortReplyFold {
  if (typeof localStorage === "undefined") return { enabled: true, width: SHORT_REPLY_WIDTH_DEFAULT };
  return {
    enabled: normalizeEnabled(localStorage.getItem(ENABLED_KEY)),
    width: normalizeWidth(localStorage.getItem(WIDTH_KEY)),
  };
}

let current: ShortReplyFold = storedState();
const listeners = new Set<() => void>();

function emit(): void {
  for (const listener of listeners) listener();
  if (typeof window !== "undefined") {
    window.dispatchEvent(new CustomEvent(EVENT, { detail: current }));
  }
}

function persist(state: ShortReplyFold): void {
  if (typeof localStorage === "undefined") return;
  localStorage.setItem(ENABLED_KEY, state.enabled ? "1" : "0");
  localStorage.setItem(WIDTH_KEY, String(state.width));
}

export function getShortReplyFold(): ShortReplyFold {
  return current;
}

export function setShortReplyFoldFilter(enabled: boolean): void {
  const next = { ...current, enabled };
  if (next.enabled === current.enabled) return;
  current = next;
  persist(current);
  emit();
}

export function setShortReplyFoldWidth(width: number): void {
  const next = { ...current, width: normalizeWidth(width) };
  if (next.width === current.width) return;
  current = next;
  persist(current);
  emit();
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export function useShortReplyFold(): ShortReplyFold {
  return useSyncExternalStore(subscribe, getShortReplyFold, getShortReplyFold);
}
