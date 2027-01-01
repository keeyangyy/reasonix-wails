import { useEffect, useRef, useState, type ReactNode } from "react";
import { PanelLeft, PanelRight } from "lucide-react";
import { Tooltip } from "../components/Tooltip";

const PRESS_FEEDBACK_MS = 260;

type PanelToggleButtonProps = {
  side: "left" | "right";
  /** Layout placement class; modifiers (`--left/--right/--active/--pressed/--blocked`) hang off it. */
  baseClassName: string;
  label: string;
  expanded: boolean;
  highlight?: boolean;
  blocked?: boolean;
  pressed?: boolean;
  tooltip?: boolean;
  icon?: ReactNode;
  title?: string;
  extraClassName?: string;
  onToggle?: () => void;
};

// One toggle affordance for every layout: the host only supplies the placement
// class; press feedback, disabled state, aria wiring and icons stay identical
// on the left and right edges.
export function PanelToggleButton({
  side,
  baseClassName,
  label,
  expanded,
  highlight = false,
  blocked = false,
  pressed = false,
  tooltip = true,
  icon,
  title,
  extraClassName,
  onToggle,
}: PanelToggleButtonProps) {
  const [pulse, setPulse] = useState(false);
  const pulseTimerRef = useRef<number | null>(null);
  useEffect(() => () => {
    if (pulseTimerRef.current !== null) window.clearTimeout(pulseTimerRef.current);
  }, []);

  const handleClick = () => {
    if (blocked) return;
    setPulse(true);
    if (pulseTimerRef.current !== null) window.clearTimeout(pulseTimerRef.current);
    pulseTimerRef.current = window.setTimeout(() => {
      pulseTimerRef.current = null;
      setPulse(false);
    }, PRESS_FEEDBACK_MS);
    onToggle?.();
  };

  const className = [
    baseClassName,
    `${baseClassName}--${side}`,
    highlight ? `${baseClassName}--active` : "",
    pressed || pulse ? `${baseClassName}--pressed` : "",
    blocked ? `${baseClassName}--blocked` : "",
    extraClassName ?? "",
  ].filter(Boolean).join(" ");

  const button = (
    <button
      className={className}
      type="button"
      onClick={blocked ? undefined : handleClick}
      aria-label={label}
      aria-pressed={expanded}
      aria-disabled={blocked}
      title={title}
    >
      {icon ?? (side === "left" ? <PanelLeft size={15} /> : <PanelRight size={15} />)}
    </button>
  );

  return tooltip ? <Tooltip label={label}>{button}</Tooltip> : button;
}
