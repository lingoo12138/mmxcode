import { Check, RefreshCw, Save, Trash2 } from "lucide-react";
import { useEffect, useState } from "react";
import { toast } from "sonner";
import { ConfirmDialog } from "@/components/common/ConfirmDialog";
import { Spinner } from "@/components/common/Misc";
import { Pill, statusTone } from "@/components/common/Pill";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { apiDelete, apiGet, apiPatch, apiPost, outcomeWords, type AccountSnapshot, type AccountView, type CheckinResult, type GroupBrief } from "@/lib/api";
import { who } from "@/lib/format";
import { cn } from "@/lib/utils";

const GLOBAL = "__global__";

/** 一个账号的详情抽屉：所有要改的东西都在这儿改，不跳页。 */
export function AccountDrawer({
  account,
  groups,
  onOpenChange,
  onChanged,
}: {
  account: AccountView | null;
  groups: GroupBrief[];
  onOpenChange: (open: boolean) => void;
  onChanged: () => void;
}) {
  const [name, setName] = useState("");
  const [group, setGroup] = useState(GLOBAL);
  const [url, setUrl] = useState("");
  const [busy, setBusy] = useState<string | null>(null);
  const [msg, setMsg] = useState("");
  const [confirmDelete, setConfirmDelete] = useState(false);

  useEffect(() => {
    if (!account) return;
    setName(account.name);
    setGroup(account.proxy_group || GLOBAL);
    setUrl(account.proxy_url);
    setMsg("");
    setBusy(null);
  }, [account?.id]); // eslint-disable-line react-hooks/exhaustive-deps

  if (!account) {
    return (
      <Sheet open={false} onOpenChange={onOpenChange}>
        <SheetContent side="right" />
      </Sheet>
    );
  }

  const id = account.id;
  const path = `/api/accounts/${encodeURIComponent(id)}`;

  async function run(key: string, fn: () => Promise<void>) {
    setBusy(key);
    setMsg("");
    try {
      await fn();
      onChanged();
    } catch (e) {
      const text = e instanceof Error ? e.message : String(e);
      setMsg(text);
      toast.error(text);
    } finally {
      setBusy(null);
    }
  }

  async function saveName() {
    await run("name", async () => {
      await apiPatch(path, { name });
      toast.success("已保存");
    });
  }

  async function saveOutlet() {
    const acc = account;
    if (!acc) return;
    await run("outlet", async () => {
      const chosenGroup = group === GLOBAL ? "" : group;
      if (chosenGroup !== acc.proxy_group) {
        await apiPatch(path, { proxy_group: chosenGroup });
      } else if (url.trim() !== acc.proxy_url) {
        await apiPatch(path, { proxy_url: url.trim() });
      }
      toast.success("已保存");
    });
  }

  async function readUsage() {
    await run("usage", async () => {
      const snap = await apiGet<AccountSnapshot>(`${path}/usage`);
      if (snap.HasAmounts === true) {
        const rem = Number(snap.Remaining ?? 0);
        const granted = Number(snap.Granted ?? 0);
        toast.success(`余额 ${rem.toFixed(2)} / ${granted.toFixed(2)}`);
      } else {
        toast.message("这个号的额度读不到");
      }
    });
  }

  async function doCheckin() {
    await run("checkin", async () => {
      const out = await apiPost<CheckinResult>(`${path}/checkin`);
      toast(out.outcome === "failed" ? out.message || "签到没成" : outcomeWords(out));
    });
  }

  async function doDelete() {
    await apiDelete(path);
    toast.success("删掉了");
    setConfirmDelete(false);
    onOpenChange(false);
    onChanged();
  }

  const credits = account.has_amounts
    ? `${account.remaining.toFixed(2)} / ${account.granted.toFixed(2)}`
    : "读不到";

  const rows: [string, React.ReactNode][] = [
    ["账号 ID", <span className="font-mono text-[11px] break-all">{account.id}</span>],
    ["邮箱", account.email || <span className="text-muted-foreground">没有</span>],
    [
      "状态",
      <Pill tone={statusTone(account.status)}>{account.status === "active" ? "正常" : account.state}</Pill>,
    ],
    ["积分", credits],
    ["套餐", account.plan || "未知"],
    ["额度窗口", account.window_summary || <span className="text-muted-foreground">没有读到</span>],
    [
      "出口",
      account.proxy_group
        ? `组 ${account.proxy_group}`
        : account.proxy_url || <span className="text-muted-foreground">跟随全局</span>,
    ],
    ["今日签到", account.checked_in ? `已签 ${account.streak} 天` : "未签"],
  ];

  return (
    <>
      <Sheet open onOpenChange={onOpenChange}>
        <SheetContent side="right" className="glass-pop flex w-full flex-col gap-0 border-0 p-0 sm:max-w-md">
          <SheetHeader className="flex-row items-center gap-3 px-5 pb-4 pt-5 text-left">
            <span
              className={cn(
                "grid h-10 w-10 shrink-0 place-items-center rounded-xl text-[14px] font-semibold",
                account.status === "active" ? "bg-good-soft text-good" : account.status === "signed_out" ? "bg-warn-soft text-warn" : "bg-bad-soft text-bad",
              )}
              aria-hidden="true"
            >
              {(account.name || account.email || "?").trim().slice(0, 1).toUpperCase()}
            </span>
            <span className="flex min-w-0 flex-col gap-0.5">
              <SheetTitle className="truncate text-[16px] tracking-tight">{who(account.name, account.email, account.id)}</SheetTitle>
              <SheetDescription className="truncate text-[12px]">{account.email || account.id}</SheetDescription>
            </span>
          </SheetHeader>

          <div className="flex flex-1 flex-col gap-4 overflow-y-auto px-5 pb-4">
            <dl className="grid grid-cols-[72px_1fr] gap-x-3 gap-y-2 rounded-2xl bg-muted/50 px-4 py-3.5 text-[12px]">
              {rows.map(([k, v]) => (
                <div key={k} className="contents">
                  <dt className="text-muted-foreground">{k}</dt>
                  <dd className="min-w-0">{v}</dd>
                </div>
              ))}
            </dl>

            {account.last_error ? (
              <div className="rounded-xl bg-bad-soft px-3.5 py-2.5 text-[12px] leading-5 text-bad" role="note">
                <span className="mr-1.5 font-medium">上次为什么</span>
                <span className="break-all">{account.last_error}</span>
              </div>
            ) : null}

            <div className="flex flex-col gap-1.5">
              <Label htmlFor="drawer-name" className="text-[12px] text-muted-foreground">标签</Label>
              <div className="flex gap-2">
                <Input id="drawer-name" value={name} onChange={(e) => setName(e.target.value)} placeholder="给这个号起个名字" />
                <Button size="sm" variant="outline" className="h-9 shrink-0" onClick={() => void saveName()} disabled={busy !== null}>
                  {busy === "name" ? <Spinner /> : <Save className="h-3.5 w-3.5" />}
                  存回去
                </Button>
              </div>
            </div>

            <div className="flex flex-col gap-1.5">
              <Label htmlFor="drawer-group" className="text-[12px] text-muted-foreground">出口</Label>
              <Select value={group} onValueChange={setGroup}>
                <SelectTrigger id="drawer-group" aria-label="出口组">
                  <SelectValue placeholder="选一个出口组" />
                </SelectTrigger>
                <SelectContent className="glass-pop border-0">
                  <SelectItem value={GLOBAL}>跟随全局</SelectItem>
                  {groups.map((g) => (
                    <SelectItem key={g.name} value={g.name}>
                      {g.name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <Input
                id="drawer-url"
                value={url}
                onChange={(e) => setUrl(e.target.value)}
                placeholder="单独地址（空 = 跟随全局）"
                aria-label="单独地址"
                className="font-mono text-[12px]"
              />
              <div className="flex items-center justify-between gap-2 pt-0.5">
                <span className="text-[11px] leading-4 text-muted-foreground">
                  组和单独地址二选一：换了组就清掉地址。
                </span>
                <Button size="sm" variant="outline" className="shrink-0" onClick={() => void saveOutlet()} disabled={busy !== null}>
                  {busy === "outlet" ? <Spinner /> : <Save className="h-3.5 w-3.5" />}
                  存出口
                </Button>
              </div>
            </div>

            {msg ? (
              <p className="text-[12px] text-bad" role="alert">
                {msg}
              </p>
            ) : null}
          </div>

          <div className="flex flex-wrap items-center gap-2 border-t border-border/70 px-5 py-3">
            <Button size="sm" variant="outline" onClick={() => void readUsage()} disabled={busy !== null}>
              {busy === "usage" ? <Spinner /> : <RefreshCw className="h-3.5 w-3.5" />}
              读一次额度
            </Button>
            <Button size="sm" onClick={() => void doCheckin()} disabled={busy !== null}>
              {busy === "checkin" ? <Spinner /> : <Check className="h-3.5 w-3.5" />}
              立即签到
            </Button>
            <Button
              size="sm"
              variant="ghost"
              className="ml-auto text-destructive hover:bg-bad-soft hover:text-bad"
              onClick={() => setConfirmDelete(true)}
              disabled={busy !== null}
            >
              <Trash2 className="h-3.5 w-3.5" />
              删掉
            </Button>
          </div>
        </SheetContent>
      </Sheet>

      <ConfirmDialog
        open={confirmDelete}
        onOpenChange={setConfirmDelete}
        title="删掉这个账号？"
        description="它的令牌和读数也跟着没了。"
        confirmText="删掉"
        destructive
        onConfirm={doDelete}
      />
    </>
  );
}