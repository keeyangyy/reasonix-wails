// Pure presentation rows grouped into stable semantic-turn blocks for
// windowing and logical anchoring.
//
// Fold semantics (the work-process groups) live in transcriptFoldPolicy.ts:
// auto-open while running, auto-close on completion unless the user toggled or
// the preference pins folds open, and preference switches applying to folds
// already on screen. This module re-exports that API for its callers.

import { stableStringHash } from "./stableStringHash";
import { isBatchedReadOnlyTool, type ExtensionItem, type Item } from "./useController";
import { subagentDispatchCount } from "./subagentInventory";
import { appendTurnActionCopyText } from "./turnActionCopy";
import { isCreationGroupableTool, toolGroupKind, type ToolGroupKind } from "../components/ToolGroup";
import type { SessionExperience } from "./sessionExperience";
import type { ReasoningExpansionPolicy } from "./reasoningExpansionPolicy";
import type { ProcessFoldPolicy } from "./processFoldPolicy";
import type { ProcessFoldPreference } from "./processFoldPreference";
import type { ResolvedReasoningDisplayMode } from "./reasoningDisplayPreference";
import type { TimelineBlock } from "./transcriptTimeline";
import type { ShortReplyFold } from "./shortReplyFoldPreference";
import {
  estimateTranscriptRowGeometry,
  resolveReasoningLayoutVariant,
  resolveToolRowDefaultOpen,
  type TranscriptGeometryEnvironment,
  type TranscriptRowLayoutVariant,
} from "./transcriptRowGeometry";
import { defaultFoldOpen, type FoldMap } from "./transcriptFoldPolicy";
import {
  assistantReasoningOnly,
  hashGeometryParts,
  itemMeasurementVersion,
  measurementVersionForItems,
} from "./transcriptItemVersions";
import {
  NO_LIVE,
  partitionTurnItems,
  type TranscriptLiveFlags,
  type TurnDisplayParts,
  type TurnOutsideItem,
} from "./transcriptPartition";
export { NO_LIVE, partitionTurnItems, replyDisplayWidth } from "./transcriptPartition";
export type { TranscriptLiveFlags, TurnDisplayParts, TurnOutsideItem } from "./transcriptPartition";
// Fold state lives in transcriptFoldPolicy.ts; re-exported here so existing
// row-model callers (and their tests) keep importing the fold API from the
// module that builds the rows.
export {
  EMPTY_FOLDS,
  defaultFoldOpen,
  foldMapWithReasoningOpen,
  foldMapWithToggle,
  foldSegmentStates,
  reconcileFoldEntries,
} from "./transcriptFoldPolicy";
export type { FoldEntry, FoldMap, FoldSegmentState } from "./transcriptFoldPolicy";

export type UserItem = Extract<Item, { kind: "user" }>;
export type AssistantItem = Extract<Item, { kind: "assistant" }>;
export type ToolItem = Extract<Item, { kind: "tool" }>;
export type NoticeItem = Extract<Item, { kind: "notice" }>;
export type PhaseItem = Extract<Item, { kind: "phase" }>;
export type CompactionItem = Extract<Item, { kind: "compaction" }>;

export function turnWorkDurationMs(items: readonly Item[]): number {
  const persisted = items.reduce((ms, it) => {
    if (it.kind !== "assistant") return ms;
    return Math.max(ms, it.workDurationMs ?? 0);
  }, 0);
  if (persisted > 0) return persisted;
  return items.reduce((ms, it) => {
    if (it.kind === "tool") return ms + (it.durationMs ?? 0);
    if (it.kind === "assistant") return ms + (it.reasoningDurationMs ?? 0);
    return ms;
  }, 0);
}

// ── Turn / segment models ─────────────────────────────────────────────────────

