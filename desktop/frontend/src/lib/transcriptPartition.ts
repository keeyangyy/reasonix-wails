// Turn partitioning splits one turn into process material and answers. Most
// answers render outside the process fold; short non-final answers may be
// folded into the same process segment instead of splitting it in two.
import { isHostRecoveryGuidance } from "./hostRecoverySteer";
import { isSteerNoticeText, type ExtensionItem, type Item } from "./useController";
import type { ShortReplyFold } from "./shortReplyFoldPreference";
import { assistantReasoningOnly } from "./transcriptItemVersions";

type AssistantItem = Extract<Item, { kind: "assistant" }>;
type NoticeItem = Extract<Item, { kind: "notice" }>;
type CompactionItem = Extract<Item, { kind: "compaction" }>;

// The model only depends on PRESENCE of live text/reasoning (which rows exist
// and whether folds auto-open), never on the streaming content itself — the
// row components read the stream through LiveStreamContext. That keeps token
// updates out of the model rebuild path.
export interface TranscriptLiveFlags {
  id?: string;
  hasAnswerText: boolean;
  hasReasoning: boolean;
  reasoningComplete?: boolean;
}

export const NO_LIVE: TranscriptLiveFlags = { hasAnswerText: false, hasReasoning: false };

export type TurnOutsideItem = NoticeItem | AssistantItem | ExtensionItem | CompactionItem;

export type TurnDisplayParts = {
  processItems: Item[];
  outsideItems: TurnOutsideItem[];
  /** Original item order, retained while process rows and visible rows are rendered separately. */
  orderedItems: Item[];
  /** Assistant replies folded into this segment's process block (short-reply fold). */
  foldedReplyIds: Set<string>;
};

function assistantHasVisibleAnswer(item: AssistantItem, live: TranscriptLiveFlags): boolean {
  if (item.text.trim() !== "") return true;
  return live.id === item.id && live.hasAnswerText;
}

export function replyDisplayWidth(text: string): number {
  let width = 0;
  for (const char of text) {
    width += /[\u1100-\u115f\u2e80-\ua4cf\uac00-\ud7a3\uf900-\ufaff\ufe30-\ufe4f\uff00-\uff60\uffe0-\uffe6]/.test(char) ? 2 : 1;
  }
  return width;
}

function hasLaterTurnContent(items: readonly Item[], index: number, live: TranscriptLiveFlags): boolean {
  for (let next = index + 1; next < items.length; next += 1) {
    const later = items[next];
    // Only genuine later work keeps a reply intermediate. Lifecycle/visible
    // cards (notice, compaction, extension) can land after a settled answer
    // (e.g. a plugin card after the final reply) and must not fold it.
    if (later.kind === "tool" || later.kind === "phase") return true;
    if (later.kind === "assistant" && (
      later.text.trim() !== "" ||
      later.reasoning.trim() !== "" ||
      (live.id === later.id && (live.hasAnswerText || live.hasReasoning))
    )) return true;
  }
  return false;
}

// Splits a turn by channel, not by position: reasoning, tools, phases, info
// notices, and compaction cards are process material and fold; assistant
// answers normally stay outside the fold. With short-reply folding enabled,
// a non-final short answer joins the process block as an in-block message so
// it does not split the surrounding work into two folds.
export function partitionTurnItems(
  items: readonly Item[],
  live: TranscriptLiveFlags = NO_LIVE,
  shortReplyFold?: ShortReplyFold,
): TurnDisplayParts[] {
  const segments: TurnDisplayParts[] = [];
  let current: TurnDisplayParts = { processItems: [], outsideItems: [], orderedItems: [], foldedReplyIds: new Set() };
  let currentHasConversation = false;
  const flushSegment = () => {
    if (current.processItems.length === 0 && current.outsideItems.length === 0) return;
    segments.push(current);
    current = { processItems: [], outsideItems: [], orderedItems: [], foldedReplyIds: new Set() };
    currentHasConversation = false;
  };
  const pushProcess = (item: Item) => {
    if (currentHasConversation) flushSegment();
    current.processItems.push(item);
    current.orderedItems.push(item);
  };
  const pushOutside = (item: TurnOutsideItem) => {
    current.outsideItems.push(item);
    current.orderedItems.push(item);
  };
  for (let index = 0; index < items.length; index += 1) {
    const item = items[index];
    if (item.kind === "user") continue;
    if (item.kind === "notice") {
      if (isHostRecoveryGuidance(item.text)) {
        continue;
      }
      if (isSteerNoticeText(item.text)) {
        pushOutside(item);
        currentHasConversation = true;
      } else if (item.level === "warn" || item.variant === "delivery" || Boolean(item.action) || item.code === "search_sources_not_provided") {
        pushOutside(item);
      } else {
        pushProcess(item);
      }
      continue;
    }
    if (item.kind === "extension") {
      // Extension cards carry their own actions and progress — keep them
      // visible like warnings instead of folding them into the process
      // collapse, but never treat them as a conversational boundary.
      pushOutside(item);
      continue;
    }
    if (item.kind === "compaction") {
      // Compaction is a lifecycle notification, not turn-bound process
      // detail: render it like a warning so a manual /compact that lands
      // between turns is visible instead of hiding inside a collapsed
      // fold (idle turns fold closed and its rows are never mounted).
      // Never treat it as a conversational boundary either.
      pushOutside(item);
      continue;
    }
    if (item.kind !== "assistant") {
      pushProcess(item);
      continue;
    }
    const hasReasoning = item.reasoning.trim() !== "" || (live.id === item.id && live.hasReasoning);
    if (assistantHasVisibleAnswer(item, live)) {
      const answerText = item.text.trim();
      const hasLaterContent = hasLaterTurnContent(items, index, live);
      const folded = Boolean(
        shortReplyFold?.enabled &&
        hasLaterContent &&
        answerText !== "" &&
        replyDisplayWidth(answerText) <= shortReplyFold.width,
      );
      if (folded) {
        pushProcess(item);
        current.foldedReplyIds.add(item.id);
        continue;
      }
      if (hasReasoning) pushProcess(assistantReasoningOnly(item));
      pushOutside(item);
      currentHasConversation = true;
      continue;
    }
    if (hasReasoning) pushProcess(item);
  }
  flushSegment();
  return segments;
}
