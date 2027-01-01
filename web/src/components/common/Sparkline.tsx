import { useId } from "react";

/**
 * 一条很小的趋势线：不坐标、不提示，只看形状。
 *
 * 画在 100 宽的 viewBox 里再非等比拉满：线宽用 non-scaling-stroke 保住不变形。
 */
export function Sparkline({
  values,
  height = 64,
  className,
}: {
  values: number[];
  height?: number;
  className?: string;
}) {
  const id = useId().replace(/:/g, "");
  if (values.length < 2) return null;
  const max = Math.max(...values, 1);
  const min = Math.min(...values, 0);
  const span = max - min || 1;
  const pad = 4;
  const pts = values.map((v, i) => {
    const x = (i / (values.length - 1)) * 100;
    const y = height - pad - ((v - min) / span) * (height - pad * 2);
    return [x, y] as const;
  });

  // 用二次曲线把相邻的点连成圆滑的线：控制点取两点的中点。
  let d = `M ${pts[0][0].toFixed(2)} ${pts[0][1].toFixed(2)}`;
  for (let i = 1; i < pts.length; i++) {
    const [px, py] = pts[i - 1];
    const [x, y] = pts[i];
    const mx = (px + x) / 2;
    d += ` Q ${px.toFixed(2)} ${py.toFixed(2)} ${mx.toFixed(2)} ${((py + y) / 2).toFixed(2)}`;
    if (i === pts.length - 1) d += ` L ${x.toFixed(2)} ${y.toFixed(2)}`;
  }
  const fill = `${d} L 100 ${height} L 0 ${height} Z`;

  return (
    <svg
      viewBox={`0 0 100 ${height}`}
      preserveAspectRatio="none"
      className={className}
      aria-hidden="true"
      focusable="false"
    >
      <defs>
        <linearGradient id={`spark-${id}`} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="var(--primary)" stopOpacity={0.32} />
          <stop offset="100%" stopColor="var(--primary)" stopOpacity={0} />
        </linearGradient>
      </defs>
      <path d={fill} fill={`url(#spark-${id})`} />
      <path
        d={d}
        fill="none"
        stroke="var(--primary)"
        strokeWidth={1.8}
        strokeLinecap="round"
        strokeLinejoin="round"
        vectorEffect="non-scaling-stroke"
      />
    </svg>
  );
}
