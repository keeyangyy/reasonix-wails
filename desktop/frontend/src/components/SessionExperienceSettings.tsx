import { useEffect, useState, type ReactNode } from "react";
import { Bot, Brain, FoldVertical, PanelBottom, Wrench } from "lucide-react";
import { app } from "../lib/bridge";
import { useT } from "../lib/i18n";
import { useCommittedCommand } from "../lib/useCommittedCommand";
import { applySessionExperience, getSessionExperience, type SessionExperience } from "../lib/sessionExperience";
import { getProcessFoldPolicy, setProcessFoldPolicy, type ProcessFoldPolicy } from "../lib/processFoldPolicy";
import {
  FOLD_EXPANSION_POLICIES,
  getFoldExpansionPolicy,
  setFoldExpansionPolicy,
  type FoldSurface,
  type ReasoningExpansionPolicy,
} from "../lib/reasoningExpansionPolicy";
import {
  getShortReplyFold,
  setShortReplyFoldFilter,
  setShortReplyFoldWidth,
  SHORT_REPLY_WIDTH_MAX,
  SHORT_REPLY_WIDTH_MIN,
  SHORT_REPLY_WIDTH_STEP,
  type ShortReplyFold,
} from "../lib/shortReplyFoldPreference";
import { hydrateReasoningDisplayMode } from "../lib/reasoningDisplayPreference";
import type { SettingsView } from "../lib/types";
import { SettingsField, SettingsSection } from "./SettingsForm";
import { SettingsOptions } from "./SettingsOptions";

type Props = {
  snapshot: SettingsView;
  busy: boolean;
  apply: (write: () => Promise<unknown>) => Promise<boolean>;
};

const PROCESS_FOLD_POLICIES = ["collapsed", "active-only", "follow-turn", "always-expanded"] as const;
const PROCESS_FOLD_POLICY_LABEL_KEYS: Record<ProcessFoldPolicy,
  "settings.processFoldPolicy.collapsed" | "settings.processFoldPolicy.activeOnly" | "settings.processFoldPolicy.followTurn" | "settings.processFoldPolicy.alwaysExpanded"> = {
  collapsed: "settings.processFoldPolicy.collapsed",
  "active-only": "settings.processFoldPolicy.activeOnly",
  "follow-turn": "settings.processFoldPolicy.followTurn",
  "always-expanded": "settings.processFoldPolicy.alwaysExpanded",
};
const FOLD_POLICY_LABEL_KEYS: Record<ReasoningExpansionPolicy,
  "settings.defaultCollapsed.collapsed" | "settings.defaultCollapsed.latestOnly" | "settings.defaultCollapsed.expanded"> = {
  "all-collapsed": "settings.defaultCollapsed.collapsed",
  "latest-only": "settings.defaultCollapsed.latestOnly",
  "all-expanded": "settings.defaultCollapsed.expanded",
};

const INNER_FOLDS: ReadonlyArray<{
  surface: FoldSurface;
  labelKey: "settings.thinkingFold" | "settings.toolFold" | "settings.subagentFold";
  icon: ReactNode;
}> = [
  { surface: "thinking", labelKey: "settings.thinkingFold", icon: <Brain size={18} /> },
  { surface: "tool", labelKey: "settings.toolFold", icon: <Wrench size={18} /> },
  { surface: "subagent", labelKey: "settings.subagentFold", icon: <Bot size={18} /> },
];