export interface SegmentModel {
  /** Stable fold key: the segment's first raw process item id. */
  key: string;
  processItems: Item[];
  outsideItems: TurnDisplayParts["outsideItems"];
  orderedItems: TurnDisplayParts["orderedItems"];
  /** Assistant replies folded into this segment's process block (short-reply fold). */
  foldedReplyIds?: ReadonlySet<string>;
  /** Items the fold body would render (parentId/todo/plan tools filtered out). */
  displayItems: Item[];
  /** Turn-level: the turn renders anything outside its folds. */
  hasOutsideContent: boolean;
  /** Disclosure ownership: every untouched segment stays open until its turn settles. */
  foldActive: boolean;
  hasRunningWork: boolean;
  durationMs: number;
  /** "full" carries the work-duration label; earlier segments only list counts. */
  labelStyle: "full" | "counts";
  turnActive: boolean;
  /**
   * Sub-agent dispatches in this segment. A nested call carries a parentId and
   * never reaches the fold body, so the header is the only place a closed fold
   * can say that delegated work happened — and it must, because "2 tools" would
   * otherwise hide that two of them spawned sub-agents.
   */
  subagentCount: number;
}

export interface TurnModel {
  user: UserItem | undefined;
  /** Question-navigator turn number (undefined for the prelude). */
  turn: number | undefined;
  /** Running and the last turn — its final segment stays open and ticks. */
  isActive: boolean;
  turnItems: Item[];
  segments: SegmentModel[];
  /** Combined assistant answer text for the turn action row ("" → no row). */
  actionText: string;
}

export interface TranscriptRenderVolume {
  assistantMarkdownItems: number;
  maxAssistantMarkdownItemsPerBlock: number;
  processDisplayItems: number;
}

export const TRANSCRIPT_RENDER_VOLUME_BUDGET: TranscriptRenderVolume = {
  assistantMarkdownItems: 64,
  maxAssistantMarkdownItemsPerBlock: 48,
  processDisplayItems: 384,
};

export function transcriptRenderVolume(models: readonly TurnModel[], live: TranscriptLiveFlags = NO_LIVE): TranscriptRenderVolume {
  let assistantMarkdownItems = 0, maxAssistantMarkdownItemsPerBlock = 0, processDisplayItems = 0;
  for (const model of models) {
    let blockAssistantMarkdownItems = 0;
    for (const segment of model.segments) {
      for (const item of segment.outsideItems) {
        if (item.kind === "assistant" && (item.text.trim() || (live.id === item.id && live.hasAnswerText))) blockAssistantMarkdownItems += 1;
      }
      processDisplayItems += segment.displayItems.length;
    }
    assistantMarkdownItems += blockAssistantMarkdownItems;
    maxAssistantMarkdownItemsPerBlock = Math.max(maxAssistantMarkdownItemsPerBlock, blockAssistantMarkdownItems);
  }
  return { assistantMarkdownItems, maxAssistantMarkdownItemsPerBlock, processDisplayItems };
}

export function exceedsTranscriptRenderVolumeBudget(volume: TranscriptRenderVolume): boolean {
  return volume.assistantMarkdownItems > TRANSCRIPT_RENDER_VOLUME_BUDGET.assistantMarkdownItems
    || volume.maxAssistantMarkdownItemsPerBlock > TRANSCRIPT_RENDER_VOLUME_BUDGET.maxAssistantMarkdownItemsPerBlock
    || volume.processDisplayItems > TRANSCRIPT_RENDER_VOLUME_BUDGET.processDisplayItems;
}

export function turnStableIdentity(model: TurnModel): string {
  if (model.user) {
    const user = model.user;
    // A block's identity must survive streaming patches, prompt edits, history
    // renumbering, and checkpoint hydration. The backend user id is the
    // durable turn identity; every other field is mutable presentation data.
    return JSON.stringify(["user", user.id]);
  }
  const first = model.turnItems[0];
  return JSON.stringify(["prelude", first?.kind ?? "", first?.id ?? ""]);
}

function turnDuplicateDiscriminator(model: TurnModel): string {
  return JSON.stringify([
    model.user?.submissionId ?? "",
    model.user?.createdAt ?? "",
    model.turnItems.map((item) => [item.kind, item.id]),
  ]);
}

