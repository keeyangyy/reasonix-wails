// Semantic measurement versions and the derived reasoning-only assistant
// projection shared by the row model and the turn partitioner.
import type { Item } from "./useController";

export type AssistantItem = Extract<Item, { kind: "assistant" }>;

// Derived reasoning-only assistant items intentionally blank the answer text;
// retain the source semantic version for that projection without caching
// mutable bridge objects themselves.
const itemMeasurementVersionOverrides = new WeakMap<object, string>();

export function assistantReasoningOnly(item: AssistantItem): AssistantItem {
  const reasoning = { ...item, text: "" };
  itemMeasurementVersionOverrides.set(reasoning, itemMeasurementVersion(item));
  return reasoning;
}

export function hashGeometryParts(parts: readonly string[]): string {
  let hash = 2166136261;
  for (const part of parts) {
    for (let index = 0; index < part.length; index += 1) {
      hash ^= part.charCodeAt(index);
      hash = Math.imul(hash, 16777619);
    }
    hash ^= 31;
    hash = Math.imul(hash, 16777619);
  }
  return `${hash >>> 0}:${parts.map((part) => part.length).join(",")}`;
}

/** Semantic content version: equal projections keep the same geometry even
 * when the controller creates fresh objects for an unrelated UI update. */
export function itemMeasurementVersion(item: Item): string {
  const override = itemMeasurementVersionOverrides.get(item);
  if (override) return override;
  const parts: string[] = [String(item.kind ?? ""), String(item.id ?? "")];
  // Focused callers and older bridge payloads may provide a minimal item
  // without the discriminant. Preserve its text in the semantic version so a
  // late preview -> resolved patch cannot reuse the preview measurement.
  if (!item.kind) {
    const legacy = item as unknown as { text?: unknown; reasoning?: unknown; output?: unknown; args?: unknown };
    parts.push(String(legacy.text ?? ""), String(legacy.reasoning ?? ""), String(legacy.args ?? ""), String(legacy.output ?? ""));
  }
  switch (item.kind) {
    case "user":
      parts.push(String(item.text ?? ""), String(item.submitText ?? ""), item.failed ? "1" : "0", String(item.createdAt ?? ""));
      break;
    case "assistant":
      parts.push(String(item.text ?? ""), String(item.reasoning ?? ""), item.streaming ? "1" : "0", item.reasoningComplete ? "1" : "0", String(item.reasoningDurationMs ?? ""), String(item.workDurationMs ?? ""), JSON.stringify(item.searchSources ?? []), JSON.stringify(item.memoryCitations ?? []));
      break;
    case "phase":
      parts.push(String(item.text ?? ""));
      break;
    case "notice":
      parts.push(String(item.text ?? ""), String(item.detail ?? ""), String(item.title ?? ""), String(item.level ?? ""), String(item.variant ?? ""), String(item.action ?? ""), String(item.recoveryId ?? ""), JSON.stringify(item.completionSummary ?? {}));
      break;
    case "compaction":
      parts.push(item.pending ? "1" : "0", String(item.trigger ?? ""), String(item.messages ?? ""), String(item.summary ?? ""), String(item.archive ?? ""));
      break;
    case "tool":
      parts.push(String(item.name ?? ""), String(item.args ?? ""), String(item.output ?? ""), String(item.error ?? ""), String(item.status ?? ""), String(item.subject ?? ""), String(item.summary ?? ""), String(item.searchSourcesStatus ?? ""), String(item.searchSummary ?? ""), item.truncated ? "1" : "0", item.dataArchived ? "1" : "0", JSON.stringify(item.fileDiff ?? {}), JSON.stringify(item.execution ?? {}), item.subagentProgress ? JSON.stringify(item.subagentProgress) : "");
      break;
    case "extension":
      parts.push(String(item.surfaceKey ?? ""), String(item.pluginId ?? ""), String(item.surfaceId ?? ""), String(item.generation ?? ""), JSON.stringify(item.card ?? null));
      break;
  }
  return hashGeometryParts(parts);
}

export function measurementVersionForItems(items: readonly Item[]): string {
  return hashGeometryParts(items.map((item) => itemMeasurementVersion(item)));
}
