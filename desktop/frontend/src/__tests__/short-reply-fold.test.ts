// Short-reply filtering merges a short non-final assistant reply into the
// surrounding process segment as an in-block answer row, while final replies
// and over-threshold replies stay outside the process fold.

import {
  buildTranscriptRows,
  buildTurnModels,
  EMPTY_FOLDS,
  NO_LIVE,
  partitionTurnItems,
  replyDisplayWidth,
} from "../lib/transcriptRows";
import type { Item } from "../lib/useController";

let passed = 0;
let failed = 0;
function ok(value: unknown, label: string) {
  if (value) { process.stdout.write(`  PASS  ${label}\n`); passed += 1; }
  else { process.stdout.write(`  FAIL  ${label}\n`); failed += 1; }
}

console.log("\nshort-reply fold");

const shortMid = "我先确认这两套目录。";
const longMid = "我再核对一下这两个目录里的文件归属：Wails 的会话与归档都在 wails 子树下，Studio 的会话仍在共享根下；"
  + "还要确认统计和归档有没有各自分开。另外要再确认旧版共享目录里剩下的文件哪些是 Studio 还在使用的，"
  + "哪些只是 Wails 迁走后的旧副本，避免误删影响 Studio 的数据。这段中间回复故意写长一点，用来超过短回复阈值。";

function items(midText: string): Item[] {
  return [
    { kind: "user", id: "u1", text: "check" },
    { kind: "assistant", id: "a1", text: "", reasoning: "first thought", streaming: false },
    { kind: "tool", id: "t1", name: "bash", args: "{}", readOnly: false, status: "done", durationMs: 10 },
    { kind: "assistant", id: "a2", text: midText, reasoning: "", streaming: false },
    { kind: "tool", id: "t2", name: "bash", args: "{}", readOnly: false, status: "done", durationMs: 10 },
    { kind: "assistant", id: "a3", text: "final answer", reasoning: "", streaming: false },
  ];
}

// Display width counts wide CJK characters as two columns.
ok(replyDisplayWidth("abc") === 3, "ASCII text counts one column per character");
ok(replyDisplayWidth("你好") === 4, "CJK characters count two columns each");
const threshold = Math.max(replyDisplayWidth(shortMid) + 2, 240);
ok(replyDisplayWidth(longMid) > threshold, "fixture long reply exceeds the threshold");

// Short mid reply folds into the same segment as the surrounding process; final stays out.
{
  const parts = partitionTurnItems(items(shortMid), NO_LIVE, { enabled: true, width: threshold });
  ok(parts.length === 1, "short mid reply does not split the process into two segments");
  ok(parts[0].foldedReplyIds.has("a2"), "short mid reply is marked as folded");
  ok(!parts[0].foldedReplyIds.has("a3"), "final reply is never marked as folded");
  ok(parts[0].outsideItems.length === 1 && parts[0].outsideItems[0].id === "a3", "only the final reply stays outside the process");
  ok(parts[0].processItems.some((item) => item.id === "a2"), "the short mid reply joins the process block items");
}

// Disabled filter keeps the reply outside and splits segments as before.
{
  const parts = partitionTurnItems(items(shortMid), NO_LIVE, { enabled: false, width: threshold });
  ok(parts.length === 2, "disabled short-reply filter keeps the old two-segment split");
  ok(!parts.some((part) => part.foldedReplyIds.has("a2")), "disabled filter folds nothing");
  ok(parts[0].outsideItems.some((item) => item.id === "a2"), "short mid reply stays outside when filtering is off");
}

// Over-threshold reply is not folded.
{
  const parts = partitionTurnItems(items(longMid), NO_LIVE, { enabled: true, width: threshold });
  ok(parts.length === 2, "over-threshold reply is not folded and splits the process");
  ok(!parts.some((part) => part.foldedReplyIds.has("a2")), "over-threshold reply is not marked folded");
  ok(parts[0].outsideItems.some((item) => item.id === "a2"), "over-threshold reply stays outside");
}

// Boundary: equal to the threshold folds; one column over does not.
{
  const exact = "x".repeat(40);
  const foldAt = partitionTurnItems(items(exact), NO_LIVE, { enabled: true, width: 40 });
  ok(foldAt[0].foldedReplyIds.has("a2"), "reply exactly at the threshold folds");
  const oneOver = partitionTurnItems(items(exact), NO_LIVE, { enabled: true, width: 39 });
  ok(!oneOver.some((part) => part.foldedReplyIds.has("a2")), "reply one column over the threshold does not fold");
}

// A turn with only a final reply never folds it.
{
  const onlyFinal: Item[] = [
    { kind: "user", id: "u1", text: "q" },
    { kind: "assistant", id: "a1", text: "ok", reasoning: "", streaming: false },
  ];
  const parts = partitionTurnItems(onlyFinal, NO_LIVE, { enabled: true, width: 480 });
  ok(parts.length === 1 && !parts[0].foldedReplyIds.has("a1"), "a single final reply is not folded");
  ok(parts[0].outsideItems.length === 1 && parts[0].outsideItems[0].id === "a1", "a single final reply stays outside");
}

// A trailing notice after the final reply does not make that reply intermediate.
{
  const finalWithNotice: Item[] = [
    { kind: "user", id: "u1", text: "q" },
    { kind: "assistant", id: "a1", text: "done", reasoning: "", streaming: false },
    { kind: "notice", id: "n1", level: "info", text: "saved" },
  ];
  const parts = partitionTurnItems(finalWithNotice, NO_LIVE, { enabled: true, width: 480 });
  ok(!parts.some((part) => part.foldedReplyIds.has("a1")), "a trailing notice does not turn the final reply into a folded intermediate reply");
  ok(parts[0].outsideItems.some((item) => item.id === "a1"), "final reply followed by a notice stays outside");
}

