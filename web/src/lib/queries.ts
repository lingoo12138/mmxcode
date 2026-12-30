import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";
import {
  apiGet,
  type AccountsView,
  type CheckinRunState,
  type EgressView,
  type ImportRunsView,
  type OverviewView,
  type ReloginView,
  type SigninsView,
  type UsageDayView,
  type UsageDaysView,
  type UsageSummary,
  type APIKeyView,
} from "@/lib/api";

// 每个东西一个 query key：改完以后知道该让哪几个重新取。
export const qk = {
  overview: ["overview"] as const,
  accounts: ["accounts"] as const,
  usage: ["usage"] as const,
  usageDays: (days: number) => ["usage-days", days] as const,
  usageDay: (day: string) => ["usage-day", day] as const,
  egress: ["egress"] as const,
  keys: ["keys"] as const,
  importRuns: ["import-runs"] as const,
  relogin: ["relogin"] as const,
  signins: ["signins"] as const,
  checkin: ["checkin"] as const,
};

/** 让某几个东西重新取一遍。 */
export function useRefresh() {
  const qc = useQueryClient();
  return useCallback(
    (...keys: readonly (readonly unknown[])[]) => {
      for (const key of keys) {
        void qc.invalidateQueries({ queryKey: key });
      }
    },
    [qc],
  );
}

export function useOverview() {
  return useQuery({
    queryKey: qk.overview,
    queryFn: () => apiGet<OverviewView>("/api/overview"),
    refetchInterval: 30_000,
  });
}

export function useAccounts() {
  return useQuery({
    queryKey: qk.accounts,
    queryFn: () => apiGet<AccountsView>("/api/accounts"),
    refetchInterval: 30_000,
  });
}

export function useUsageSummary() {
  return useQuery({
    queryKey: qk.usage,
    queryFn: () => apiGet<UsageSummary>("/api/usage"),
    refetchInterval: 30_000,
  });
}

export function useUsageDays(days: number) {
  return useQuery({
    queryKey: qk.usageDays(days),
    queryFn: () => apiGet<UsageDaysView>(`/api/usage/days?days=${days}`),
  });
}

export function useUsageDay(day: string | null) {
  return useQuery({
    queryKey: qk.usageDay(day ?? ""),
    queryFn: () => apiGet<UsageDayView>(`/api/usage/day?day=${encodeURIComponent(day ?? "")}`),
    enabled: !!day,
  });
}

export function useEgress() {
  return useQuery({
    queryKey: qk.egress,
    queryFn: () => apiGet<EgressView>("/api/egress"),
  });
}

export function useKeys() {
  return useQuery({
    queryKey: qk.keys,
    queryFn: () => apiGet<{ keys: APIKeyView[] }>("/api/keys"),
  });
}

export function useImportRuns() {
  return useQuery({
    queryKey: qk.importRuns,
    queryFn: () => apiGet<ImportRunsView>("/api/import/runs"),
  });
}

export function useRelogin() {
  return useQuery({
    queryKey: qk.relogin,
    queryFn: () => apiGet<ReloginView>("/api/relogin"),
  });
}

export function useSignins() {
  return useQuery({
    queryKey: qk.signins,
    queryFn: () => apiGet<SigninsView>("/api/signins"),
    // 有一个还在等的时候三秒问一次：站点那边一点确认，这边就该看见。
    refetchInterval: (q) => (q.state.data?.pending ? 3000 : false),
  });
}

export function useCheckinState() {
  return useQuery({
    queryKey: qk.checkin,
    queryFn: () => apiGet<CheckinRunState>("/api/checkin"),
    // 一趟补签在跑的时候一秒问一次：进度条得跟着走。
    refetchInterval: (q) => (q.state.data?.running ? 1000 : false),
  });
}
