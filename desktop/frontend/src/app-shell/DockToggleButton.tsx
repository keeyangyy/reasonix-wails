import { Tooltip } from "../components/Tooltip";
import type { Translator } from "../lib/i18n";
import { PanelToggleButton } from "./PanelToggleButton";

// Dock collapse/expand toggle. Rendered in the topic bar actions row for every
// layout that hides AppChrome (workbench and creation) so both panel toggles
// share one placement, appearance and press-feedback contract.
export function DockToggleButton({ renderable, t, onToggle }: { renderable: boolean; t: Translator; onToggle: () => void }) {
  return (
    <Tooltip label={renderable ? t("rightDock.collapse") : t("rightDock.expand")}>
      <PanelToggleButton
        side="right"
        baseClassName="topicbar__chrome-btn"
        label={renderable ? t("rightDock.collapse") : t("rightDock.expand")}
        expanded={renderable}
        highlight={renderable}
        tooltip={false}
        extraClassName="topicbar__chrome-btn--workspace"
        onToggle={onToggle}
      />
    </Tooltip>
  );
}
