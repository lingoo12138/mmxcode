import { useState } from "react";
import { toast } from "sonner";
import { EmptyState, Panel, PanelHead, Spinner } from "@/components/common/Misc";
import { Pill } from "@/components/common/Pill";
import { Button } from "@/components/ui/button";
import { apiPost, type OutletView } from "@/lib/api";

/** 在用的那些地址：谁在用、健康不健康、现在测一下。 */
export function OutletsTable({
  outlets,
  onTested,
}: {
  outlets: OutletView[];
  onTested: () => void;
}) {
  const [busy, setBusy] = useState<string | null>(null);

  async function test(o: OutletView) {
    setBusy(o.url);
    try {
      const res = await apiPost<{ ok: boolean; error: string }>("/api/egress/test", { url: o.url });
      if (res.ok) toast.success(`${o.name} 通了`);
      else toast.error(`${o.name} 不通：${res.error || "没有回答"}`);
      onTested();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(null);
    }
  }

  return (
    <Panel className="overflow-hidden">
      <PanelHead icon={undefined} title="在用的地址" right="现在有人在走的" />
      {outlets.length === 0 ? (
        <EmptyState>还没有在走的地址。</EmptyState>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full text-left">
            <caption className="sr-only">现在有人在走的出口地址</caption>
            <thead>
              <tr className="border-t border-border/60 text-[11px] uppercase tracking-[0.08em] text-muted-foreground">
                <th scope="col" className="px-4 py-3 font-semibold">从哪来</th>
                <th scope="col" className="px-4 py-3 font-semibold">地址</th>
                <th scope="col" className="px-4 py-3 font-semibold">健康</th>
                <th scope="col" className="px-4 py-2 text-right font-medium">
                  <span className="sr-only">操作</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {outlets.map((o) => (
                <tr key={o.name + o.url} className="border-t border-border/60 transition-colors hover:bg-accent/50">
                  <td className="whitespace-nowrap px-4 py-3 text-[13px]">{o.name}</td>
                  <td className="max-w-[240px] truncate px-4 py-3 font-mono text-[11px] text-muted-foreground" title={o.url}>
                    {o.url}
                  </td>
                  <td className="px-4 py-3">
                    {o.ok ? (
                      <Pill tone="good">可用</Pill>
                    ) : o.checked ? (
                      <>
                        <Pill tone="bad">不可用</Pill>
                        {o.error ? (
                          <div className="mt-1 max-w-[260px] break-all text-[11px] leading-4 text-bad">{o.error}</div>
                        ) : null}
                      </>
                    ) : (
                      <Pill tone="muted">未检查</Pill>
                    )}
                  </td>
                  <td className="whitespace-nowrap px-4 py-3 text-right">
                    <Button
                      size="sm"
                      variant="outline"
                      className="h-7 px-2.5 text-[12px]"
                      onClick={() => void test(o)}
                      disabled={busy === o.url}
                    >
                      {busy === o.url ? <Spinner className="h-3.5 w-3.5" /> : null}
                      测试
                    </Button>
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