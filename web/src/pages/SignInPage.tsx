import { motion } from "motion/react";
import { Activity, Globe, KeyRound, Users } from "lucide-react";
import { SignInCard } from "@/components/auth/SignInCard";
import { Aurora } from "@/components/layout/Aurora";

const HIGHLIGHTS = [
  { icon: Users, title: "号池", text: "一千多个号的状态、积分、签到一眼看全。" },
  { icon: Activity, title: "用量", text: "每天的消耗是一条会说话的曲线。" },
  { icon: Globe, title: "出口", text: "每条线路通不通，按一下就知道。" },
  { icon: KeyRound, title: "密钥", text: "聊天用的 key 在这里申请、随时收回。" },
];

/** /signin：登录页是单页应用的一条路由，没有会话也能打开。 */
export function SignInPage() {
  return (
    <div className="relative grid min-h-screen place-items-center overflow-hidden px-4 py-10">
      <Aurora />
      <div className="relative z-10 grid w-full max-w-5xl items-center gap-12 lg:grid-cols-[minmax(0,1.1fr)_minmax(0,420px)]">
        <div className="hidden lg:block">
          <p className="eyebrow">
            <span className="h-1 w-4 rounded-full bg-primary" aria-hidden="true" />
            mmxcode gateway
          </p>
          <p className="mt-5 text-[42px] font-semibold leading-[1.08] tracking-[-0.045em]">
            一把钥匙，
            <br />
            看住整个号池。
          </p>
          <p className="mt-4 max-w-md text-[14px] leading-6 text-muted-foreground">
            账号、用量、出口、密钥都在一个后台里。换个深浅、换套配色，数据还是那一份。
          </p>
          <ul className="mt-8 grid max-w-lg grid-cols-2 gap-3">
            {HIGHLIGHTS.map((h) => {
              const Icon = h.icon;
              return (
                <li
                  key={h.title}
                  className="rounded-2xl bg-card/45 p-4 shadow-[inset_0_0_0_1px_var(--border)] backdrop-blur-sm"
                >
                  <span className="tile h-9 w-9 rounded-xl">
                    <Icon className="h-4 w-4" aria-hidden="true" />
                  </span>
                  <p className="mt-3 text-[13px] font-semibold tracking-tight">{h.title}</p>
                  <p className="mt-1 text-[12px] leading-5 text-muted-foreground">{h.text}</p>
                </li>
              );
            })}
          </ul>
        </div>
        <motion.div
          initial={{ opacity: 0, y: 12, scale: 0.98 }}
          animate={{ opacity: 1, y: 0, scale: 1 }}
          transition={{ duration: 0.28, ease: "easeOut" }}
          className="mx-auto w-full max-w-md"
        >
          <SignInCard />
        </motion.div>
      </div>
    </div>
  );
}