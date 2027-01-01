import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

export type Tone = "good" | "warn" | "bad" | "muted" | "info";

const TONES: Record<Tone, string> = {
  good: "bg-good-soft text-good",
  warn: "bg-warn-soft text-warn",
  bad: "bg-bad-soft text-bad",
  muted: "bg-muted text-muted-foreground",
  info: "bg-brand-tint text-brand-tint-ink",
};

/** 一个小小的药丸：状态、结果、标签。底色和字一起换，对比度是量过的。 */
export function Pill({
  tone = "muted",
  children,
  className,
}: {
  tone?: Tone;
  children: ReactNode;
  className?: string;
}) {
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1.5 whitespace-nowrap rounded-full px-2 py-0.5 text-[11px] font-medium leading-4",
        TONES[tone],
        className,
      )}
    >
      <span className="h-1 w-1 rounded-full bg-current opacity-70" aria-hidden="true" />
      {children}
    </span>
  );
}

/** 账号的状态 → 药丸的颜色。 */
export function statusTone(status: string): Tone {
  if (status === "active") return "good";
  if (status === "signed_out") return "warn";
  return "bad";
}