export function SessionExperienceSettings({ snapshot, busy, apply }: Props) {
  const t = useT();
  const [mode, setMode] = useState<SessionExperience>(getSessionExperience);
  const [innerPolicies, setInnerPolicies] = useState<Record<FoldSurface, ReasoningExpansionPolicy>>(() => ({
    thinking: getFoldExpansionPolicy("thinking"),
    tool: getFoldExpansionPolicy("tool"),
    subagent: getFoldExpansionPolicy("subagent"),
  }));
  const [foldPolicy, setFoldPolicy] = useState<ProcessFoldPolicy>(getProcessFoldPolicy);
  const [shortReplyFold, setShortReplyFold] = useState<ShortReplyFold>(getShortReplyFold);
  const present = useCommittedCommand((next: SessionExperience) => {
    setMode(next);
    applySessionExperience(next);
    hydrateReasoningDisplayMode(next === "deep" ? "expanded" : "auto", next === "deep");
  });
  // Snapshot identity matters: a failed write may reload the same backend value.
  useEffect(() => { present(snapshot.sessionExperience === "deep" ? "deep" : "standard"); }, [snapshot, present]);
  const save = useCommittedCommand(async (next: SessionExperience) => {
    present(next);
    // The shared Settings apply/reload path owns both success and failure.
    await apply(() => app.SetSessionExperience(next));
  });
  const deep = mode === "deep";
  return <SettingsSection title={t("settings.general.sectionConversation")} description={t("settings.sessionExperienceHint")}>
    <SettingsField label={t("settings.sessionExperience")} hint={deep ? t("settings.sessionExperience.deepHint") : t("settings.sessionExperience.standardHint")} icon={<PanelBottom size={18} />}>
      <SettingsOptions layout="field" className="set-seg" role="radiogroup" aria-label={t("settings.sessionExperience")}>
        {(["standard", "deep"] as const).map(value => <button key={value} type="button"
          className={`set-seg__btn${mode === value ? " set-seg__btn--on" : ""}`} role="radio"
          aria-checked={mode === value} disabled={busy} onClick={() => void save(value)}>
          {t(`settings.sessionExperience.${value}`)}
        </button>)}
      </SettingsOptions>
    </SettingsField>

    <div className="settings-fold-group" role="group" aria-label={t("settings.foldInnerGroup")}>
      <div className="settings-fold-group__title">{t("settings.foldInnerGroup")}</div>
      <div className="settings-fold-group__hint">{t("settings.foldInnerGroupHint")}</div>
      {INNER_FOLDS.map(({ surface, labelKey, icon }) => {
        const policy = innerPolicies[surface];
        return <SettingsField
          key={surface}
          label={t(labelKey)}
          hint={deep ? t("settings.defaultCollapsed.deepHint") : t("settings.foldPolicyHint")}
          icon={icon}
        >
          <SettingsOptions layout="field" className="set-seg" role="radiogroup" aria-label={t(labelKey)}>
            {FOLD_EXPANSION_POLICIES.map(value => <button key={value} type="button"
              className={`set-seg__btn${policy === value ? " set-seg__btn--on" : ""}`} role="radio"
              aria-checked={policy === value} disabled={busy || deep}
              onClick={() => {
                setInnerPolicies(current => ({ ...current, [surface]: value }));
                setFoldExpansionPolicy(surface, value);
              }}>
              {t(FOLD_POLICY_LABEL_KEYS[value])}
            </button>)}
          </SettingsOptions>
        </SettingsField>;
      })}
    </div>

    <div className="settings-fold-group" role="group" aria-label={t("settings.foldOuterGroup")}>
      <div className="settings-fold-group__title">{t("settings.foldOuterGroup")}</div>
      <div className="settings-fold-group__hint">{t("settings.foldOuterGroupHint")}</div>
      <SettingsField
        label={t("settings.processFoldPolicy")}
        hint={deep ? t("settings.processFoldPolicy.deepHint") : t("settings.processFoldPolicyHint")}
        icon={<FoldVertical size={18} />}
      >
        <SettingsOptions layout="field" className="set-seg" role="radiogroup" aria-label={t("settings.processFoldPolicy")}>
          {PROCESS_FOLD_POLICIES.map(value => <button key={value} type="button"
            className={`set-seg__btn${foldPolicy === value ? " set-seg__btn--on" : ""}`} role="radio"
            aria-checked={foldPolicy === value} disabled={busy || deep}
            onClick={() => { setFoldPolicy(value); setProcessFoldPolicy(value); }}>
            {t(PROCESS_FOLD_POLICY_LABEL_KEYS[value])}
          </button>)}
        </SettingsOptions>
      </SettingsField>
      <SettingsField
        label={t("settings.shortReplyFilter")}
        hint={deep ? t("settings.defaultCollapsed.deepHint") : t("settings.shortReplyFilterHint")}
        icon={<PanelBottom size={18} />}
      >
        <div className="settings-fold-filter">
          <label className="settings-fold-filter__toggle">
            <input type="checkbox" checked={shortReplyFold.enabled} disabled={busy || deep}
              onChange={(event) => {
                const enabled = event.target.checked;
                setShortReplyFold(current => ({ ...current, enabled }));
                setShortReplyFoldFilter(enabled);
              }} />
            <span>{t("settings.shortReplyFilter.toggle")}</span>
          </label>
          <div className="settings-fold-filter__range">
            <input type="range"
              min={SHORT_REPLY_WIDTH_MIN} max={SHORT_REPLY_WIDTH_MAX} step={SHORT_REPLY_WIDTH_STEP}
              value={shortReplyFold.width} disabled={busy || deep}
              aria-label={t("settings.shortReplyFilter.threshold")}
              onChange={(event) => {
                const width = Number(event.target.value);
                setShortReplyFold(current => ({ ...current, width }));
                setShortReplyFoldWidth(width);
              }} />
            <span className="settings-fold-filter__value">{t("settings.shortReplyFilter.value", { n: shortReplyFold.width })}</span>
          </div>
        </div>
      </SettingsField>
    </div>
  </SettingsSection>;
}