// Keep only items the fold body will actually render — an expandable fold over
// nothing is worse than no fold. Assistant items reach the fold stripped to
// their reasoning (answer text renders outside), so reasoning presence is the
// only thing that keeps them.
function foldDisplayItems(items: readonly Item[], live: TranscriptLiveFlags, hideReasoning: boolean, foldedReplyIds?: ReadonlySet<string>): Item[] {
  return items.filter((it) => {
    if (it.kind === "assistant") {
      if (foldedReplyIds?.has(it.id)) return true;
      if (hideReasoning) return false;
      return it.reasoning.trim() !== "" || (live.id === it.id && live.hasReasoning);
    }
    if (it.kind === "phase") return true;
    if (it.kind === "notice") return true;
    if (it.kind === "compaction") return true;
    if (it.kind !== "tool") return false;
    if (it.parentId || it.name === "todo_write" || it.name === "exit_plan_mode") return false;
    return true;
  });
}

function segmentHasRunningWork(displayItems: readonly Item[], turnActive: boolean, live: TranscriptLiveFlags): boolean {
  const hasRunningProcess = displayItems.some((it) => {
    if (it.kind === "tool") return it.status === "running";
    if (it.kind !== "assistant") return false;
    if (live.id === it.id) return !live.reasoningComplete;
    return it.streaming && !it.reasoningComplete;
  });
  const hasLiveAssistant = displayItems.some((it) => it.kind === "assistant" && live.id === it.id);
  return turnActive || hasRunningProcess || hasLiveAssistant;
}

export function buildTurnModels(
  items: readonly Item[],
  live: TranscriptLiveFlags = NO_LIVE,
  running = false,
  hideReasoning = false,
  shortReplyFold?: ShortReplyFold,
): TurnModel[] {
  const turns: TurnModel[] = [];
  let currentUser: UserItem | undefined;
  let currentItems: Item[] = [];
  let turn = 0;
  const flush = () => {
    if (!currentUser && currentItems.length === 0) return;
    turns.push({
      user: currentUser,
      turn: currentUser ? turn++ : undefined,
      isActive: false,
      turnItems: currentItems,
      segments: [],
      actionText: "",
    });
    currentUser = undefined;
    currentItems = [];
  };
  for (const item of items) {
    if (item.kind === "user") {
      flush();
      currentUser = item;
    } else {
      currentItems.push(item);
    }
  }
  flush();

  for (let index = 0; index < turns.length; index += 1) {
    const model = turns[index];
    model.isActive = running && index === turns.length - 1;
    const segments = partitionTurnItems(model.turnItems, live, shortReplyFold);
    const turnHasOutsideContent = segments.some((segment) => segment.outsideItems.length > 0);
    const turnIdentity = turnStableIdentity(model);
    model.segments = segments.map((segment, segmentIndex) => {
      const isLastSegment = segmentIndex === segments.length - 1;
      const displayItems = foldDisplayItems(segment.processItems, live, hideReasoning, segment.foldedReplyIds);
      const turnActive = model.isActive && isLastSegment;
      const hasRunningWork = segmentHasRunningWork(displayItems, turnActive, live);
      return {
        // Duplicate raw ids occur in imported/merged histories. Derive the
        // disambiguator from stable turn/item identity rather than occurrence
        // order, so prepending older history never renames an already mounted row.
        key: `${segment.processItems[0]?.id || "seg"}@${stableStringHash(
          JSON.stringify([
            turnIdentity,
            segmentIndex,
            segment.processItems[0]?.kind ?? "",
            segment.processItems[0]?.id ?? "",
          ]),
        )}`,
        processItems: segment.processItems,
        outsideItems: segment.outsideItems,
        orderedItems: segment.orderedItems,
        foldedReplyIds: segment.foldedReplyIds,
        displayItems,
        hasOutsideContent: turnHasOutsideContent,
        foldActive: model.isActive || hasRunningWork,
        hasRunningWork,
        durationMs: isLastSegment ? turnWorkDurationMs(model.turnItems) : 0,
        labelStyle: isLastSegment ? "full" : "counts",
        turnActive,
        subagentCount: segment.processItems.reduce((n, it) => n + subagentDispatchCount(it), 0),
      } satisfies SegmentModel;
    });
    let actionText = "";
    for (const item of model.turnItems) {
      if (item.kind !== "assistant" || item.streaming || !item.text.trim()) continue;
      actionText = appendTurnActionCopyText(actionText, item.text);
    }
    model.actionText = actionText;
  }
  return turns;
}

