import { cn } from "@/lib/utils";

// 每一页有自己的骨架：转圈只说「在等」，骨架说的是「在等的就是这个」。
// 一道光从左扫到右（.shimmer），比一明一暗的呼吸更像「正在装」。

function Bar({ className }: { className?: string }) {
  return <div className={cn("shimmer h-3 rounded-md", className)} aria-hidden="true" />;
}

function Card({ className, children }: { className?: string; children?: React.ReactNode }) {
  return <div className={cn("surface rounded-xl p-4", className)} aria-hidden="true">{children}</div>;
}

export function StatCardsSkeleton({ n = 4, className }: { n?: number; className?: string }) {
  return (
    <div className={cn("grid grid-cols-2 gap-2 lg:grid-cols-4 xl:grid-cols-7", className)} aria-hidden="true">
      {Array.from({ length: n }).map((_, i) => (
        <Card key={i} className="flex flex-col gap-2">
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
    <Card className="overflow-hidden p-0" >
      <div className="flex gap-4 border-b border-border px-4 py-3" aria-hidden="true">
        {Array.from({ length: cols }).map((_, i) => (
          <Bar key={i} className="flex-1" />
        ))}
      </div>
      {Array.from({ length: rows }).map((_, r) => (
        <div key={r} className="flex items-center gap-4 border-b border-border/60 px-4 py-3 last:border-0" aria-hidden="true">
          {Array.from({ length: cols }).map((_, c) => (
            <Bar key={c} className={cn("flex-1", c === 0 && "w-1/4 flex-none")} />
          ))}
        </div>
      ))}
    </Card>
  );
}

function Row({ className }: { className?: string }) {
  return (
    <div className={cn("flex items-center gap-3 px-4 py-3", className)} aria-hidden="true">
      <Bar className="h-6 w-14 rounded-full" />
      <div className="flex flex-1 flex-col gap-1.5">
        <Bar className="w-1/3" />
        <Bar className="w-1/2 opacity-60" />
      </div>
    </div>
  );
}

function TwoColumnSkeleton() {
  return (
    <div className="grid grid-cols-1 gap-2 lg:grid-cols-2">
      <Card className="p-0">
        <div className="px-4 pt-3.5 pb-2"><Bar className="w-24" /></div>
        <Row />
        <Row />
        <div className="px-4 pt-3.5 pb-2"><Bar className="w-24" /></div>
        <Row />
        <Row />
      </Card>
      <Card className="p-0">
        <div className="px-4 pt-3.5 pb-2"><Bar className="w-24" /></div>
        <Row />
        <Row />
        <Row />
      </Card>
    </div>
  );
}

export function OverviewSkeleton() {
  return (
    <div className="flex flex-col gap-3" aria-busy="true" aria-label="正在装概览">
      <div className="flex items-center justify-between gap-3">
        <Bar className="w-72 max-w-[60%]" />
        <div className="flex gap-2"><Bar className="h-8 w-24 rounded-lg" /><Bar className="h-8 w-24 rounded-lg" /></div>
      </div>
      <StatCardsSkeleton n={7} className="xl:grid-cols-7" />
      <TwoColumnSkeleton />
    </div>
  );
}

export function AccountsSkeleton() {
  return (
    <div className="flex flex-col gap-3" aria-busy="true" aria-label="正在装账号">
      <div className="flex items-center justify-between gap-3">
        <Bar className="w-72 max-w-[60%]" />
        <div className="flex gap-2"><Bar className="h-8 w-20 rounded-lg" /><Bar className="h-8 w-20 rounded-lg" /></div>
      </div>
      <div className="flex items-center gap-2">
        <Bar className="h-8 w-64 rounded-lg" />
        <Bar className="h-8 w-48 rounded-full" />
      </div>
      <TableSkeleton rows={8} cols={7} />
    </div>
  );
}

export function UsageSkeleton() {
  return (
    <div className="flex flex-col gap-3" aria-busy="true" aria-label="正在装用量">
      <div className="flex items-center justify-between gap-3">
        <Bar className="w-72 max-w-[60%]" />
        <Bar className="h-8 w-24 rounded-lg" />
      </div>
      <StatCardsSkeleton n={4} className="lg:grid-cols-4 xl:grid-cols-4" />
      <Card className="p-0">
        <div className="flex items-center justify-between px-4 pt-3.5 pb-2">
          <Bar className="h-4 w-32" />
          <Bar className="h-6 w-28 rounded-lg" />
        </div>
        <div className="flex items-end gap-2 px-4 pb-4 pt-2" aria-hidden="true">
          {Array.from({ length: 16 }).map((_, i) => (
            <div key={i} className="shimmer flex-1 rounded-t-md" style={{ height: `${24 + ((i * 37) % 80)}px` }} />
          ))}
        </div>
      </Card>
      <TableSkeleton rows={6} cols={6} />
    </div>
  );
}

export function EgressSkeleton() {
  return (
    <div className="flex flex-col gap-3" aria-busy="true" aria-label="正在装出口">
      <div className="flex items-center justify-between gap-3">
        <Bar className="w-72 max-w-[60%]" />
        <Bar className="h-8 w-24 rounded-lg" />
      </div>
      <TwoColumnSkeleton />
    </div>
  );
}

export function KeysSkeleton() {
  return (
    <div className="flex flex-col gap-3" aria-busy="true" aria-label="正在装密钥">
      <Bar className="w-96 max-w-full" />
      <Card className="flex flex-col gap-3">
        <Bar className="h-4 w-24" />
        <div className="flex gap-2"><Bar className="h-8 flex-1 max-w-sm rounded-lg" /><Bar className="h-8 w-24 rounded-lg" /></div>
      </Card>
      <TableSkeleton rows={5} cols={5} />
    </div>
  );
}

export function ImportSkeleton() {
  return (
    <div className="flex flex-col gap-3" aria-busy="true" aria-label="正在装导入">
      <Bar className="w-96 max-w-full" />
      <div className="grid grid-cols-1 gap-2 lg:grid-cols-2">
        <Card className="flex flex-col gap-3"><Bar className="h-4 w-24" /><Bar className="h-8 w-full rounded-lg" /></Card>
        <Card className="flex flex-col gap-3"><Bar className="h-4 w-24" /><Bar className="h-24 w-full rounded-lg" /></Card>
      </div>
    </div>
  );
}

export function ReloginSkeleton() {
  return (
    <div className="flex flex-col gap-3" aria-busy="true" aria-label="正在装重登">
      <div className="flex items-center justify-between gap-3">
        <Bar className="w-96 max-w-[60%]" />
        <Bar className="h-8 w-28 rounded-lg" />
      </div>
      <TableSkeleton rows={4} cols={4} />
    </div>
  );
}
