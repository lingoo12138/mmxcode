import { useEffect, useState } from "react";
import { toast } from "sonner";
import { Spinner } from "@/components/common/Misc";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { apiPost, type EgressGroupView } from "@/lib/api";

/** 建一个组或者改一个组：名字 + 地址（一行一个，第一个是主路）。 */
export function GroupEditorDialog({
  open,
  onOpenChange,
  group,
  onSaved,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** null 是新建。 */
  group: EgressGroupView | null;
  onSaved: () => void;
}) {
  const [name, setName] = useState("");
  const [urls, setUrls] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!open) return;
    setName(group?.name ?? "");
    setUrls((group?.addrs ?? []).join("\n"));
    setBusy(false);
    setError("");
  }, [open, group]);

  async function save() {
    const groupName = name.trim();
    if (!groupName) {
      setError("这个组还没有名字。");
      return;
    }
    setBusy(true);
    setError("");
    try {
      const list = urls
        .split("\n")
        .map((s) => s.trim())
        .filter(Boolean);
      await apiPost("/api/proxy-groups", { name: groupName, urls: list });
      toast.success("存好了");
      onSaved();
      onOpenChange(false);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} onOpenChange={(v) => !busy && onOpenChange(v)}>
      <DialogContent className="glass-pop border-0 sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{group ? `组 ${group.name} 的地址` : "新建一个组"}</DialogTitle>
          <DialogDescription>一行一个，第一个是主路，后面的都是备路。</DialogDescription>
        </DialogHeader>
        <div className="flex flex-col gap-3">
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="group-name">组的名字</Label>
            <Input
              id="group-name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="比如：clash"
              autoComplete="off"
              disabled={!!group?.global}
            />
            {group?.global ? (
              <p className="text-[11px] leading-4 text-muted-foreground">全局默认组的名字是定的，只改地址。</p>
            ) : null}
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="group-urls">组里的地址</Label>
            <Textarea
              id="group-urls"
              rows={6}
              value={urls}
              onChange={(e) => setUrls(e.target.value)}
              placeholder="http://127.0.0.1:7890&#10;socks5://127.0.0.1:1080"
              className="font-mono text-[12px]"
            />
            <p className="text-[11px] leading-4 text-muted-foreground">
              地址里的账号密码不会显示出来：没改过的那几条，存回去还是原来那一条。
            </p>
          </div>
        </div>
        {error ? (
          <p className="text-[12px] text-bad" role="alert">
            {error}
          </p>
        ) : null}
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)} disabled={busy}>
            取消
          </Button>
          <Button onClick={() => void save()} disabled={busy}>
            {busy ? <Spinner /> : null}
            {busy ? "存着……" : "存回去"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}