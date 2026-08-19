import { AreaChart, Area, ResponsiveContainer } from "recharts";
import { TrendingUp, TrendingDown } from "lucide-react";

export function StatCard({
  icon: Icon,
  label,
  value,
  sub,
  sparkline,
  trend,
}: {
  icon: React.ElementType;
  label: string;
  value: string | number;
  sub?: string;
  sparkline?: number[];
  trend?: number | null;
}) {
  const sparkData = sparkline?.map((v) => ({ v }));
  const hasTrend = trend != null && trend !== 0;

  return (
    <div className="rounded-2xl border bg-card p-4 shadow-sm shadow-black/5 sm:p-5">
      <div className="flex items-start gap-3">
        <div className="rounded-xl bg-muted p-2.5">
          <Icon className="h-4 w-4 text-muted-foreground" />
        </div>
        <div className="min-w-0 flex-1">
          <p className="text-xs font-medium uppercase tracking-[0.16em] text-muted-foreground/80">{label}</p>
          <div className="mt-1 flex flex-wrap items-end gap-x-2 gap-y-1">
            <p className="text-xl font-semibold leading-none sm:text-2xl">{value}</p>
            {hasTrend && (
              <span
                className={`inline-flex items-center gap-0.5 rounded-full px-2 py-0.5 text-[11px] font-medium ${
                  trend > 0 ? "text-green-600" : "text-red-600"
                } ${trend > 0 ? "bg-emerald-500/10" : "bg-red-500/10"}`}
              >
                {trend > 0 ? (
                  <TrendingUp className="h-3 w-3" />
                ) : (
                  <TrendingDown className="h-3 w-3" />
                )}
                {trend > 0 ? `+${trend}%` : `${trend}%`}
              </span>
            )}
          </div>
          {sub && <p className="mt-1 text-xs leading-5 text-muted-foreground">{sub}</p>}
        </div>
      </div>
      {sparkData && sparkData.length > 1 && (
        <div className="mt-3 h-[38px] min-w-0 sm:h-[40px]">
          <ResponsiveContainer width="100%" height="100%" minWidth={0} minHeight={38}>
            <AreaChart data={sparkData} margin={{ top: 0, right: 0, left: 0, bottom: 0 }}>
              <defs>
                <linearGradient id="sparkGrad" x1="0" y1="0" x2="0" y2="1">
                  <stop offset="5%" stopColor="var(--color-primary)" stopOpacity={0.3} />
                  <stop offset="95%" stopColor="var(--color-primary)" stopOpacity={0} />
                </linearGradient>
              </defs>
              <Area
                type="monotone"
                dataKey="v"
                stroke="var(--color-primary)"
                strokeWidth={1.5}
                fill="url(#sparkGrad)"
                dot={false}
                isAnimationActive={false}
              />
            </AreaChart>
          </ResponsiveContainer>
        </div>
      )}
    </div>
  );
}
