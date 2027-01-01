import assert from "node:assert/strict";
import React, { act, useState } from "react";
import { createRoot } from "react-dom/client";
import { JSDOM } from "jsdom";
import { SessionExperienceSettings } from "../components/SessionExperienceSettings";
import { LocaleProvider } from "../lib/i18n";
import { getSessionExperience } from "../lib/sessionExperience";
import { getFoldExpansionPolicy } from "../lib/reasoningExpansionPolicy";
import { getProcessFoldPolicy } from "../lib/processFoldPolicy";
import { getShortReplyFold } from "../lib/shortReplyFoldPreference";
import type { SettingsView } from "../lib/types";

const dom = new JSDOM("<div id='root'></div>", { url: "http://localhost" });
Object.assign(globalThis, { window: dom.window, document: dom.window.document, localStorage: dom.window.localStorage,
  CustomEvent: dom.window.CustomEvent, IS_REACT_ACT_ENVIRONMENT: true });
let backend: SettingsView = { sessionExperience: "standard" } as SettingsView;
let release!: () => void;
let failed = false;
const writes: string[] = [];
Object.assign(window, { go: { main: { App: { SetSessionExperience: async (mode: string) => {
  writes.push(mode);
  await new Promise<void>(resolve => { release = resolve; });
  if (failed) throw new Error("write failed");
  backend = { ...backend, sessionExperience: mode as "deep" | "standard" };
} } } } });
let completion: Promise<boolean>;
let reload!: () => void;
function SettingsHost() {
  const [snapshot, setSnapshot] = useState(backend);
  const [busy, setBusy] = useState(false);
  reload = () => setSnapshot({ ...backend });
  // Exercise the component's shared apply/reload boundary, not a guessed rollback.
  const apply = (write: () => Promise<unknown>) => {
    setBusy(true);
    completion = (async () => {
      try { await write(); return true; } catch { return false; }
      finally { reload(); setBusy(false); }
    })();
    return completion;
  };
  return <SessionExperienceSettings snapshot={snapshot} busy={busy} apply={apply} />;
}
const root = createRoot(document.getElementById("root")!);
const buttons = () => [...document.querySelectorAll<HTMLButtonElement>("[role=radio]")];
try {
  await act(async () => root.render(<LocaleProvider><SettingsHost /></LocaleProvider>));
  assert.equal(buttons().length, 15,
    "standard/deep (2), thinking/tool/subagent folds (3 x 3) and process-fold policies (4)");
  assert.equal(buttons()[0].getAttribute("aria-checked"), "true");
  await act(async () => buttons()[1].click());
  assert.equal(getSessionExperience(), "deep");
  assert.ok(buttons().every(button => button.disabled), "busy state disables all controls while the write is pending");
  await act(async () => { release(); await completion; });
  assert.equal(buttons()[1].getAttribute("aria-checked"), "true");
  assert.equal(buttons().filter(button => !button.disabled).length, 2, "Deep leaves only the session experience buttons enabled");

  failed = true;
  await act(async () => buttons()[0].click());
  assert.equal(getSessionExperience(), "standard");
  await act(async () => { release(); await completion; });
  assert.equal(getSessionExperience(), "deep", "failed write reloads even when backend returns the same previous value");
  assert.equal(buttons()[1].getAttribute("aria-checked"), "true");
  assert.deepEqual(writes, ["deep", "standard"]);

  // Deep keeps all three inner surfaces at their defaults and disables their controls.
  assert.equal(getFoldExpansionPolicy("thinking"), "latest-only");
  assert.equal(getFoldExpansionPolicy("tool"), "latest-only");
  assert.equal(getFoldExpansionPolicy("subagent"), "latest-only");
  assert.equal(buttons()[3].getAttribute("aria-checked"), "true", "thinking latest-only is the default");
  assert.equal(buttons()[6].getAttribute("aria-checked"), "true", "tool latest-only is the default");
  assert.equal(buttons()[9].getAttribute("aria-checked"), "true", "subagent latest-only is the default");
  assert.equal(getProcessFoldPolicy(), "follow-turn");
  assert.equal(buttons()[13].getAttribute("aria-checked"), "true", "follow-turn stays the process default");
  assert.ok(buttons().slice(2).every(button => button.disabled), "Deep disables both inner and process fold controls");
  assert.equal(document.querySelector<HTMLInputElement>("input[type=checkbox]")?.disabled, true, "Deep disables short-reply filtering");
  assert.equal(document.querySelector<HTMLInputElement>("input[type=range]")?.disabled, true, "Deep disables the threshold slider");

  backend = { ...backend, sessionExperience: undefined };
  await act(async () => reload());
  assert.equal(getSessionExperience(), "standard");
  assert.equal(buttons()[0].getAttribute("aria-checked"), "true");

  // The three inner fold surfaces are independent local preferences.
  await act(async () => buttons()[2].click());
  assert.equal(getFoldExpansionPolicy("thinking"), "all-collapsed");
  assert.equal(getFoldExpansionPolicy("tool"), "latest-only", "thinking choice leaves tool folding untouched");
  assert.equal(getFoldExpansionPolicy("subagent"), "latest-only", "thinking choice leaves subagent folding untouched");
  assert.equal(buttons()[2].getAttribute("aria-checked"), "true");
  await act(async () => buttons()[3].click());
  assert.equal(getFoldExpansionPolicy("thinking"), "latest-only");
  await act(async () => buttons()[4].click());
  assert.equal(getFoldExpansionPolicy("thinking"), "all-expanded");
  assert.equal(buttons()[4].getAttribute("aria-checked"), "true");

  await act(async () => buttons()[5].click());
  assert.equal(getFoldExpansionPolicy("tool"), "all-collapsed");
  assert.equal(getFoldExpansionPolicy("subagent"), "latest-only");
  await act(async () => buttons()[6].click());
  assert.equal(getFoldExpansionPolicy("tool"), "latest-only");
  await act(async () => buttons()[7].click());
  assert.equal(getFoldExpansionPolicy("tool"), "all-expanded");

  await act(async () => buttons()[8].click());
  assert.equal(getFoldExpansionPolicy("subagent"), "all-collapsed");
  assert.equal(buttons()[8].getAttribute("aria-checked"), "true");
  await act(async () => buttons()[9].click());
  assert.equal(getFoldExpansionPolicy("subagent"), "latest-only");
  await act(async () => buttons()[10].click());
  assert.equal(getFoldExpansionPolicy("subagent"), "all-expanded");

  // Process folding follows the same shape: a local four-mode policy that
  // never widens the backend contract either.
  await act(async () => buttons()[11].click());
  assert.equal(getProcessFoldPolicy(), "collapsed");
  assert.equal(buttons()[11].getAttribute("aria-checked"), "true");
  await act(async () => buttons()[12].click());
  assert.equal(getProcessFoldPolicy(), "active-only");
  assert.equal(buttons()[12].getAttribute("aria-checked"), "true");
  await act(async () => buttons()[14].click());
  assert.equal(getProcessFoldPolicy(), "always-expanded");
  assert.equal(buttons()[14].getAttribute("aria-checked"), "true");
  await act(async () => buttons()[13].click());
  assert.equal(getProcessFoldPolicy(), "follow-turn");
  assert.equal(buttons()[13].getAttribute("aria-checked"), "true");

  // Short-reply filtering is a local preference too: enabled by default, threshold 240 columns.
  const checkbox = document.querySelector<HTMLInputElement>("input[type=checkbox]")!;
  const slider = document.querySelector<HTMLInputElement>("input[type=range]")!;
  assert.equal(getShortReplyFold().enabled, true, "short-reply filtering starts enabled");
  assert.equal(getShortReplyFold().width, 240, "threshold defaults to 240 columns");
  assert.equal(checkbox.checked, true);
  assert.equal(slider.value, "240");
  await act(async () => checkbox.click());
  assert.equal(getShortReplyFold().enabled, false);
  await act(async () => checkbox.click());
  assert.equal(getShortReplyFold().enabled, true);
  const valueLabel = document.querySelector(".settings-fold-filter__value")?.textContent ?? "";
  assert.ok(valueLabel.includes("240"), "threshold value is shown next to the slider");

  assert.deepEqual(writes, ["deep", "standard"], "local fold preferences never reach the backend");
  assert.equal(buttons()[0].tabIndex, 0, "both segment buttons remain keyboard reachable");
  assert.equal(buttons()[1].tabIndex, 0);
  assert.equal(buttons()[11].disabled, false, "leaving Deep re-enables the fold policy choice");
  assert.equal(buttons()[2].disabled, false, "leaving Deep re-enables the inner policy choices");
  console.log("session experience controls: success, failure snapshot, busy state, legacy backend, three independent inner folds, process policy, short-reply filter and keyboard reachability passed");
} finally { await act(async () => root.unmount()); dom.window.close(); }
