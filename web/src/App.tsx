import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { Navigate, Route, Routes } from "react-router-dom";
import { SignInCard } from "@/components/auth/SignInCard";
import { AppShell } from "@/components/layout/AppShell";
import { Aurora } from "@/components/layout/Aurora";
import { AccountsPage } from "@/pages/AccountsPage";
import { EgressPage } from "@/pages/EgressPage";
import { ImportPage } from "@/pages/ImportPage";
import { KeysPage } from "@/pages/KeysPage";
import { LoginPage } from "@/pages/LoginPage";
import { OverviewPage } from "@/pages/OverviewPage";
import { ReloginPage } from "@/pages/ReloginPage";
import { SignInPage } from "@/pages/SignInPage";
import { UsagePage } from "@/pages/UsagePage";
import { UNAUTHORIZED_EVENT } from "@/lib/api";

/**
 * 没会话的时候不跳转：就在原地摆出登录卡片。
 *
 * 数据那边答 401，这里听见了就把卡片摆上来；进去了以后同一页的数据再
 * 取一遍，人不用重新点。
 */
export default function App() {
  const qc = useQueryClient();
  const [needKey, setNeedKey] = useState(false);

  useEffect(() => {
    const onUnauthorized = () => setNeedKey(true);
    window.addEventListener(UNAUTHORIZED_EVENT, onUnauthorized);
    return () => window.removeEventListener(UNAUTHORIZED_EVENT, onUnauthorized);
  }, []);

  if (needKey) {
    return (
      <div className="relative grid min-h-screen place-items-center px-4 py-10">
        <Aurora />
        <div className="relative z-10 w-full max-w-md">
          <SignInCard
            onSignedIn={() => {
              setNeedKey(false);
              void qc.invalidateQueries();
            }}
          />
        </div>
      </div>
    );
  }

  return (
    <Routes>
      <Route path="/signin" element={<SignInPage />} />
      <Route element={<AppShell />}>
        <Route path="/" element={<OverviewPage />} />
        <Route path="/accounts" element={<AccountsPage />} />
        <Route path="/usage" element={<UsagePage />} />
        <Route path="/egress" element={<EgressPage />} />
        <Route path="/keys" element={<KeysPage />} />
        <Route path="/login" element={<LoginPage />} />
        <Route path="/import" element={<ImportPage />} />
        <Route path="/relogin" element={<ReloginPage />} />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Route>
    </Routes>
  );
}