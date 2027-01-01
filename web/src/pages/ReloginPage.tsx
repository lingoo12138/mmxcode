import { RefreshCw } from "lucide-react";
import { motion } from "motion/react";
import { useState } from "react";
import { toast } from "sonner";
import { PageHeader, Panel, PanelHead, Spinner } from "@/components/common/Misc";
import { ReloginList } from "@/components/relogin/ReloginList";
import { ReloginSkeleton } from "@/components/skeletons/PageSkeletons";
import { Button } from "@/components/ui/button";
import { apiPost, type ReloginAccount, type ReloginResult } from "@/lib/api";
import { qk, useRefresh, useRelogin } from "@/lib/queries";

export function ReloginPage() {
  const { data, isLoading, isError, error, refetch } = useRelogin();
  const refresh = useRefresh();
  const [busyAll, setBusyAll] = useState(false);
  const [busyId, setBusyId] = useState<string | null>(null);
  const [status, setStatus] = useState("");

  async function reloginOne(a: ReloginAccount) {
    setBusyId(a.id);
    setStatus("重登中……");
    try {
      await apiPost(`/api/relogin/${encodeURIComponent(a.id)}`);
      const label = a.name || a.email || a.id;
      setStatus(`登回去了：${label}`);
      toast.success(`登回去了：${label}`);
      refresh(qk.relogin, qk.accounts, qk.overview, qk.usage);
    } catch (e) {
      const text = e instanceof Error ? e.message : String(e);
      setStatus(`失败：${text}`);
      toast.error(text);
    } finally {
      setBusyId(null);
    }
  }

  async function reloginAll() {
    setBusyAll(true);
    setStatus("重登中……");
    try {
      const res = await apiPost<ReloginResult>("/api/relogin");
      const reasons = Array.isArray(res.reasons) ? res.reasons : [];
      let text = `成功 ${res.fixed}，失败 ${res.failed}`;
      if (reasons.length) text += `。${reasons.join("；")}`;
      setStatus(text);
      if (res.failed > 0 || reasons.length) toast.warning(text);
      else toast.success(text);
      refresh(qk.relogin, qk.accounts, qk.overview, qk.usage);
    } catch (e) {
      const text = e instanceof Error ? e.message : String(e);
      setStatus(`失败：${text}`);
      toast.error(text);
    } finally {
      setBusyAll(false);
    }
  }

  if (isLoading) return <ReloginSkeleton />;
  if (isError || !data) {
    return (
      <Panel className="p-6">
        <p className="text-sm text-bad">重登列表读不出来：{error instanceof Error ? error.message : "未知错误"}</p>
        <Button variant="outline" size="sm" className="mt-3" onClick={() => void refetch()}>
          再试一次
        </Button>
      </Panel>
    );
  }

  return (
    <motion.div
      initial={{ opacity: 0, y: 6 }}
      animate={{ opacity: 1, y: 0 }}
      transition={{ duration: 0.18, ease: "easeOut" }}
      className="flex flex-col gap-4"
    >
      <PageHeader
        eyebrow="号池"
        title="重登"
        lead="断了的账号。断了有两种：站点明说不认这个号，和续签那条链断了（刷新令牌的答案丢了，站点可能已经用掉了它）。存着密码的可以在这里登回去；没存密码的得自己登一次。"
        actions={
          <>
            {status ? (
              <span className="max-w-md text-[12px] text-muted-foreground" role="status" aria-live="polite">
                {status}
              </span>
            ) : null}
            <Button size="sm" onClick={() => void reloginAll()} disabled={busyAll || busyId !== null || data.can === 0}>
              {busyAll ? <Spinner className="h-3.5 w-3.5" /> : <RefreshCw className="h-3.5 w-3.5" />}
              <span>全部重登</span>
            </Button>
          </>
        }
      />

      <Panel>
        <PanelHead title="断了的账号" right={data.accounts.length ? `${data.accounts.length} 个 · ${data.can} 个能自己登` : "没有"} />
        <ReloginList accounts={data.accounts} busyId={busyId} onOne={(a) => void reloginOne(a)} />
      </Panel>
    </motion.div>
  );
}