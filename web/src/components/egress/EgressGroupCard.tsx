import { Pencil, Trash2 } from "lucide-react";
import { Pill } from "@/components/common/Pill";
import { Button } from "@/components/ui/button";
import type { EgressGroupView } from "@/lib/api";

/** 一个出口组：名字、是不是全局默认、几条地址、谁指着它。 */
export function EgressGroupCard({
  group,
  onEdit,
  onDelete,
}: {
  group: EgressGroupView;
  onEdit: () => void;
  onDelete: () => void;
}) {
  const first = group.addrs[0];
  return (
    <li className="px-5 py-3.5 transition-colors hover:bg-accent/30">
      <div className="flex items-center gap-2">
        <span className="text-[13px] font-semibold tracking-tight">{group.name}</span>
        {group.global ? <Pill tone="info">全局默认</Pill> : null}
        <span className="text-[12px] text-muted-foreground">{group.count} 条</span>
        {group.accounts > 0 ? (
          <span className="text-[12px] text-muted-foreground">· {group.accounts} 个号指着它</span>
        ) : null}
        <span className="ml-auto flex items-center gap-1">
          <Button size="sm" variant="ghost" className="h-7 px-2 text-[12px]" onClick={onEdit}>
            <Pencil className="h-3.5 w-3.5" />
            改
          </Button>
          {!group.global ? (
            <Button
              size="sm"
              variant="ghost"
              className="h-7 px-2 text-[12px] text-destructive hover:bg-bad-soft hover:text-bad"
              onClick={onDelete}
            >
              <Trash2 className="h-3.5 w-3.5" />
              删
            </Button>
          ) : null}
        </span>
      </div>
      {first ? (
        <ul className="mt-1.5 flex flex-col gap-1">
          {group.addrs.map((a, i) => (
            <li key={`${a}-${i}`} className="flex items-center gap-2 text-[12px]">
              {i === 0 ? <Pill tone="good">主路</Pill> : <span className="w-9 shrink-0 text-[11px] text-muted-foreground">备路</span>}
              <span className="truncate font-mono text-muted-foreground" title={a}>
                {a}
              </span>
            </li>
          ))}
        </ul>
      ) : (
        <p className="mt-1.5 text-[12px] text-muted-foreground">这个组里还没有地址。</p>
      )}
    </li>
  );
}