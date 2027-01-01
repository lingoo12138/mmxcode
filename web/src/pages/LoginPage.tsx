import { LogIn } from "lucide-react";
import { motion } from "motion/react";
import { useEffect, useRef, useState } from "react";
import { toast } from "sonner";
import { PendingSignIn } from "@/components/auth/PendingSignIn";
import { PageHeader, Panel, PanelHead, Spinner } from "@/components/common/Misc";
import { Button } from "@/components/ui/button";
import { apiPost, type PendingSignin } from "@/lib/api";
import { qk, useRefresh, useSignins } from "@/lib/queries";

const POLL_WAIT = 10 * 60 * 1000;

/** 登录新账号：拿一个 mcode 账号登进网关（设备码那条路）。 */
export function LoginPage() {
  const signins = useSignins();
  const refresh = useRefresh();
  const [local, setLocal] = useState<PendingSignin | null>(null);
  const [starting, setStarting] = useState(false);
  const [pollMsg, setPollMsg] = useState("");
  const startedAt = useRef<number | null>(null);

  const pending: PendingSignin | null = local ?? signins.data?.pending ?? null;
  const pendingId = pending?.id ?? null;

  useEffect(() => {
    if (!pendingId) return;
    if (startedAt.current === null) startedAt.current = Date.now();
    const started = startedAt.current;
    let stopped = false;

    const timer = window.setInterval(async () => {
      if (stopped) return;
      if (Date.now() - started > POLL_WAIT) {
        window.clearInterval(timer);
        setPollMsg("等太久了，停了。回上边重新开始登录。");
        setLocal(null);
        startedAt.current = null;
        return;
      }
      try {
        const out = await apiPost<{ done?: boolean; error?: string }>("/api/accounts/poll", { id: pendingId });
        if (out.done) {
          window.clearInterval(timer);
          stopped = true;
          setLocal(null);
          startedAt.current = null;
          setPollMsg("登录成功。");
          toast.success("登录成功，账号进来了");
          refresh(qk.signins, qk.accounts, qk.overview, qk.usage, qk.relogin);
        } else if (out.error) {
          window.clearInterval(timer);
          stopped = true;
          setLocal(null);
          startedAt.current = null;
          setPollMsg(`失败：${out.error}`);
          toast.error(`登录失败：${out.error}`);
          refresh(qk.signins);
        }
      } catch {
        // 网络抖一下：继续等。
      }
    }, 3000);

    return () => {
      stopped = true;
      window.clearInterval(timer);
    };
  }, [pendingId, refresh]);

  async function start() {
    setStarting(true);
    setPollMsg("");
    startedAt.current = null;
    try {
      const res = await apiPost<{ id: string; user_code: string; verification_url: string }>("/api/accounts");
      setLocal({ id: res.id, user_code: res.user_code, url: res.verification_url });
      refresh(qk.signins);
    } catch (e) {
      const text = e instanceof Error ? e.message : String(e);
      setPollMsg(`失败：${text}`);
      toast.error(text);
    } finally {
      setStarting(false);
    }
  }

  return (
    <motion.div
      initial={{ opacity: 0, y: 6 }}
      animate={{ opacity: 1, y: 0 }}
      transition={{ duration: 0.18, ease: "easeOut" }}
      className="flex flex-col gap-4"
    >
      <PageHeader
        eyebrow="号池"
        title="登录新账号"
        lead="拿一个 mcode 账号登进网关。登进来的账号就是网关后面站着的人。"
      />

      {pending ? (
        <PendingSignIn pending={pending} waiting />
      ) : (
        <Panel>
          <PanelHead icon={LogIn} title="登一个账号" />
          <div className="flex flex-wrap items-center gap-3 px-5 pb-5">
            <Button onClick={() => void start()} disabled={starting}>
              {starting ? <Spinner /> : <LogIn className="h-4 w-4" />}
              <span>{starting ? "正在要验证码…" : "开始登录"}</span>
            </Button>
            <span className="text-[12px] text-muted-foreground">浏览器会给你一个验证码，填到站点上就成了。</span>
          </div>
        </Panel>
      )}

      {pollMsg ? (
        <p className="text-[12px] text-muted-foreground" role="status">
          {pollMsg}
        </p>
      ) : null}
    </motion.div>
  );
}