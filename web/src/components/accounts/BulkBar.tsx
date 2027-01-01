import { Download, FolderInput, ListChecks, Trash2, X } from "lucide-react";
import { motion } from "motion/react";
import { Button } from "@/components/ui/button";
import { Spinner } from "@/components/common/Misc";

/** 选了账号之后从底下浮上来的那一条。 */
export function BulkBar({
  count,
  progress,
  busy,
  onCheckin,
  onGroup,
  onExport,
  onDelete,
  onCancel,
}: {
  count: number;
  progress?: string;
  busy?: boolean;
  onCheckin: () => void;
  onGroup: () => void;
  onExport: () => void;
  onDelete: () => void;
  onCancel: () => void;
}) {
  if (count === 0) return null;
  return (
    <motion.div
      initial={{ opacity: 0, y: 12 }}
      animate={{ opacity: 1, y: 0 }}
      transition={{ duration: 0.16, ease: "easeOut" }}
      className="glass-pop fixed bottom-5 left-1/2 z-40 flex max-w-[calc(100vw-2rem)] -translate-x-1/2 flex-wrap items-center gap-2 rounded-2xl px-3.5 py-2.5"
      role="region"
      aria-label="批量操作"
    >
      <span className="px-1 text-[12px] font-medium">
        选了 <span className="num">{count}</span> 个
      </span>
      {progress ? (
        <span className="num px-1 text-[12px] text-muted-foreground" role="status">
          {progress}
        </span>
      ) : null}
      {busy ? <Spinner className="h-3.5 w-3.5" /> : null}
      <span className="mx-1 hidden h-4 w-px bg-border sm:block" aria-hidden="true" />
      <Button size="sm" variant="secondary" className="h-7 px-2.5 text-[12px]" onClick={onCheckin} disabled={busy}>
        <ListChecks className="h-3.5 w-3.5" />
        批量签到
      </Button>
      <Button size="sm" variant="secondary" className="h-7 px-2.5 text-[12px]" onClick={onGroup} disabled={busy}>
        <FolderInput className="h-3.5 w-3.5" />
        批量设出口组
      </Button>
      <Button size="sm" variant="secondary" className="h-7 px-2.5 text-[12px]" onClick={onExport} disabled={busy}>
        <Download className="h-3.5 w-3.5" />
        导出选中
      </Button>
      <Button
        size="sm"
        variant="destructive"
        className="h-7 px-2.5 text-[12px]"
        onClick={onDelete}
        disabled={busy}
      >
        <Trash2 className="h-3.5 w-3.5" />
        批量删除
      </Button>
      <Button size="sm" variant="ghost" className="h-7 px-2 text-[12px]" onClick={onCancel} disabled={busy}>
        <X className="h-3.5 w-3.5" />
        取消
      </Button>
    </motion.div>
  );
}