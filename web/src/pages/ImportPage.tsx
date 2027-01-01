import { motion } from "motion/react";
import { useEffect, useState } from "react";
import { toast } from "sonner";
import { ImportRunsTable } from "@/components/import/ImportRunsTable";
import { ImportUploader } from "@/components/import/ImportUploader";
import { EmptyState, PageHeader, Panel, PanelHead } from "@/components/common/Misc";
import { Pill } from "@/components/common/Pill";
import { ImportSkeleton } from "@/components/skeletons/PageSkeletons";
import { Button } from "@/components/ui/button";
import { Progress } from "@/components/ui/progress";
import {
  api,
  apiGet,
  apiPost,
  routeName,
  type ImportResult,
  type ImportRunProgress,
} from "@/lib/api";
import { qk, useImportRuns, useRefresh } from "@/lib/queries";

const IMPORT_WAIT = 20 * 60 * 1000;

function parseResults(raw: string | undefined | null): ImportResult[] {
  if (!raw) return [];
  try {
    const parsed: unknown = JSON.parse(raw);
    // JSON.parse('null') 是成的，出来的是 null —— 得是数组才能遍历。
    return Array.isArray(parsed) ? (parsed as ImportResult[]) : [];
  } catch {
    return [];
  }
}

export function ImportPage() {
  const runsQ = useImportRuns();
  const refresh = useRefresh();
  const [activeId, setActiveId] = useState<string | null>(null);
  const [progress, setProgress] = useState<ImportRunProgress | null>(null);
  const [results, setResults] = useState<ImportResult[]>([]);
  const [status, setStatus] = useState("");

  const busy = activeId !== null;

  useEffect(() => {
    if (!activeId) return;
    const started = Date.now();
    const timer = window.setInterval(async () => {
      if (Date.now() - started > IMPORT_WAIT) {
        window.clearInterval(timer);
        setActiveId(null);
        setStatus("导入等太久了，停了。看看下面的结果，或者再导一次。");
        toast.error("导入等太久了，停了");
        return;
      }
      try {
        const run = await apiGet<ImportRunProgress>(`/api/import/${encodeURIComponent(activeId)}`);
        setProgress(run);
        if (run.finished_at) {
          window.clearInterval(timer);
          setActiveId(null);
          const parsed = parseResults(run.results);
          setResults(parsed);
          const whole = parsed.find((r) => r && r.whole);
          let text = `导入完了：成功 ${run.ok ?? 0}，失败 ${run.failed ?? 0}`;
          if (whole) text += `。${whole.message || "整趟导入没能完成"}`;
          setStatus(text);
          if (whole || (run.failed ?? 0) > 0) toast.warning(text);
          else toast.success(text);
          refresh(qk.importRuns, qk.overview, qk.accounts, qk.usage, qk.relogin);
        } else {
          setStatus(`导入中……成功 ${run.ok}，失败 ${run.failed}`);
        }
      } catch (e) {
        window.clearInterval(timer);
        setActiveId(null);
        const text = e instanceof Error ? e.message : String(e);
        setStatus(`失败：${text}`);
        toast.error(text);
      }
    }, 3000);
    return () => window.clearInterval(timer);
  }, [activeId, refresh]);

  async function startFile(file: File) {
    setStatus("上传中……");
    setResults([]);
    setProgress(null);
    const data = new FormData();
    data.append("file", file);
    try {
      const res = await api<{ id: string }>("/api/import", { method: "POST", body: data });
      setStatus("导入中……");
      setActiveId(res.id);
    } catch (e) {
      const text = e instanceof Error ? e.message : String(e);
      setStatus(`失败：${text}`);
      toast.error(text);
    }
  }

  async function startText(text: string) {
    setStatus("导入中……");
    setResults([]);
    setProgress(null);
    try {
      const res = await apiPost<{ id: string }>("/api/import", { list: text });
      setActiveId(res.id);
    } catch (e) {
      const text2 = e instanceof Error ? e.message : String(e);
      setStatus(`失败：${text2}`);
      toast.error(text2);
    }
  }

  if (runsQ.isLoading) return <ImportSkeleton />;
  if (runsQ.isError || !runsQ.data) {
    return (
      <Panel className="p-6">
        <p className="text-sm text-bad">
          导入记录读不出来：{runsQ.error instanceof Error ? runsQ.error.message : "未知错误"}
        </p>
        <Button variant="outline" size="sm" className="mt-3" onClick={() => void runsQ.refetch()}>
          再试一次
        </Button>
      </Panel>
    );
  }

  const data = runsQ.data;
  const total = progress?.total ?? 0;
  const done = (progress?.ok ?? 0) + (progress?.failed ?? 0);

  return (
    <motion.div
      initial={{ opacity: 0, y: 6 }}
      animate={{ opacity: 1, y: 0 }}
      transition={{ duration: 0.18, ease: "easeOut" }}
      className="flex flex-col gap-4"
    >
      <PageHeader
        eyebrow="号池"
        title="导入"
        lead={
          <>
            批量导入：清单每行一个账号。老写法是 <code className="rounded bg-muted px-1 py-0.5 font-mono text-[11px]">邮箱|密码</code>
            ；新写法是每行一个 JSON，可以带 <code className="rounded bg-muted px-1 py-0.5 font-mono text-[11px]">cookie</code> 或者{" "}
            <code className="rounded bg-muted px-1 py-0.5 font-mono text-[11px]">access_token</code>。
            <code className="rounded bg-muted px-1 py-0.5 font-mono text-[11px]">#</code> 开头的是注释。magpie
            的账号文件（<code className="rounded bg-muted px-1 py-0.5 font-mono text-[11px]">plugin-auth.json</code>）也认：整个传上来就行。
          </>
        }
      />
      {data.password_note ? (
        <p className="rounded-2xl bg-warn-soft px-4 py-3 text-[12px] leading-5 text-warn shadow-[inset_0_0_0_1px_color-mix(in_srgb,var(--warn)_20%,transparent)]">{data.password_note}</p>
      ) : null}

      <ImportUploader textLines={data.text_lines} busy={busy} onFile={(f) => void startFile(f)} onText={(t) => void startText(t)} />

      {status ? (
        <Panel className="px-5 py-4">
          <div className="flex items-center gap-3">
            <span className="min-w-0 flex-1 text-[12px] leading-5" role="status" aria-live="polite">
              {status}
            </span>
            {busy && total > 0 ? (
              <span className="num text-[12px] text-muted-foreground">
                {done} / {total}
              </span>
            ) : null}
          </div>
          {busy ? (
            <Progress value={total > 0 ? (done / total) * 100 : 0} className="mt-2 h-1.5" />
          ) : null}
        </Panel>
      ) : null}

      {results.length > 0 ? (
        <Panel className="overflow-hidden">
          <PanelHead icon={undefined} title="这一次导入的结果" right={`${results.length} 行`} />
          <div className="overflow-x-auto">
            <table className="w-full text-left">
              <caption className="sr-only">这一次导入的结果</caption>
              <thead>
                <tr className="border-t border-border/60 text-[12px] text-muted-foreground">
                  <th scope="col" className="px-4 py-2.5 font-medium">账号</th>
                  <th scope="col" className="px-4 py-2.5 font-medium">路线</th>
                  <th scope="col" className="px-4 py-2.5 font-medium">结果</th>
                  <th scope="col" className="px-4 py-2.5 font-medium">说明</th>
                </tr>
              </thead>
              <tbody>
                {results.map((r, i) => (
                  <tr key={`${r.email}-${i}`} className="border-t border-border/60">
                    <td className="px-4 py-2.5 text-[13px]">{r.email || "—"}</td>
                    <td className="px-4 py-2.5 text-[12px] text-muted-foreground">{routeName(r.stage)}</td>
                    <td className="px-4 py-2.5">
                      {r.whole ? (
                        <Pill tone="info">整趟</Pill>
                      ) : r.ok ? (
                        <Pill tone="good">成功</Pill>
                      ) : (
                        <Pill tone="bad">失败</Pill>
                      )}
                    </td>
                    <td className="max-w-[420px] px-4 py-2.5 text-[12px] text-muted-foreground">
                      <span className="break-all">{r.message || ""}</span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Panel>
      ) : null}

      {!busy && results.length === 0 && !status ? <EmptyState>还没有开始这一趟导入。</EmptyState> : null}

      <ImportRunsTable runs={data.runs} />
    </motion.div>
  );
}