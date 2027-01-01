import { EmptyState, Panel, PanelHead } from "@/components/common/Misc";
import { Pill } from "@/components/common/Pill";
import { History } from "lucide-react";
import type { ImportRunView } from "@/lib/api";
import { dateTime } from "@/lib/format";

/** 最近的几趟导入：哪一趟、成了几个、为什么没成。 */
export function ImportRunsTable({ runs }: { runs: ImportRunView[] }) {
  return (
    <Panel className="overflow-hidden">
      <PanelHead icon={History} title="最近的导入" right={`${runs.length} 趟`} />
      {runs.length === 0 ? (
        <EmptyState>还没有导入过账号。</EmptyState>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full text-left">
            <caption className="sr-only">最近的导入</caption>
            <thead>
              <tr className="border-t border-border/60 text-[11px] uppercase tracking-[0.08em] text-muted-foreground">
                <th scope="col" className="px-4 py-3 font-semibold">时间</th>
                <th scope="col" className="px-4 py-3 font-semibold">来源</th>
                <th scope="col" className="px-4 py-3 text-right font-medium">成功</th>
                <th scope="col" className="px-4 py-3 text-right font-medium">失败</th>
                <th scope="col" className="px-4 py-3 font-semibold">说明</th>
              </tr>
            </thead>
            <tbody>
              {runs.map((r) => (
                <tr key={r.id} className="border-t border-border/60 transition-colors hover:bg-accent/50">
                  <td className="whitespace-nowrap px-4 py-3 text-[12px] text-muted-foreground">{dateTime(r.started_at)}</td>
                  <td className="px-4 py-3 text-[13px]">{r.source}</td>
                  <td className="num px-4 py-3 text-right text-[13px] text-good">{r.ok}</td>
                  <td className="num px-4 py-3 text-right text-[13px] text-bad">{r.failed}</td>
                  <td className="max-w-[360px] px-4 py-3 text-[12px]">
                    {r.whole ? (
                      <span className="flex items-start gap-2">
                        <Pill tone="bad">整趟</Pill>
                        <span className="break-all text-muted-foreground">{r.whole}</span>
                      </span>
                    ) : r.failed > 0 ? (
                      <Pill tone="warn">有失败的号</Pill>
                    ) : (
                      <span className="text-muted-foreground">—</span>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Panel>
  );
}