// ── Virtual rows ──────────────────────────────────────────────────────────────

type TranscriptRowContent =
  | { kind: "older-history"; key: string }
  | { kind: "user"; key: string; item: UserItem; turn: number | undefined }
  | { kind: "process-header"; key: string; segment: SegmentModel; open: boolean }
  | { kind: "reasoning"; key: string; item: AssistantItem; segmentKey: string; autoFollowActive?: boolean; isLatestReasoning?: boolean }
  | { kind: "tool"; key: string; item: ToolItem; latestToolId?: string; latestSubagentId?: string }
  | { kind: "tool-batch"; key: string; items: ToolItem[]; latestToolId?: string; latestSubagentId?: string }
  | { kind: "tool-group"; key: string; items: ToolItem[]; groupKind: ToolGroupKind; latestToolId?: string; latestSubagentId?: string }
  | { kind: "phase"; key: string; item: PhaseItem }
  | { kind: "process-notice"; key: string; item: NoticeItem }
  | { kind: "compaction"; key: string; item: CompactionItem }
  | { kind: "answer"; key: string; item: AssistantItem; inProcessBlock?: boolean }
  | { kind: "notice"; key: string; item: NoticeItem }
  | { kind: "extension"; key: string; item: ExtensionItem }
  | { kind: "turn-actions"; key: string; turn: number; text: string };

export type TranscriptRow = TranscriptRowContent & { layoutVariant?: TranscriptRowLayoutVariant };

/** Initial geometry is present on every row built by buildTranscriptRows.
 * Optional keeps compatibility with focused tests/extensions that construct
 * a minimal TranscriptRow directly; consumers resolve their safe fallback. */
export type TranscriptRowWithLayout = TranscriptRowContent & { layoutVariant: TranscriptRowLayoutVariant };

export function transcriptRowMeasurementVersion(row: TranscriptRow): string {
  switch (row.kind) {
    case "older-history":
    case "turn-actions":
      return "0:0";
    case "process-header":
      return measurementVersionForItems(row.segment.processItems);
    case "tool-batch":
    case "tool-group":
      return measurementVersionForItems(row.items);
    default:
      return `1:${itemMeasurementVersion(row.item)}`;
  }
}

export const OLDER_HISTORY_ROW_KEY = "older-history";

export function userRowKey(itemId: string): string {
  return `u:${itemId}`;
}

/** Body rows of one expanded process fold: read-only batches, creation tool
 *  groups, single tool cards, phases, info notices, compactions, reasoning. */
