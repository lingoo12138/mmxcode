import { ExternalLink } from "lucide-react";
import { Spinner } from "@/components/common/Misc";
import type { PendingSignin } from "@/lib/api";
import { safeURL } from "@/lib/format";

/**
 * 还在等的那一次登录：验证码是给人看的字，不是给浏览器执行的 HTML；
 * 地址只让 http/https 进来。
 */
export function PendingSignIn({ pending, waiting }: { pending: PendingSignin; waiting: boolean }) {
  const href = safeURL(pending.url);
  return (
    <div className="rounded-2xl bg-brand-tint p-5 text-brand-tint-ink shadow-[inset_0_0_0_1px_color-mix(in_srgb,var(--primary)_22%,transparent)]" role="status">
      <h2 className="text-[14px] font-semibold">还差一步</h2>
      <p className="mt-2 text-[13px] leading-7">
        把验证码{" "}
        <strong className="num mx-1 rounded-lg bg-card px-2.5 py-1 text-[16px] tracking-widest text-foreground shadow-[var(--shadow-card)]">
          {pending.user_code}
        </strong>{" "}
        填到{" "}
        {href ? (
          <a
            href={href}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-1 font-medium underline underline-offset-2 hover:opacity-80"
          >
            这个页面
            <ExternalLink className="h-3 w-3" aria-hidden="true" />
          </a>
        ) : (
          <span className="break-all font-mono text-[12px]">{pending.url}</span>
        )}
        。
      </p>
      <p className="mt-2 flex items-center gap-1.5 text-[12px] opacity-80">
        {waiting ? (
          <>
            <Spinner className="h-3.5 w-3.5" />
            正在等……填好了会自动进来。
          </>
        ) : (
          "正在等……"
        )}
      </p>
    </div>
  );
}