// A trailing compaction card after the final reply does not make that reply
// intermediate: manual /compact appends a lifecycle card after a settled answer.
{
  const finalWithCompaction: Item[] = [
    { kind: "user", id: "u1", text: "q" },
    { kind: "assistant", id: "a1", text: "Done.", reasoning: "", streaming: false },
    { kind: "compaction", id: "c1", pending: true, trigger: "manual", messages: 0, summary: "", archive: "" },
  ];
  const parts = partitionTurnItems(finalWithCompaction, NO_LIVE, { enabled: true, width: 480 });
  ok(!parts.some((part) => part.foldedReplyIds.has("a1")), "a trailing compaction does not turn the final reply into a folded intermediate reply");
  ok(parts.some((part) => part.outsideItems.some((item) => item.id === "a1")), "final reply followed by compaction stays outside the fold");
  const models = buildTurnModels(finalWithCompaction, NO_LIVE, false, false, { enabled: true, width: 480 });
  const rows = buildTranscriptRows(models, {
    folds: EMPTY_FOLDS,
    sessionExperience: "standard",
    processFoldPolicy: "collapsed",
    hasOlderHistory: false,
    creationMode: false,
    turnForUser: () => 1,
  });
  ok(rows.some((row) => row.kind === "answer" && row.key === "a:a1"), "rows keep the final reply answer with filtering enabled");
  ok(rows.some((row) => row.kind === "compaction"), "rows keep the trailing compaction card");
}

// A trailing extension card after the final reply does not make that reply
// intermediate: plugin surfaces are visible cards, not later work.
{
  const finalWithExtension: Item[] = [
    { kind: "user", id: "u1", text: "q" },
    { kind: "assistant", id: "a1", text: "Done.", reasoning: "", streaming: false },
    { kind: "extension", id: "x1", surfaceKey: "p:s", pluginId: "p", surfaceId: "s", card: {} },
  ];
  const parts = partitionTurnItems(finalWithExtension, NO_LIVE, { enabled: true, width: 480 });
  ok(!parts.some((part) => part.foldedReplyIds.has("a1")), "a trailing extension card does not turn the final reply into a folded intermediate reply");
  ok(parts.some((part) => part.outsideItems.some((item) => item.id === "a1")), "final reply followed by an extension card stays outside the fold");
}

// Row model: folded reply renders as an answer row inside the open process block,
// final reply renders as its own outside answer row, and the block has one header.
{
  const models = buildTurnModels(items(shortMid), NO_LIVE, false, false, { enabled: true, width: threshold });
  ok(models.length === 1, "turn model keeps one turn");
  ok(models[0].segments.length === 1, "turn model keeps one process segment");
  ok(models[0].segments[0].foldedReplyIds?.has("a2") === true, "segment carries the folded reply id");
  const rows = buildTranscriptRows(models, {
    folds: EMPTY_FOLDS,
    sessionExperience: "standard",
    processFoldPolicy: "always-expanded",
    hasOlderHistory: false,
    creationMode: false,
    turnForUser: () => 1,
  });
  const kinds = rows.map((row) => row.kind);
  ok(kinds.filter((kind) => kind === "process-header").length === 1, "folded reply does not add a second process block header");
  const answers = rows.filter((row) => row.kind === "answer");
  ok(answers.length === 2, "both the folded reply and the final reply render as answer rows");
  ok(answers[0].key === "a:a2" && answers[1].key === "a:a3", "folded reply comes before the final reply in row order");
  const toolRowsAfterMid = rows.findIndex((row) => row.kind === "tool" && row.item.id === "t2");
  const midAnswerIndex = rows.findIndex((row) => row.kind === "answer" && row.key === "a:a2");
  ok(midAnswerIndex >= 0 && toolRowsAfterMid > midAnswerIndex, "the process after the folded reply stays in the same open block");
}

// Folded reply with reasoning produces both a reasoning row and an answer row.
{
  const withReasoning: Item[] = [
    { kind: "user", id: "u1", text: "q" },
    { kind: "assistant", id: "a1", text: "", reasoning: "first", streaming: false },
    { kind: "tool", id: "t1", name: "bash", args: "{}", readOnly: false, status: "done" },
    { kind: "assistant", id: "a2", text: "mid", reasoning: "second", streaming: false },
    { kind: "tool", id: "t2", name: "bash", args: "{}", readOnly: false, status: "done" },
    { kind: "assistant", id: "a3", text: "done", reasoning: "", streaming: false },
  ];
  const models = buildTurnModels(withReasoning, NO_LIVE, false, false, { enabled: true, width: threshold });
  const rows = buildTranscriptRows(models, {
    folds: EMPTY_FOLDS,
    sessionExperience: "standard",
    processFoldPolicy: "always-expanded",
    hasOlderHistory: false,
    creationMode: false,
    turnForUser: () => 1,
  });
  ok(rows.some((row) => row.kind === "reasoning" && row.key === "r:a2"), "folded reply keeps its reasoning row");
  ok(rows.some((row) => row.kind === "answer" && row.key === "a:a2"), "folded reply also renders an in-block answer row");
}

console.log(`\n${passed} passed, ${failed} failed`);
if (failed > 0) process.exit(1);
