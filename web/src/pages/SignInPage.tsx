import { motion } from "motion/react";
import { SignInCard } from "@/components/auth/SignInCard";

/** /signin：登录页是单页应用的一条路由，没有会话也能打开。 */
export function SignInPage() {
  return (
    <div className="grid min-h-screen place-items-center px-4 py-10">
      <motion.div
        initial={{ opacity: 0, y: 10, scale: 0.98 }}
        animate={{ opacity: 1, y: 0, scale: 1 }}
        transition={{ duration: 0.24, ease: "easeOut" }}
        className="w-full max-w-sm"
      >
        <SignInCard />
      </motion.div>
    </div>
  );
}