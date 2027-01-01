import {
  Area,
  AreaChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import type { UsageDayPoint } from "@/lib/api";
import { shortDay, whole } from "@/lib/format";

type TipProps = {
  active?: boolean;
  payload?: { payload?: UsageDayPoint }[];
};

function DayTip({ active, payload }: TipProps) {
  const p = payload?.[0]?.payload;
  if (!active || !p) return null;
  return (
    <div className="glass-pop rounded-xl px-3.5 py-2.5 text-[12px]">
      <div className="text-[11px] font-medium uppercase tracking-[0.08em] text-muted-foreground">{p.day}</div>
      <div className="num mt-0.5 text-muted-foreground">
        用了 <span className="text-[14px] font-semibold text-foreground">{whole(p.used)}</span> 分
        <span className="mx-1.5 opacity-50">·</span>
        {p.accounts} 个号
      </div>
    </div>
  );
}

/**
 * 最近这些天每天用掉的积分。
 *
 * 点一下某一天：那一天是哪些号在用，摆在图下面。
 */
export function UsageChart({
  points,
  selectedDay,
  onPickDay,
  height = 260,
}: {
  points: UsageDayPoint[];
  selectedDay: string | null;
  onPickDay: (day: string) => void;
  height?: number;
}) {
  return (
    <div style={{ height }} className="w-full" role="img" aria-label="折线图：横轴是日子，纵轴是那一天的消耗">
      <ResponsiveContainer width="100%" height="100%">
        <AreaChart
          data={points}
          margin={{ top: 10, right: 12, bottom: 4, left: 0 }}
          onClick={(state) => {
            const label = (state as { activeLabel?: string | number } | undefined)?.activeLabel;
            if (label !== undefined && label !== null) onPickDay(String(label));
          }}
          style={{ cursor: "pointer" }}
        >
          <defs>
            <linearGradient id="usage-fill" x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor="var(--primary)" stopOpacity={0.32} />
              <stop offset="55%" stopColor="var(--primary)" stopOpacity={0.1} />
              <stop offset="100%" stopColor="var(--primary)" stopOpacity={0} />
            </linearGradient>
          </defs>
          <CartesianGrid stroke="var(--border)" strokeDasharray="3 3" strokeOpacity={0.6} vertical={false} />
          <XAxis
            dataKey="day"
            tickFormatter={shortDay}
            interval="preserveStartEnd"
            minTickGap={28}
            tick={{ fill: "var(--muted-foreground)", fontSize: 11 }}
            tickLine={false}
            axisLine={{ stroke: "var(--border)" }}
            padding={{ left: 8, right: 8 }}
          />
          <YAxis
            tickFormatter={(v: number) => whole(v)}
            width={44}
            tick={{ fill: "var(--muted-foreground)", fontSize: 11 }}
            tickLine={false}
            axisLine={false}
            allowDecimals={false}
          />
          <Tooltip content={<DayTip />} cursor={{ stroke: "var(--muted-foreground)", strokeDasharray: "3 3" }} />
          <Area
            type="monotone"
            dataKey="used"
            stroke="var(--primary)"
            strokeWidth={2.25}
            fill="url(#usage-fill)"
            dot={false}
            activeDot={{ r: 4.5, strokeWidth: 2, stroke: "var(--card)", fill: "var(--primary)" }}
            isAnimationActive
            animationDuration={450}
            name="消耗"
          />
          {selectedDay ? (
            <Area
              type="monotone"
              dataKey={(d: UsageDayPoint) => (d.day === selectedDay ? d.used : null)}
              stroke="none"
              fill="none"
              dot={{ r: 4, fill: "var(--primary)", stroke: "var(--card)", strokeWidth: 2 }}
              isAnimationActive={false}
              activeDot={false}
              name="选中的一天"
              legendType="none"
              tooltipType="none"
            />
          ) : null}
        </AreaChart>
      </ResponsiveContainer>
    </div>
  );
}