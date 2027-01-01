import { Globe, Plus } from "lucide-react";
import { motion } from "motion/react";
import { useState } from "react";
import { toast } from "sonner";
import { ConfirmDialog } from "@/components/common/ConfirmDialog";
import { EmptyState, PageHeader, Panel, PanelHead } from "@/components/common/Misc";
import { EgressGroupCard } from "@/components/egress/EgressGroupCard";
import { GroupEditorDialog } from "@/components/egress/GroupEditorDialog";
import { OutletsTable } from "@/components/egress/OutletsTable";
import { EgressSkeleton } from "@/components/skeletons/PageSkeletons";
import { Button } from "@/components/ui/button";
import { apiDelete, type EgressGroupView } from "@/lib/api";
import { qk, useEgress, useRefresh } from "@/lib/queries";

export function EgressPage() {
  const { data, isLoading, isError, error, refetch } = useEgress();
  const refresh = useRefresh();
  const [editorOpen, setEditorOpen] = useState(false);
  const [editing, setEditing] = useState<EgressGroupView | null>(null);
  const [deleting, setDeleting] = useState<EgressGroupView | null>(null);

  if (isLoading) return <EgressSkeleton />;
  if (isError || !data) {
    return (
      <Panel className="p-6">
        <p className="text-sm text-bad">出口读不出来：{error instanceof Error ? error.message : "未知错误"}</p>
        <Button variant="outline" size="sm" className="mt-3" onClick={() => void refetch()}>
          再试一次
        </Button>
      </Panel>
    );
  }

  function openNew() {
    setEditing(null);
    setEditorOpen(true);
  }
  function openEdit(g: EgressGroupView) {
    setEditing(g);
    setEditorOpen(true);
  }

  async function removeGroup() {
    if (!deleting) return;
    const name = deleting.name;
    await apiDelete(`/api/proxy-groups?name=${encodeURIComponent(name)}`);
    toast.success(`删了组 ${name}，指着它的号回到全局`);
    refresh(qk.egress, qk.overview, qk.accounts);
  }

  return (
    <motion.div
      initial={{ opacity: 0, y: 6 }}
      animate={{ opacity: 1, y: 0 }}
      transition={{ duration: 0.18, ease: "easeOut" }}
      className="flex flex-col gap-4"
    >
      <PageHeader
        eyebrow="网络"
        title="出口"
        lead="账号从哪出去。组里第一个地址是主路，后面的都是备路。"
        actions={
          <Button size="sm" onClick={openNew}>
            <Plus className="h-3.5 w-3.5" />
            <span>新建组</span>
          </Button>
        }
      />

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <Panel>
          <PanelHead icon={Globe} title="组" right="一个组一条出口" />
          {data.groups.length === 0 ? (
            <EmptyState icon={Globe}>
              还没有组。<code className="rounded bg-muted px-1 py-0.5 text-[11px]">mmxcode groups set --name X --url 地址</code>{" "}
              建一个。
            </EmptyState>
          ) : (
            <ul className="divide-y divide-border/60 border-t border-border/60 pb-1">
              {data.groups.map((g) => (
                <EgressGroupCard
                  key={g.name}
                  group={g}
                  onEdit={() => openEdit(g)}
                  onDelete={() => setDeleting(g)}
                />
              ))}
            </ul>
          )}
        </Panel>

        <OutletsTable outlets={data.outlets} onTested={() => refresh(qk.egress, qk.overview)} />
      </div>

      <GroupEditorDialog
        open={editorOpen}
        onOpenChange={setEditorOpen}
        group={editing}
        onSaved={() => refresh(qk.egress, qk.overview, qk.accounts)}
      />

      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => !open && setDeleting(null)}
        title={deleting ? `删掉组 ${deleting.name}？` : ""}
        description="指着这个组的账号回到全局组去。"
        confirmText="删掉"
        destructive
        onConfirm={removeGroup}
      />
    </motion.div>
  );
}