function processBodyRows(
  segment: SegmentModel,
  creationMode: boolean,
  sessionExperience: SessionExperience,
  toolFoldPolicy: ReasoningExpansionPolicy,
  newestReasoningId?: string,
  latestToolId?: string,
  latestSubagentId?: string,
): TranscriptRowWithLayout[] {
  const rows: TranscriptRowWithLayout[] = [];
  let roBatch: ToolItem[] = [];
  let toolBatch: ToolItem[] = [];
  let toolBatchKind: ToolGroupKind | null = null;
  const pushToolRow = (item: ToolItem) => {
    rows.push({
      kind: "tool",
      key: `t:${item.id}`,
      item,
      latestToolId,
      latestSubagentId,
      layoutVariant: resolveToolRowDefaultOpen(
        item,
        sessionExperience,
        toolFoldPolicy,
        item.id === latestToolId,
      ) ? "tool-expanded" : "tool-collapsed",
    });
  };
  const flushRO = () => {
    if (roBatch.length === 0) return;
      rows.push({ kind: "tool-batch", key: `tb:${roBatch[0].id}`, items: [...roBatch], latestToolId, latestSubagentId, layoutVariant: sessionExperience === "deep" ? "tool-batch-expanded" : "tool-batch-collapsed" });
    roBatch = [];
  };
  const flushToolBatch = () => {
    if (!toolBatchKind || toolBatch.length === 0) return;
    if (creationMode || toolBatch.length >= 2) {
      rows.push({ kind: "tool-group", key: `tg:${toolBatch[0].id}`, items: [...toolBatch], groupKind: toolBatchKind, latestToolId, latestSubagentId, layoutVariant: sessionExperience === "deep" ? "tool-group-expanded" : "tool-group-collapsed" });
    } else {
      pushToolRow(toolBatch[0]);
    }
    toolBatch = [];
    toolBatchKind = null;
  };
  for (const it of segment.displayItems) {
    if (creationMode && it.kind === "tool" && isCreationGroupableTool(it as ToolItem)) {
      const kind = toolGroupKind(it as ToolItem);
      if (kind) {
        if (toolBatchKind && toolBatchKind !== kind) flushToolBatch();
        toolBatchKind = kind;
        toolBatch.push(it as ToolItem);
        continue;
      }
    }
    if (it.kind !== "tool") {
      flushToolBatch();
      flushRO();
    }
    if (
      !creationMode
      && it.kind === "tool"
      && it.status === "done"
      && !it.fileDiff
      && toolGroupKind(it as ToolItem) === "shell"
    ) {
      flushRO();
      toolBatchKind = "shell";
      toolBatch.push(it as ToolItem);
      continue;
    }
    if (it.kind === "tool") flushToolBatch();
    if (!creationMode && it.kind === "tool" && it.status !== "running" && isBatchedReadOnlyTool(it.name, it.readOnly)) {
      roBatch.push(it as ToolItem);
      continue;
    }
    if (it.kind === "tool") {
      flushToolBatch();
      flushRO();
    }
    switch (it.kind) {
      case "tool":
        pushToolRow(it as ToolItem);
        break;
      case "phase":
        rows.push({ kind: "phase", key: `p:${it.id}`, item: it as PhaseItem, layoutVariant: "static" });
        break;
      case "notice":
        rows.push({ kind: "process-notice", key: `pn:${it.id}`, item: it as NoticeItem, layoutVariant: "static" });
        break;
      case "compaction":
        rows.push({
          kind: "compaction",
          key: `c:${it.id}`,
          item: it as CompactionItem,
          layoutVariant: (it as CompactionItem).pending ? "static" : "compaction-collapsed",
        });
        break;
      case "assistant": {
        const assistant = it as AssistantItem;
        const foldedReply = segment.foldedReplyIds?.has(it.id) === true;
        if (!foldedReply || assistant.reasoning.trim() !== "") {
          rows.push({
            kind: "reasoning",
            key: `r:${it.id}`,
            item: foldedReply ? assistantReasoningOnly(assistant) : assistant,
            segmentKey: segment.key,
            autoFollowActive: segment.foldActive,
            isLatestReasoning: newestReasoningId !== undefined && it.id === newestReasoningId,
            layoutVariant: resolveReasoningLayoutVariant(
              sessionExperience,
              segment.foldActive,
            ) ?? "reasoning-summary",
          });
        }
        if (foldedReply) {
          rows.push({
            kind: "answer",
            key: `a:${it.id}`,
            item: assistant,
            inProcessBlock: true,
            layoutVariant: "text-flow",
          });
        }
        break;
      }
    }
  }
  flushToolBatch();
  flushRO();
  return rows;
}

export interface BuildRowsOptions {
  folds: FoldMap;
  sessionExperience?: SessionExperience;
  /** @deprecated Compatibility for non-production row-model callers. */
  foldPreference?: ProcessFoldPreference;
  /** Default folding policy for segments without a reconciled fold entry. */
  processFoldPolicy?: ProcessFoldPolicy;
  /** Tool-surface inner fold policy; defaults to the store's latest-only default. */
  toolFoldPolicy?: ReasoningExpansionPolicy;
  hasOlderHistory: boolean;
  creationMode: boolean;
  /** Checkpoint-aware turn number for a user item (questionTurnsById). */
  turnForUser: (item: UserItem) => number | undefined;
  /** A checkpoint may make a turn actionable even without assistant text. */
  hasCheckpointForTurn?: (turn: number) => boolean;
  reasoningDisplayMode?: ResolvedReasoningDisplayMode;
  subcallsByParent?: ReadonlyMap<string, readonly ToolItem[]>;
}

