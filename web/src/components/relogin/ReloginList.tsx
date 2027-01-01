import { RefreshCw } from "lucide-react";
import { Link } from "react-router-dom";
import { EmptyState, Spinner } from "@/components/common/Misc";
import { Pill } from "@/components/common/Pill";
import { Button } from "@/components/ui/button";
import type { ReloginAccount } from "@/lib/api";

/** 断了的账号：为什么断的、能不能自己登回去。 */
export function ReloginList({
  accounts,
  busyId,
  onOne,
}: {
  accounts: ReloginAccount[];
  busyId: string | null;
  onOne: (a: ReloginAccount) => void;
}) {
  if (accounts.length === 0) {
    return <EmptyState>没有断了的账号。</EmptyState>;
  }
  return (
    <div className="overflow-x-auto">
      <table className="w-full text-left">
        <caption className="sr-only">要登回去的账号，和它们断的原因</caption>
        <thead>
          <tr className="border-t border-border/60 text-[11px] uppercase tracking-[0.08em] text-muted-foreground">
            <th scope="col" className="px-4 py-3 font-semibold">账号</th>
            <th scope="col" className="px-4 py-3 font-semibold">邮箱</th>
            <th scope="col" className="px-4 py-3 font-semibold">断了</th>
            <th scope="col" className="px-4 py-3 text-right font-medium">
              <span className="sr-only">操作</span>
            </th>
          </tr>
        </thead>
        <tbody>
          {accounts.map((a) => {
            const label = a.name || a.email || a.id;
            return (
              <tr key={a.id} className="border-t border-border/60 align-top transition-colors hover:bg-accent/50">
                <td className="whitespace-nowrap px-4 py-3">
                  <span className="block text-[13px] font-medium">{a.name || "—"}</span>
                  {a.error ? (
                    <span className="mt-1 block max-w-[420px] break-all text-[11px] leading-4 text-bad" title={a.error}>
                      上次为什么：{a.error}
                    </span>
                  ) : null}
                </td>
                <td className="break-all px-4 py-3 text-[12px] text-muted-foreground">{a.email || "没有邮箱"}</td>
                <td className="whitespace-nowrap px-4 py-3">
                  <Pill tone={a.why === "已登出" ? "warn" : "bad"}>{a.why}</Pill>
                </td>
                <td className="whitespace-nowrap px-4 py-3 text-right">
                  {a.can ? (
                    <Button
                      size="sm"
                      variant="outline"
                      className="h-7 px-2.5 text-[12px]"
                      onClick={() => onOne(a)}
                      disabled={busyId !== null}
                      aria-label={`把 ${label} 登回去`}
                      title="用存着的密码把这个账号登回去"
                    >
                      {busyId === a.id ? <Spinner className="h-3.5 w-3.5" /> : <RefreshCw className="h-3.5 w-3.5" />}
                      重登
                    </Button>
                  ) : (
                    <Button asChild size="sm" variant="outline" className="h-7 px-2.5 text-[12px]">
                      <Link to="/login" title="这个号没有存着的密码，得自己登一次">
                        去登一次
                      </Link>
                    </Button>
                  )}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}