import { LogOut, Menu, Search } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { ThemeMenu } from "@/components/layout/ThemeMenu";

/**
 * 顶栏：一块浮在内容上方的玻璃条，四角圆着、留出边。
 *
 * 有请求在飞的时候底下那条 2px 的线亮起来：不是转圈，是「在动」。
 */
export function Topbar({
  busy,
  hasKeys,
  onOpenPalette,
  onOpenMobileNav,
  onSignOut,
}: {
  busy: boolean;
  hasKeys: boolean;
  onOpenPalette: () => void;
  onOpenMobileNav: () => void;
  onSignOut: () => void;
}) {
  return (
    <header className="sticky top-0 z-30 px-4 pt-3 md:px-7">
      <div className="glass relative flex h-12 items-center gap-2 rounded-2xl border border-[var(--glass-border)] px-2.5 shadow-[var(--shadow-card)] md:px-3">
        <Button
          type="button"
          variant="ghost"
          size="icon"
          className="h-8 w-8 rounded-lg md:hidden"
          aria-label="打开导航"
          onClick={onOpenMobileNav}
        >
          <Menu className="h-4 w-4" />
        </Button>

        <button
          type="button"
          onClick={onOpenPalette}
          className="group flex h-9 min-w-0 max-w-md flex-1 items-center gap-2.5 rounded-xl bg-muted/60 px-3 text-[12px] text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
          title="命令面板"
        >
          <Search className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
          <span className="truncate">搜索页面、账号、动作…</span>
          <kbd className="ml-auto hidden shrink-0 rounded-md border border-border bg-card/70 px-1.5 py-0.5 font-mono text-[10px] leading-none text-muted-foreground sm:inline">
            Ctrl K
          </kbd>
        </button>

        <span className="ml-auto hidden items-center gap-2 rounded-full bg-muted/50 px-3 py-1.5 text-[11px] font-medium text-muted-foreground sm:inline-flex">
          <span className="pulse-dot text-good" aria-hidden="true">
            <span className="h-1.5 w-1.5 rounded-full bg-current" />
          </span>
          网关在跑
        </span>

        <ThemeMenu />

        {hasKeys ? (
          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                className="h-8 gap-1.5 rounded-lg px-2 text-muted-foreground"
                onClick={onSignOut}
                aria-label="退出"
              >
                <LogOut className="h-3.5 w-3.5" />
                <span className="hidden sm:inline">退出</span>
              </Button>
            </TooltipTrigger>
            <TooltipContent>退出登录</TooltipContent>
          </Tooltip>
        ) : null}

        {busy ? <span className="progress-line" aria-hidden="true" /> : null}
      </div>
    </header>
  );
}