function outsideItemRow(item: TurnOutsideItem): TranscriptRowWithLayout {
  switch (item.kind) {
    case "extension": return { kind: "extension", key: `x:${item.id}`, item, layoutVariant: "text-flow" };
    case "compaction": return { kind: "compaction", key: `c:${item.id}`, item, layoutVariant: "static" };
    case "notice": return { kind: "notice", key: `n:${item.id}`, item, layoutVariant: "text-flow" };
    default: return { kind: "answer", key: `a:${item.id}`, item, layoutVariant: "text-flow" };
  }
}

function numericRevision(value: string): number { return Number.parseInt(stableStringHash(value), 36) >>> 0; }

/** Builds stable complete-turn units for windowing and logical anchoring. */
export function buildTranscriptRowBlocks(models: readonly TurnModel[], options: BuildRowsOptions): TimelineBlock[] {
  const reversedBlocks: TimelineBlock[] = [];
  const usedKeys = new Set<string>();
  const usedBlockKeys = new Set<string>();
  const foldExperience = options.sessionExperience
    ?? (options.foldPreference === "expanded" ? "deep" : "standard");
  // The deprecated row-model option represented only the parent process fold.
  // Keep its old geometry expectations for compatibility callers; production
  // Transcript always supplies the canonical sessionExperience.
  const renderExperience = options.sessionExperience ?? "standard";
  const toolFoldPolicy = options.toolFoldPolicy ?? "latest-only";
  // "Newest" is a per-turn fact: latest-only opens the newest item of each
  // kind inside its own turn, never a block from another turn.
  for (let modelIndex = models.length - 1; modelIndex >= 0; modelIndex -= 1) {
    const model = models[modelIndex];
    let newestReasoningId: string | undefined;
    let latestToolId: string | undefined;
    let latestSubagentId: string | undefined;
    for (const segment of model.segments) {
      for (const item of segment.displayItems) {
        if (item.kind === "assistant") {
          const folded = segment.foldedReplyIds?.has(item.id) === true;
          if (!folded || item.reasoning.trim() !== "") newestReasoningId = item.id;
        } else if (item.kind === "tool") {
          latestToolId = item.id;
          if (item.subagentProgress) latestSubagentId = item.id;
        }
      }
    }
    const modelRows: TranscriptRowWithLayout[] = [];
    const user = model.user;
    // Turn numbers come from the checkpoint-aware map, not the raw question
    // index, so rewind targets survive history paging.
    const turn = user ? options.turnForUser(user) : undefined;
    if (user) {
      modelRows.push({ kind: "user", key: userRowKey(user.id), item: user, turn, layoutVariant: "text-flow" });
    }
    for (const segment of model.segments) {
      const defaultOpen = defaultFoldOpen(segment, foldExperience, options.processFoldPolicy ?? "follow-turn");
      const open = options.folds.get(segment.key)?.open ?? defaultOpen;
      const displayItems = new Set(segment.displayItems);
      const outsideItems = new Set<Item>(segment.outsideItems);
      let processRun: Item[] = [];
      let headerAdded = false;
      const flushProcessRun = () => {
        const visible = processRun.filter((item) => displayItems.has(item));
        processRun = [];
        if (visible.length === 0) return;
        if (!headerAdded) {
          modelRows.push({ kind: "process-header", key: `ph:${segment.key}`, segment, open, layoutVariant: "static" });
          headerAdded = true;
        }
        if (open) modelRows.push(...processBodyRows({ ...segment, displayItems: visible }, options.creationMode, renderExperience, toolFoldPolicy, newestReasoningId, latestToolId, latestSubagentId));
      };
      for (const item of segment.orderedItems) {
        if (outsideItems.has(item)) {
          flushProcessRun();
          modelRows.push(outsideItemRow(item as TurnOutsideItem));
        } else {
          processRun.push(item);
        }
      }
      flushProcessRun();
    }
    // The active turn's actions appear only once it settles — mid-turn there is
    // nothing final to copy or rewind to. The row key follows the user item id
    // (turn NUMBERS shift when older history pages prepend; ids don't).
    if (
      !model.isActive &&
      turn != null &&
      (model.actionText.trim() || options.hasCheckpointForTurn?.(turn)) &&
      user
    ) {
      modelRows.push({ kind: "turn-actions", key: `ta:${user.id}`, turn, text: model.actionText, layoutVariant: "static" });
    }
    const duplicateDiscriminator = turnDuplicateDiscriminator(model);
    for (let index = modelRows.length - 1; index >= 0; index -= 1) {
      const row = modelRows[index];
      let key = row.key;
      if (usedKeys.has(key)) {
        const suffix = stableStringHash(`${turnStableIdentity(model)}|${duplicateDiscriminator}|${row.kind}|${row.key}`);
        key = `${row.key}@${suffix}`;
        let duplicate = 2;
        while (usedKeys.has(key)) key = `${row.key}@${suffix}.${duplicate++}`;
        modelRows[index] = { ...row, key };
      }
      usedKeys.add(key);
    }
    const identity = turnStableIdentity(model);
    const baseBlockKey = `turn:${model.user?.id ?? "prelude"}@${stableStringHash(identity)}`;
    let blockKey = baseBlockKey;
    if (usedBlockKeys.has(blockKey)) {
      const suffix = stableStringHash(duplicateDiscriminator);
      blockKey = `${baseBlockKey}@${suffix}`;
      let duplicate = 2;
      while (usedBlockKeys.has(blockKey)) blockKey = `${baseBlockKey}@${suffix}.${duplicate++}`;
    }
    usedBlockKeys.add(blockKey);
    const revisions = modelRows.map((row) => transcriptRowMeasurementVersion(row));
    reversedBlocks.push({
      key: blockKey,
      turn,
      phase: model.isActive ? "active" : "completed",
      rows: modelRows,
      contentRevision: numericRevision(modelRows.map((row, index) => `${row.key}:${revisions[index]}`).join("\u0001")),
      measurementRevision: hashGeometryParts(revisions),
      questionAnchor: user ? userRowKey(user.id) : undefined,
    });
  }
  reversedBlocks.reverse();
  return reversedBlocks;
}

