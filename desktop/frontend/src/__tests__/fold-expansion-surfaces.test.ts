import {
  getFoldExpansionPolicy,
  getReasoningExpansionPolicy,
  setFoldExpansionPolicy,
  setReasoningExpansionPolicy,
} from "../lib/reasoningExpansionPolicy";
import {
  getShortReplyFold,
  setShortReplyFoldFilter,
  setShortReplyFoldWidth,
} from "../lib/shortReplyFoldPreference";

let passed = 0;
let failed = 0;
function ok(value: unknown, label: string) {
  if (value) { process.stdout.write(`  PASS  ${label}\n`); passed += 1; }
  else { process.stdout.write(`  FAIL  ${label}\n`); failed += 1; }
}

console.log("\nfold expansion surfaces and short-reply preferences");

// Each inner surface is independent.
setFoldExpansionPolicy("thinking", "all-collapsed");
ok(getFoldExpansionPolicy("thinking") === "all-collapsed", "thinking policy updates independently");
ok(getFoldExpansionPolicy("tool") === "latest-only", "tool policy keeps its own default");
ok(getFoldExpansionPolicy("subagent") === "latest-only", "subagent policy keeps its own default");

setFoldExpansionPolicy("tool", "all-expanded");
setFoldExpansionPolicy("subagent", "all-collapsed");
ok(getFoldExpansionPolicy("thinking") === "all-collapsed", "tool/subagent changes leave thinking untouched");
ok(getFoldExpansionPolicy("tool") === "all-expanded", "tool policy stores all-expanded");
ok(getFoldExpansionPolicy("subagent") === "all-collapsed", "subagent policy stores all-collapsed");

// Legacy single-policy API writes all three surfaces and reads thinking.
setReasoningExpansionPolicy("all-expanded");
ok(getReasoningExpansionPolicy() === "all-expanded", "legacy getter reads the thinking surface");
ok(getFoldExpansionPolicy("tool") === "all-expanded" && getFoldExpansionPolicy("subagent") === "all-expanded",
  "legacy setter applies to all three inner surfaces");

// Short-reply preferences: enabled by default with a 240-column threshold; values clamp and step by 10.
ok(getShortReplyFold().enabled === true, "short-reply filtering starts enabled");
ok(getShortReplyFold().width === 240, "threshold starts at 240 columns");
setShortReplyFoldWidth(1000);
ok(getShortReplyFold().width === 480, "threshold clamps at 480 columns");
setShortReplyFoldWidth(1);
ok(getShortReplyFold().width === 30, "threshold clamps at 30 columns");
setShortReplyFoldWidth(333);
ok(getShortReplyFold().width === 330, "threshold snaps to the 10-column step");
setShortReplyFoldFilter(false);
ok(getShortReplyFold().enabled === false, "enabled flag can be turned off");
setShortReplyFoldFilter(true);
ok(getShortReplyFold().enabled === true, "enabled flag can be turned back on");

console.log(`\n${passed} passed, ${failed} failed`);
if (failed > 0) process.exit(1);
