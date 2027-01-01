import { Check, Copy, KeyRound, Plus } from "lucide-react";
import { motion } from "motion/react";
import { useState } from "react";
import { toast } from "sonner";
import { ConfirmDialog } from "@/components/common/ConfirmDialog";
import { PageHeader, Panel, PanelHead, Spinner } from "@/components/common/Misc";
import { KeyTable } from "@/components/keys/KeyTable";
import { KeysSkeleton } from "@/components/skeletons/PageSkeletons";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { apiDelete, apiPost, type APIKeyView, type NewKey } from "@/lib/api";
import { qk, useKeys, useRefresh } from "@/lib/queries";

export function KeysPage() {
  const { data, isLoading, isError, error, refetch } = useKeys();
  const refresh = useRefresh();
  const [name, setName] = useState("");
  const [creating, setCreating] = useState(false);
  const [fresh, setFresh] = useState<NewKey | null>(null);
  const [copied, setCopied] = useState(false);
  const [revoking, setRevoking] = useState<APIKeyView | null>(null);

  async function create(e: React.FormEvent) {
    e.preventDefault();
    if (creating) return;
    setCreating(true);
    try {
      const made = await apiPost<NewKey>("/api/keys", { name: name.trim() });
      setFresh(made);
      setCopied(false);
      setName("");
      refresh(qk.keys, qk.overview);
      toast.success("申请好了：这一把只出现这一次，抄走收好");
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err));
    } finally {
      setCreating(false);
    }
  }

  async function copy() {
    if (!fresh) return;
    try {
      await navigator.clipboard.writeText(fresh.key);
      setCopied(true);
      toast.success("复制了");
      window.setTimeout(() => setCopied(false), 2000);
    } catch {
      toast.error("复制不了：选中那一串自己复制");
    }
  }

  async function revoke() {
    if (!revoking) return;
    const k = revoking;
    await apiDelete(`/api/keys/${encodeURIComponent(k.id)}`);
    toast.success(`撤销了 ${k.name || "这把 key"}`);
    refresh(qk.keys, qk.overview);
  }

  if (isLoading) return <KeysSkeleton />;
  if (isError || !data) {
    return (
      <Panel className="p-6">
        <p className="text-sm text-bad">密钥读不出来：{error instanceof Error ? error.message : "未知错误"}</p>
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
        eyebrow="访问"
        title="密钥"
        lead={
          <>
            聊天用的 key 在这里申请。申请出来的那一把只在这一页出现一次：抄走收好，之后就再也拿不出来了（库里存的是它的哈希，不是它）。
          </>
        }
      />

      <Panel>
        <PanelHead icon={KeyRound} title="申请一把" />
        <form onSubmit={create} className="flex flex-col gap-2 px-5 pb-5">
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="key-name" className="text-[12px] text-muted-foreground">这把 key 给谁用</Label>
            <div className="flex max-w-lg gap-2">
              <Input
                id="key-name"
                className="h-9"
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="比如：我的笔记本"
                autoComplete="off"
              />
              <Button type="submit" disabled={creating} className="h-9 shrink-0">
                {creating ? <Spinner /> : <Plus className="h-4 w-4" />}
                <span>申请一把</span>
              </Button>
            </div>
          </div>
        </form>
      </Panel>

      {fresh ? (
        <motion.div
          initial={{ opacity: 0, y: 6 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.18 }}
          className="rounded-2xl bg-good-soft p-5 text-good shadow-[inset_0_0_0_1px_color-mix(in_srgb,var(--good)_22%,transparent)]"
          role="status"
        >
          <h2 className="text-[14px] font-semibold">这一把 key 就是它了，抄走收好</h2>
          <p className="mt-1 text-[12px] leading-5">
            页面一刷新它就没了。库里只留着它的哈希，谁都拿不回原文。
          </p>
          <div className="mt-3.5 flex items-center gap-2">
            <code
              className="min-w-0 flex-1 select-all break-all rounded-xl bg-card px-3.5 py-2.5 font-mono text-[12px] text-foreground shadow-[var(--shadow-card)]"
              tabIndex={0}
            >
              {fresh.key}
            </code>
            <Button type="button" variant="outline" size="sm" className="shrink-0" onClick={() => void copy()}>
              {copied ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
              {copied ? "复制了" : "复制"}
            </Button>
          </div>
        </motion.div>
      ) : null}

      <Panel>
        <PanelHead icon={KeyRound} title="申请过的 key" right={`${data.keys.length} 把`} />
        <KeyTable keys={data.keys} onRevoke={setRevoking} />
      </Panel>

      <ConfirmDialog
        open={revoking !== null}
        onOpenChange={(open) => !open && setRevoking(null)}
        title={`撤销 ${revoking?.name || "这把 key"}？`}
        description="撤销之后用它的客户端就用不了了，而且是马上。"
        confirmText="撤销"
        destructive
        onConfirm={revoke}
      />
    </motion.div>
  );
}