export function buildTranscriptRows(models: readonly TurnModel[], options: BuildRowsOptions): TranscriptRowWithLayout[] {
  const rows = buildTranscriptRowBlocks(models, options).flatMap((block) => block.rows);
  if (options.hasOlderHistory) rows.unshift({ kind: "older-history", key: OLDER_HISTORY_ROW_KEY, layoutVariant: "static" });
  return rows;
}

// ── Measurement / identity helpers ────────────────────────────────────────────

/** Ballpark row heights; the window adapter replaces them with measurements on mount. */
export function estimateTranscriptRowSize(row: TranscriptRow | undefined, contentWidth?: number): number {
  const environment: TranscriptGeometryEnvironment = { contentWidth, typographySignature: "default" };
  return estimateTranscriptRowGeometry(row, environment);
}

/**
 * History-backed items carry ids derived from their backend entry
 * (`he:<entryId>`, tool calls `he:<entryId>:tc<index>`, or a bare toolCallId).
 * Returns the entryId for rows that may carry unresolved lazy-content refs.
 */
export function historyEntryIdForItemId(id: string | undefined): string | undefined {
  if (!id || !id.startsWith("he:")) return undefined;
  return id.slice(3).replace(/:tc\d+$/, "");
}

/** The entry a row can trigger lazy full-content resolution for, if any. */
export function historyEntryIdForRow(row: TranscriptRow): string | undefined {
  switch (row.kind) {
    case "user":
    case "reasoning":
    case "tool":
    case "phase":
    case "process-notice":
    case "compaction":
    case "answer":
    case "notice":
      return historyEntryIdForItemId(row.item.id);
    case "tool-batch":
    case "tool-group":
      return historyEntryIdForItemId(row.items[0]?.id);
    default:
      return undefined;
  }
}
