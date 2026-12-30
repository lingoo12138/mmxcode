import { LogOut, Menu, Search } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { ThemeMenu } from "@/components/layout/ThemeMenu";

/**
 * 顶栏：一块玻璃浮在内容上面，滚动的时候底下的东西从它后面过去。
 *
 * 有请求在飞的时候底下那条 2px 的线亮起来：不是转圈，是「在动」。
 */
export function Topbar({
  title,
  busy,
  hasKeys,
  onOpenPalette,
  onOpenMobileNav,
  onSignOut,
}: {
  title: string;
  busy: boolean;
  hasKeys: boolean;
  onOpenPalette: () => void;
  onOpenMobileNav: () => void;
  onSignOut: () => void;
}) {
  return (
    <header className="glass sticky top-0 z-30 flex h-14 items-center gap-2 px-3 shadow-[var(--shadow-card)] md:px-5">
      <Button
        type="button"
        variant="ghost"
        size="icon"
        className="h-8 w-8 md:hidden"
        aria-label="打开导航"
        onClick={onOpenMobileNav}
      >
        <Menu className="h-4 w-4" />
      </Button>
      <h1 className="min-w-0 flex-1 truncate text-[15px] font-semibold tracking-tight">{title}</h1>

      <button
        type="button"
        onClick={onOpenPalette}
        className="hidden h-8 items-center gap-2 rounded-md px-2.5 text-[12px] text-muted-foreground hover:bg-accent hover:text-foreground sm:inline-flex"
        title="命令面板"
      >
        <Search className="h-3.5 w-3.5" aria-hidden="true" />
        <span>命令</span>
        <kbd className="rounded border border-border bg-muted px-1.5 py-0.5 font-mono text-[10px] leading-none">
          Ctrl K
        </kbd>
      </button>

      <ThemeMenu />

      {hasKeys ? (
        <Tooltip>
          <TooltipTrigger asChild>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="h-8 gap-1.5 px-2 text-muted-foreground"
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
    </header>
  );
}
