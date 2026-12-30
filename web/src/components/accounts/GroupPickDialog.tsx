import { useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Spinner } from "@/components/common/Misc";
import type { GroupBrief } from "@/lib/api";

const GLOBAL = "__global__";

/** 批量把选中的账号换到一个出口组。 */
export function GroupPickDialog({
  open,
  onOpenChange,
  count,
  groups,
  onPick,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  count: number;
  groups: GroupBrief[];
  onPick: (group: string) => Promise<void>;
}) {
  const [value, setValue] = useState(GLOBAL);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    if (open) {
      setValue(GLOBAL);
      setBusy(false);
      setError("");
    }
  }, [open]);

  async function submit() {
    setBusy(true);
    setError("");
    try {
      await onPick(value === GLOBAL ? "" : value);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} onOpenChange={(v) => !busy && onOpenChange(v)}>
      <DialogContent className="glass-pop border-0 sm:max-w-sm">
        <DialogHeader>
          <DialogTitle>把选中的 {count} 个账号放进哪个组</DialogTitle>
          <DialogDescription>选「跟随全局」就是回到全局默认。</DialogDescription>
        </DialogHeader>
        <div className="flex flex-col gap-1.5">
          <Label htmlFor="bulk-group-pick">出口组</Label>
          <Select value={value} onValueChange={setValue}>
            <SelectTrigger id="bulk-group-pick">
              <SelectValue placeholder="选一个组" />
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
          <Button onClick={() => void submit()} disabled={busy}>
            {busy ? <Spinner /> : null}
            {busy ? "换过去……" : "换过去"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}