import { EmptyState } from "@/components/common/Misc";
import { Pill } from "@/components/common/Pill";
import { Button } from "@/components/ui/button";
import type { APIKeyView } from "@/lib/api";
import { dateTime } from "@/lib/format";

/** 申请过的聊天 key：只露开头，不露整把。 */
export function KeyTable({
  keys,
  onRevoke,
}: {
  keys: APIKeyView[];
  onRevoke: (key: APIKeyView) => void;
}) {
  if (keys.length === 0) {
    return <EmptyState>还没有申请过 key。</EmptyState>;
  }
  return (
    <div className="overflow-x-auto">
      <table className="w-full text-left">
        <caption className="sr-only">聊天用的 key</caption>
        <thead>
          <tr className="border-t border-border/60 text-[11px] uppercase tracking-[0.08em] text-muted-foreground">
            <th scope="col" className="px-4 py-3 font-semibold">名字</th>
            <th scope="col" className="px-4 py-3 font-semibold">开头</th>
            <th scope="col" className="px-4 py-3 font-semibold">申请时间</th>
            <th scope="col" className="px-4 py-3 font-semibold">状态</th>
            <th scope="col" className="px-4 py-3 text-right font-medium">
              <span className="sr-only">操作</span>
            </th>
          </tr>
        </thead>
        <tbody>
          {keys.map((k) => {
            const revoked = !!k.revoked_at;
            return (
              <tr key={k.id} className="border-t border-border/60 transition-colors hover:bg-accent/50">
                <td className="px-4 py-3 text-[13px] font-medium">{k.name || "（没名字）"}</td>
                <td className="px-4 py-3 font-mono text-[12px] text-muted-foreground">{k.prefix}</td>
                <td className="whitespace-nowrap px-4 py-3 text-[12px] text-muted-foreground">{dateTime(k.created_at)}</td>
                <td className="px-4 py-3">
                  {revoked ? <Pill tone="muted">已撤销</Pill> : <Pill tone="good">能用</Pill>}
                </td>
                <td className="whitespace-nowrap px-4 py-3 text-right">
                  {!revoked ? (
                    <Button
                      size="sm"
                      variant="ghost"
                      className="h-7 px-2 text-[12px] text-destructive hover:bg-bad-soft hover:text-bad"
                      onClick={() => onRevoke(k)}
                      aria-label={`撤销 ${k.name || "这把 key"}`}
                    >
                      撤销
                    </Button>
                  ) : null}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}