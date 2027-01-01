import { Download, LogIn, RefreshCw, Search, Upload } from "lucide-react";
import { motion } from "motion/react";
import { useEffect, useMemo, useRef, useState } from "react";
import { Link, useLocation } from "react-router-dom";
import { toast } from "sonner";
import { AccountDrawer } from "@/components/accounts/AccountDrawer";
import { AccountTable } from "@/components/accounts/AccountTable";
import { BulkBar } from "@/components/accounts/BulkBar";
import { GroupPickDialog } from "@/components/accounts/GroupPickDialog";
import { ConfirmDialog } from "@/components/common/ConfirmDialog";
import { PageHeader, Panel, Spinner } from "@/components/common/Misc";
import { AccountsSkeleton } from "@/components/skeletons/PageSkeletons";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Progress } from "@/components/ui/progress";
import { apiDelete, apiPatch, apiPost, outcomeWords, type AccountView, type CheckinResult } from "@/lib/api";
import { qk, useAccounts, useCheckinState, useRefresh } from "@/lib/queries";
import { cn } from "@/lib/utils";

const CHIPS: { status: string; label: string; countKey: "total_count" | "active_count" | "signed_out_count" | "error_count" }[] = [
  { status: "", label: "全部", countKey: "total_count" },
  { status: "active", label: "正常", countKey: "active_count" },
  { status: "signed_out", label: "已登出", countKey: "signed_out_count" },
  { status: "error", label: "出错", countKey: "error_count" },
];

