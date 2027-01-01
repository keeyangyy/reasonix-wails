// Frontend-only preferences for how the transcript's INNER items start out:
//   thinking — reasoning blocks
//   tool     — tool cards
//   subagent — sub-agent reasoning previews
//
// Each surface is independent and stores one of:
//   all-collapsed — every item starts collapsed, including the producing one.
//   latest-only   — the newest item of that kind in each turn (and the item
//                   still producing output) starts expanded.
//   all-expanded  — every item starts expanded.
//
// Manual toggles always win; Deep keeps work expanded, so all policies are
// inert there. The legacy single policy key seeds all three surfaces on first
// load so existing installs migrate without a script.
import { useSyncExternalStore } from "react";

export type ReasoningExpansionPolicy = "all-collapsed" | "latest-only" | "all-expanded";

export type FoldSurface = "thinking" | "tool" | "subagent";

const LEGACY_KEY = "reasonix-default-collapsed";
const LEGACY_EVENT = "reasonix:reasoning-expansion-policy";
const FOLD_EVENT = "reasonix:fold-expansion-policy";
const STORAGE_KEYS: Record<FoldSurface, string> = {
  thinking: "reasonix-fold-thinking",
  tool: "reasonix-fold-tool",
  subagent: "reasonix-fold-subagent",
};

/** Ordered least → most expanded. The settings UI renders in this order. */
export const REASONING_EXPANSION_POLICIES: readonly ReasoningExpansionPolicy[] = ["all-collapsed", "latest-only", "all-expanded"];
export const FOLD_EXPANSION_POLICIES = REASONING_EXPANSION_POLICIES;

function normalizePolicy(value: unknown): ReasoningExpansionPolicy {
  if (value === "all-collapsed" || value === "latest-only" || value === "all-expanded") return value;
  if (value === "1") return "all-collapsed";
  return "latest-only";
}

function storedPolicy(surface: FoldSurface): ReasoningExpansionPolicy {
  if (typeof localStorage === "undefined") return "latest-only";
  const own = localStorage.getItem(STORAGE_KEYS[surface]);
  if (own !== null) return normalizePolicy(own);
  const legacy = localStorage.getItem(LEGACY_KEY);
  return legacy === null ? "latest-only" : normalizePolicy(legacy);
}

let current: Record<FoldSurface, ReasoningExpansionPolicy> = {
  thinking: storedPolicy("thinking"),
  tool: storedPolicy("tool"),
  subagent: storedPolicy("subagent"),
};

const listeners = new Set<() => void>();

function emit(surface?: FoldSurface): void {
  for (const listener of listeners) listener();
  if (typeof window !== "undefined") {
    window.dispatchEvent(new CustomEvent(FOLD_EVENT, { detail: surface ?? "all" }));
    window.dispatchEvent(new CustomEvent(LEGACY_EVENT, { detail: current.thinking }));
  }
}

export function getFoldExpansionPolicy(surface: FoldSurface): ReasoningExpansionPolicy {
  return current[surface];
}

export function setFoldExpansionPolicy(surface: FoldSurface, policy: ReasoningExpansionPolicy): void {
  const next = normalizePolicy(policy);
  if (next === current[surface]) return;
  current = { ...current, [surface]: next };
  if (typeof localStorage !== "undefined") localStorage.setItem(STORAGE_KEYS[surface], next);
  emit(surface);
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export function useFoldExpansionPolicy(surface: FoldSurface): ReasoningExpansionPolicy {
  return useSyncExternalStore(subscribe, () => current[surface], () => current[surface]);
}

/** Legacy single-policy API: reads the thinking surface. */
export function getReasoningExpansionPolicy(): ReasoningExpansionPolicy {
  return current.thinking;
}

/** Legacy single-policy API: writes all three inner surfaces. */
export function setReasoningExpansionPolicy(policy: ReasoningExpansionPolicy): void {
  const next = normalizePolicy(policy);
  if (next === current.thinking && next === current.tool && next === current.subagent) return;
  current = { thinking: next, tool: next, subagent: next };
  if (typeof localStorage !== "undefined") {
    localStorage.setItem(LEGACY_KEY, next);
    for (const surface of Object.keys(STORAGE_KEYS) as FoldSurface[]) {
      localStorage.setItem(STORAGE_KEYS[surface], next);
    }
  }
  emit();
}

export function useReasoningExpansionPolicy(): ReasoningExpansionPolicy {
  return useFoldExpansionPolicy("thinking");
}
