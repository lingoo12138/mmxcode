import { cn } from "@/lib/utils";

// 每一页有自己的骨架：转圈只说「在等」，骨架说的是「在等的就是这个」。
// 一道光从左扫到右（.shimmer），比一明一暗的呼吸更像「正在装」。

function Bar({ className }: { className?: string }) {
  return <div className={cn("shimmer h-3 rounded-md", className)} aria-hidden="true" />;
}

function Card({ className, children }: { className?: string; children?: React.ReactNode }) {
  return <div className={cn("surface rounded-2xl p-4", className)} aria-hidden="true">{children}</div>;
}

/** 页头：眉题 + 大标题 + 一句说明，跟 PageHeader 一样高。 */
function HeadSkeleton({ actions = 2 }: { actions?: number }) {
  return (
    <div className="flex items-end justify-between gap-3 pb-1.5" aria-hidden="true">
      <div className="flex flex-col gap-2">
        <Bar className="h-2.5 w-16 rounded-full" />
        <Bar className="h-7 w-40" />
        <Bar className="h-3 w-72 max-w-[60vw]" />
      </div>
      <div className="flex gap-2">
        {Array.from({ length: actions }).map((_, i) => (
          <Bar key={i} className="h-8 w-20 rounded-lg" />
        ))}
      </div>
    </div>
  );
}

export function StatCardsSkeleton({ n = 4, className }: { n?: number; className?: string }) {
  return (
    <div className={cn("grid grid-cols-2 gap-3 lg:grid-cols-4 xl:grid-cols-5", className)} aria-hidden="true">
      {Array.from({ length: n }).map((_, i) => (
        <Card key={i} className="flex flex-col gap-2.5">
          <Bar className="w-20" />
          <Bar className="h-7 w-24" />
          <Bar className="w-28" />
        </Card>
      ))}
    </div>
  );
}

export function TableSkeleton({ rows = 8, cols = 6 }: { rows?: number; cols?: number }) {
  return (
    <Card className="overflow-hidden p-0">
      <div className="flex gap-4 px-4 py-3.5" aria-hidden="true">
        {Array.from({ length: cols }).map((_, i) => (
          <Bar key={i} className="h-2.5 flex-1" />
        ))}
      </div>
      {Array.from({ length: rows }).map((_, r) => (
        <div key={r} className="flex items-center gap-4 border-t border-border/60 px-4 py-3.5" aria-hidden="true">
          {Array.from({ length: cols }).map((_, c) => (
            <Bar key={c} className={cn("flex-1", c === 0 && "h-4 w-1/4 flex-none")} />
          ))}
        </div>
      ))}
    </Card>
  );
}

function Row({ className }: { className?: string }) {
  return (
    <div className={cn("flex items-center gap-3 px-5 py-3", className)} aria-hidden="true">
      <Bar className="h-8 w-8 flex-none rounded-xl" />
      <div className="flex flex-1 flex-col gap-1.5">
        <Bar className="w-1/3" />
        <Bar className="w-1/2 opacity-60" />
      </div>
    </div>
  );
}

function TwoColumnSkeleton() {
  return (
    <div className="grid grid-cols-1 gap-4 lg:grid-cols-2" aria-hidden="true">
      <Card className="p-0">
        <div className="px-5 pt-4 pb-2"><Bar className="w-24" /></div>
        <Row />
        <Row />
        <Row />
      </Card>
      <Card className="p-0">
        <div className="px-5 pt-4 pb-2"><Bar className="w-24" /></div>
        <Row />
        <Row />
        <Row />
      </Card>
    </div>
  );
}

export function OverviewSkeleton() {
  return (
    <div className="flex flex-col gap-4" aria-busy="true" aria-label="正在装概览">
      <HeadSkeleton actions={0} />
      <div className="overflow-hidden rounded-[calc(var(--radius)+12px)] bg-card/60 p-6 shadow-[var(--shadow-card)]" aria-hidden="true">
        <div className="flex flex-col gap-3 md:flex-row md:items-end md:justify-between">
          <div className="flex flex-col gap-3">
            <Bar className="w-28" />
            <Bar className="h-12 w-56" />
            <Bar className="w-40" />
          </div>
          <Bar className="h-[84px] w-full rounded-xl md:w-72" />
        </div>
      </div>
      <StatCardsSkeleton n={5} />
      <TwoColumnSkeleton />
    </div>
  );
}

export function AccountsSkeleton() {
  return (
    <div className="flex flex-col gap-4" aria-busy="true" aria-label="正在装账号">
      <HeadSkeleton actions={4} />
      <Card className="flex items-center gap-3 p-2.5">
        <Bar className="h-9 flex-1 max-w-xs rounded-lg" />
        <Bar className="h-8 w-64 rounded-full" />
      </Card>
      <TableSkeleton rows={8} cols={7} />
    </div>
  );
}

export function UsageSkeleton() {
  return (
    <div className="flex flex-col gap-4" aria-busy="true" aria-label="正在装用量">
      <HeadSkeleton actions={1} />
      <StatCardsSkeleton n={4} className="lg:grid-cols-4 xl:grid-cols-4" />
      <Card className="p-0">
        <div className="flex items-center justify-between px-5 pt-4 pb-2">
          <Bar className="h-4 w-32" />
          <Bar className="h-7 w-24 rounded-full" />
        </div>
        <div className="flex items-end gap-2 px-5 pb-5 pt-3" aria-hidden="true">
          {Array.from({ length: 16 }).map((_, i) => (
            <div key={i} className="shimmer flex-1 rounded-t-md" style={{ height: `${24 + ((i * 37) % 110)}px` }} />
          ))}
        </div>
      </Card>
      <TableSkeleton rows={6} cols={6} />
    </div>
  );
}

export function EgressSkeleton() {
  return (
    <div className="flex flex-col gap-4" aria-busy="true" aria-label="正在装出口">
      <HeadSkeleton actions={1} />
      <TwoColumnSkeleton />
    </div>
  );
}

export function KeysSkeleton() {
  return (
    <div className="flex flex-col gap-4" aria-busy="true" aria-label="正在装密钥">
      <HeadSkeleton actions={0} />
      <Card className="flex flex-col gap-3">
        <Bar className="h-4 w-24" />
        <div className="flex gap-2"><Bar className="h-9 flex-1 max-w-lg rounded-lg" /><Bar className="h-9 w-28 rounded-lg" /></div>
      </Card>
      <TableSkeleton rows={5} cols={5} />
    </div>
  );
}

export function ImportSkeleton() {
  return (
    <div className="flex flex-col gap-4" aria-busy="true" aria-label="正在装导入">
      <HeadSkeleton actions={0} />
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <Card className="flex flex-col gap-3"><Bar className="h-4 w-24" /><Bar className="h-9 w-full rounded-lg" /></Card>
        <Card className="flex flex-col gap-3"><Bar className="h-4 w-24" /><Bar className="h-24 w-full rounded-lg" /></Card>
      </div>
    </div>
  );
}

export function ReloginSkeleton() {
  return (
    <div className="flex flex-col gap-4" aria-busy="true" aria-label="正在装重登">
      <HeadSkeleton actions={1} />
      <TableSkeleton rows={4} cols={4} />
    </div>
  );
}