export function AccountsPage() {
  const { data, isLoading, isError, error, refetch } = useAccounts();
  const { data: run } = useCheckinState();
  const refresh = useRefresh();
  const location = useLocation();

  const [query, setQuery] = useState("");
  const [status, setStatus] = useState("");
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [drawerId, setDrawerId] = useState<string | null>(null);
  const [busyCheckin, setBusyCheckin] = useState<string | null>(null);
  const [bulkBusy, setBulkBusy] = useState(false);
  const [bulkProgress, setBulkProgress] = useState("");
  const [groupOpen, setGroupOpen] = useState(false);
  const [confirmBulkDelete, setConfirmBulkDelete] = useState(false);
  const [exportHref, setExportHref] = useState<string | null>(null);
  const [catchupStarting, setCatchupStarting] = useState(false);
  const searchRef = useRef<HTMLInputElement>(null);

  // 补签跑完了：账号重新取一遍，说一句。
  const wasRunning = useRef(false);
  useEffect(() => {
    const running = !!run?.running;
    if (wasRunning.current && !running) {
      toast.success(run?.message || "补签完了");
      refresh(qk.accounts, qk.overview, qk.checkin);
    }
    wasRunning.current = running;
  }, [run?.running, run?.message, refresh]);

  // 从概览点一个号过来：#acc-xxx 直接把那个号的抽屉打开。
  useEffect(() => {
    if (!location.hash.startsWith("#acc-") || !data) return;
    const id = location.hash.slice("#acc-".length);
    if (data.accounts.some((a) => a.id === id)) setDrawerId(id);
  }, [location.hash, data]);

  // / 走到筛账号那一格。
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const tag = (e.target as HTMLElement | null)?.tagName || "";
      const typing = tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT";
      if (e.key === "/" && !typing && !e.metaKey && !e.ctrlKey && !e.altKey) {
        if (!searchRef.current) return;
        e.preventDefault();
        searchRef.current.focus();
        searchRef.current.select();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  const accounts = data?.accounts ?? [];
  const visible = useMemo(() => {
    const q = query.trim().toLowerCase();
    return accounts.filter((a) => {
      if (status && a.status !== status) return false;
      if (!q) return true;
      return (
        a.name.toLowerCase().includes(q) ||
        a.email.toLowerCase().includes(q) ||
        a.id.toLowerCase().includes(q) ||
        a.plan.toLowerCase().includes(q)
      );
    });
  }, [accounts, query, status]);

  const visibleSelected = useMemo(() => visible.filter((a) => selected.has(a.id)), [visible, selected]);
  const drawerAccount = drawerId ? accounts.find((a) => a.id === drawerId) ?? null : null;

  async function singleCheckin(acc: AccountView) {
    setBusyCheckin(acc.id);
    try {
      const out = await apiPost<CheckinResult>(`/api/accounts/${encodeURIComponent(acc.id)}/checkin`);
      toast(out.outcome === "failed" ? out.message || "签到没成" : outcomeWords(out));
      refresh(qk.accounts, qk.overview, qk.checkin);
    } catch (e) {
      toast.error(e instanceof Error ? e.message : String(e));
    } finally {
      setBusyCheckin(null);
    }
  }

  async function startCatchup() {
    setCatchupStarting(true);
    try {
      await apiPost("/api/checkin");
      refresh(qk.checkin);
    } catch (e) {
      toast.error(e instanceof Error ? e.message : String(e));
    } finally {
      setCatchupStarting(false);
    }
  }

  async function bulkCheckin() {
    const ids = visibleSelected.map((a) => a.id);
    if (!ids.length) return;
    setBulkBusy(true);
    let ok = 0;
    let bad = 0;
    for (let i = 0; i < ids.length; i++) {
      try {
        await apiPost(`/api/accounts/${encodeURIComponent(ids[i])}/checkin`);
        ok++;
      } catch {
        bad++;
      }
      setBulkProgress(`${i + 1} / ${ids.length}`);
    }
    setBulkBusy(false);
    setBulkProgress("");
    setSelected(new Set());
    toast.success(`签了 ${ok} 个，失败 ${bad} 个`);
    refresh(qk.accounts, qk.overview, qk.checkin);
  }

  async function bulkSetGroup(group: string) {
    const ids = visibleSelected.map((a) => a.id);
    setBulkBusy(true);
    let ok = 0;
    const bad: string[] = [];
    for (let i = 0; i < ids.length; i++) {
      try {
        await apiPatch(`/api/accounts/${encodeURIComponent(ids[i])}`, { proxy_group: group });
        ok++;
      } catch (e) {
        bad.push(`${ids[i]}：${e instanceof Error ? e.message : String(e)}`);
      }
      setBulkProgress(`${i + 1} / ${ids.length}`);
    }
    setBulkBusy(false);
    setBulkProgress("");
    setGroupOpen(false);
    if (bad.length) {
      toast.error(`换了 ${ok} 个，${bad.length} 个没换成。${bad.join("；")}`);
    } else {
      setSelected(new Set());
      toast.success(`换了 ${ok} 个`);
    }
    refresh(qk.accounts, qk.overview);
  }

  async function bulkDelete() {
    const ids = visibleSelected.map((a) => a.id);
    let ok = 0;
    const bad: string[] = [];
    for (let i = 0; i < ids.length; i++) {
      try {
        await apiDelete(`/api/accounts/${encodeURIComponent(ids[i])}`);
        ok++;
      } catch (e) {
        bad.push(`${ids[i]}：${e instanceof Error ? e.message : String(e)}`);
      }
      setBulkProgress(`${i + 1} / ${ids.length}`);
    }
    setBulkProgress("");
    setSelected(new Set());
    if (bad.length) toast.error(`删了 ${ok} 个，${bad.length} 个没删掉`);
    else toast.success(`删了 ${ok} 个`);
    refresh(qk.accounts, qk.overview, qk.usage, qk.egress);
  }

  if (isLoading) return <AccountsSkeleton />;
  if (isError || !data) {
    return (
      <Panel className="p-6">
        <p className="text-sm text-bad">账号读不出来：{error instanceof Error ? error.message : "未知错误"}</p>
        <Button variant="outline" size="sm" className="mt-3" onClick={() => void refetch()}>
          再试一次
        </Button>
      </Panel>
    );
  }

  const exportSelectedHref = `/api/accounts/export?ids=${encodeURIComponent(visibleSelected.map((a) => a.id).join(","))}`;

  return (
    <motion.div
      initial={{ opacity: 0, y: 6 }}
      animate={{ opacity: 1, y: 0 }}
      transition={{ duration: 0.2, ease: "easeOut" }}
      className="flex flex-col gap-4"
    >
      <PageHeader
        eyebrow="号池"
        title="账号"
        lead="网关后面站着的每一个账号。出口、签到、积分都在这一页上改。"
        actions={
          <>
            <span className="hidden text-[12px] text-muted-foreground sm:inline" role="status" aria-live="polite">
              {run?.running ? `补签中… ${run.done} / ${run.total}` : run?.message || ""}
            </span>
            <Button
              variant="outline"
              size="sm"
              onClick={() => void startCatchup()}
              disabled={catchupStarting || !!run?.running}
              title="给今天还没签到的号补签（服务器 00:00 没开着、那趟跑了一半、号是后来加的，都是这种）"
            >
              {catchupStarting ? <Spinner className="h-3.5 w-3.5" /> : <RefreshCw className="h-3.5 w-3.5" />}
              <span>补签</span>
            </Button>
            <Button
              variant="outline"
              size="sm"
              onClick={() => setExportHref("/api/accounts/export")}
              title="把账号导成一个文件。文件里是明文的邮箱、密码、cookie 和令牌 —— 它就是一把能登进去的钥匙"
            >
              <Download className="h-3.5 w-3.5" />
              <span>导出全部</span>
            </Button>
            <Button asChild variant="outline" size="sm">
              <Link to="/import">
                <Upload className="h-3.5 w-3.5" />
                <span>导入</span>
              </Link>
            </Button>
            <Button asChild size="sm">
              <Link to="/login">
                <LogIn className="h-3.5 w-3.5" />
                <span>登录新账号</span>
              </Link>
            </Button>
          </>
        }
      />

      {run?.running ? (
        <div className="surface flex items-center gap-3 rounded-2xl px-4 py-3" role="status" aria-live="polite">
          <span className="text-[12px] font-medium">正在补签…</span>
          <Progress value={run.total ? (run.done / run.total) * 100 : 0} className="h-1.5 flex-1" />
          <span className="num text-[12px] text-muted-foreground">
            {run.done} / {run.total}
          </span>
        </div>
      ) : null}

      <div className="surface flex flex-wrap items-center gap-2.5 rounded-2xl p-2.5">
        <div className="relative w-full max-w-xs">
          <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-muted-foreground" aria-hidden="true" />
          <Input
            ref={searchRef}
            type="search"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Escape" && query) {
                e.preventDefault();
                setQuery("");
              }
            }}
            placeholder="筛账号：邮箱、标签、ID 都行"
            aria-label="筛账号：邮箱、标签、ID 都行"
            autoComplete="off"
            className="h-9 border-transparent bg-muted/60 pl-9 shadow-none focus-visible:border-ring focus-visible:bg-card"
          />
        </div>
        <div className="flex flex-wrap items-center gap-1.5" role="group" aria-label="按状态筛选">
          {CHIPS.map((c) => {
            const on = status === c.status;
            return (
              <button
                key={c.status}
                type="button"
                aria-pressed={on}
                onClick={() => setStatus(c.status)}
                className={cn(
                  "inline-flex h-8 items-center gap-1.5 rounded-full px-3.5 text-[12px] font-medium transition-colors",
                  on
                    ? "bg-primary text-primary-foreground shadow-[0_6px_16px_-8px_color-mix(in_srgb,var(--primary)_75%,transparent)]"
                    : "bg-card/60 text-muted-foreground shadow-[inset_0_0_0_1px_var(--border)] hover:bg-card hover:text-foreground",
                )}
              >
                <span>{c.label}</span>
                <span className="num text-[11px] opacity-75">{data[c.countKey]}</span>
              </button>
            );
          })}
        </div>
        <span className="ml-auto pr-1.5 text-[12px] text-muted-foreground" role="status" aria-live="polite">
          {visible.length === data.total_count ? `${data.total_count} 个账号` : `筛出 ${visible.length} / ${data.total_count} 个`}
        </span>
      </div>

      <AccountTable
        accounts={visible}
        selected={selected}
        onSelectedChange={setSelected}
        onOpen={(a) => setDrawerId(a.id)}
        onCheckin={(a) => void singleCheckin(a)}
        checkinBusy={busyCheckin}
      />

      <AccountDrawer
        account={drawerAccount}
        groups={data.groups}
        onOpenChange={(open) => !open && setDrawerId(null)}
        onChanged={() => refresh(qk.accounts, qk.overview, qk.usage)}
      />

      <BulkBar
        count={visibleSelected.length}
        progress={bulkProgress}
        busy={bulkBusy}
        onCheckin={() => void bulkCheckin()}
        onGroup={() => setGroupOpen(true)}
        onExport={() => setExportHref(exportSelectedHref)}
        onDelete={() => setConfirmBulkDelete(true)}
        onCancel={() => setSelected(new Set())}
      />

      <GroupPickDialog
        open={groupOpen}
        onOpenChange={setGroupOpen}
        count={visibleSelected.length}
        groups={data.groups}
        onPick={bulkSetGroup}
      />

      <ConfirmDialog
        open={confirmBulkDelete}
        onOpenChange={setConfirmBulkDelete}
        title={`删掉选中的 ${visibleSelected.length} 个账号？`}
        description="它们的令牌和读数也跟着没了。"
        confirmText="删掉"
        destructive
        onConfirm={bulkDelete}
      />

      <ConfirmDialog
        open={exportHref !== null}
        onOpenChange={(open) => !open && setExportHref(null)}
        title="导出账号？"
        description={
          exportHref?.includes("ids=")
            ? `选中的 ${visibleSelected.length} 个账号。文件里是明文的邮箱、密码、cookie 和令牌 —— 它就是一把能登进去的钥匙。`
            : "所有账号。文件里是明文的邮箱、密码、cookie 和令牌 —— 它就是一把能登进去的钥匙。"
        }
        confirmText="导出"
        onConfirm={() => {
          if (exportHref) window.location.href = exportHref;
        }}
      />
    </motion.div>
  );
}