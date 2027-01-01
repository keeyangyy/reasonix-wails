// UI integration for short-reply folding: a short intermediate answer is an
// in-block message of the single process fold, while the final answer stays
// outside it.

import { createTranscriptHarness } from "./transcript-dom-harness";
import type { Item } from "../lib/useController";

let passed = 0;
let failed = 0;
function ok(value: unknown, label: string) {
  if (value) { process.stdout.write(`  PASS  ${label}\n`); passed += 1; }
  else { process.stdout.write(`  FAIL  ${label}\n`); failed += 1; }
}

console.log("\nshort reply fold ui");

const harness = await createTranscriptHarness({
  storage: {
    "reasonix-short-reply-filter": "1",
    // No threshold key: a fresh install must keep the 240-column default
    // rather than clamping the absent key (Number(null)) down to 30.
  },
});
const { container } = harness;
const { getShortReplyFold } = await harness.loadModule<{
  getShortReplyFold: () => { enabled: boolean; width: number };
}>("/src/lib/shortReplyFoldPreference.ts");
ok(getShortReplyFold().width === 240, "an absent threshold key keeps the 240-column default");
const items: Item[] = [
  { kind: "user", id: "u1", text: "inspect" },
  { kind: "assistant", id: "a1", text: "short mid reply", reasoning: "quick thought", streaming: false },
  { kind: "tool", id: "t1", name: "read_file", args: "{}", status: "done", readOnly: true, durationMs: 400 },
  { kind: "assistant", id: "a2", text: "final answer", reasoning: "", streaming: false },
];

try {
  await harness.render(items, { running: false });
  ok(container.querySelectorAll(".turn-collapse").length === 1, "short reply does not create a second process fold");
  ok(!container.textContent?.includes("short mid reply"), "closed process fold hides the folded short reply");
  ok(container.textContent?.includes("final answer"), "final answer stays visible outside the fold");

  const { act } = await import("react");
  const header = container.querySelector<HTMLButtonElement>(".turn-collapse .reasoning__head");
  await act(async () => { header?.click(); });
  await harness.flush();
  const text = container.textContent ?? "";
  ok(text.includes("quick thought"), "expanded process fold shows the folded reply's reasoning");
  ok(text.includes("short mid reply"), "expanded process fold shows the folded reply as a message");
  ok(text.includes("final answer"), "final answer remains visible after expanding");
  ok(text.indexOf("short mid reply") < text.indexOf("final answer"), "folded reply renders before the final answer");
  const foldedMessage = Array.from(container.querySelectorAll(".msg")).find((node) => node.textContent?.includes("short mid reply"));
  const finalMessage = Array.from(container.querySelectorAll(".msg")).find((node) => node.textContent?.includes("final answer"));
  ok(Boolean(foldedMessage?.closest(".turn-collapse__body")), "folded reply renders inside the process fold body");
  ok(Boolean(finalMessage) && !finalMessage?.closest(".turn-collapse__body"), "final answer stays outside the process fold body");

  // Deep ignores every local fold preference: the short-reply filter is inert there.
  const { applySessionExperience } = await harness.loadModule<{
    applySessionExperience: (value: "standard" | "deep") => void;
  }>("/src/lib/sessionExperience.ts");
  await act(async () => { applySessionExperience("deep"); });
  await harness.render(items, { running: false });
  await harness.flush();
  const deepMessage = Array.from(container.querySelectorAll(".msg")).find((node) => node.textContent?.includes("short mid reply"));
  ok(Boolean(deepMessage) && !deepMessage?.closest(".turn-collapse__body"), "deep experience does not fold the short intermediate reply");
} finally {
  await harness.unmount();
  await harness.close();
}

console.log(`\n${passed} passed, ${failed} failed`);
if (failed > 0) process.exit(1);
