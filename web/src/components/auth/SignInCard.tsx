import { zodResolver } from "@hookform/resolvers/zod";
import { KeyRound, LogIn } from "lucide-react";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { useNavigate } from "react-router-dom";
import { toast } from "sonner";
import { z } from "zod";
import { Button } from "@/components/ui/button";
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from "@/components/ui/form";
import { Input } from "@/components/ui/input";
import { Spinner } from "@/components/common/Misc";
import { ApiError, signIn } from "@/lib/api";

const schema = z.object({
  key: z.string().min(1, "填上 API key"),
});

type Values = z.infer<typeof schema>;

function signInMessage(e: unknown): string {
  if (e instanceof ApiError) {
    if (e.status === 401 || /refused/i.test(e.message)) return "密钥不对，再试一次";
    return e.message;
  }
  return e instanceof Error ? e.message : String(e);
}

/**
 * 登录卡片：一把 API key 换一张 cookie。
 *
 * 它在两个地方出现：/signin 那一页，和数据答 401 时弹出来的那一张。
 * 卡片里没有秘密，密的是人填进去的那把 key —— 它不进 localStorage，也
 * 不回显。
 */
export function SignInCard({ onSignedIn }: { onSignedIn?: () => void }) {
  const navigate = useNavigate();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const form = useForm<Values>({ resolver: zodResolver(schema), defaultValues: { key: "" } });

  async function onSubmit(values: Values) {
    setBusy(true);
    setError("");
    try {
      await signIn(values.key);
      toast.success("进来了");
      if (onSignedIn) onSignedIn();
      else navigate("/", { replace: true });
    } catch (e) {
      const msg = signInMessage(e);
      setError(msg);
      form.setError("key", { message: msg });
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="glass-pop w-full max-w-md rounded-3xl p-7 md:p-8">
      <div className="mb-6 flex flex-col items-center gap-2.5 text-center">
        <span className="grid h-12 w-12 place-items-center rounded-2xl bg-[linear-gradient(135deg,var(--brand),var(--brand-2))] text-[15px] font-bold text-white shadow-[0_10px_28px_-8px_var(--brand-glow-strong),inset_0_1px_0_rgba(255,255,255,0.3)]">
          mx
        </span>
        <h1 className="mt-1 text-[22px] font-semibold tracking-[-0.03em]">mmxcode 后台</h1>
        <p className="flex items-center gap-1.5 text-[13px] text-muted-foreground">
          <KeyRound className="h-3.5 w-3.5" aria-hidden="true" />
          这个网关要一把 API key
        </p>
      </div>
      <Form {...form}>
        <form onSubmit={form.handleSubmit(onSubmit)} className="flex flex-col gap-4" noValidate>
          <FormField
            control={form.control}
            name="key"
            render={({ field }) => (
              <FormItem>
                <FormLabel>后台登录密钥</FormLabel>
                <FormControl>
                  <Input
                    {...field}
                    type="password"
                    autoComplete="current-password"
                    autoFocus
                    placeholder="API key"
                    aria-invalid={!!error}
                    className="h-10 text-[13px]"
                  />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
          {error ? (
            <p className="text-[12px] text-bad" role="alert">
              {error}
            </p>
          ) : null}
          <Button type="submit" disabled={busy} className="h-10 w-full">
            {busy ? <Spinner /> : <LogIn className="h-4 w-4" />}
            {busy ? "正在进……" : "进入"}
          </Button>
        </form>
      </Form>
      <p className="mt-5 text-center text-[11px] leading-4 text-muted-foreground">
        密钥只用来换一张浏览器里的票，不回显、不存本地。
      </p>
    </div>
  );
}