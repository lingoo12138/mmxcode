import { LogOut, Moon, Sun } from "lucide-react";
import { useNavigate } from "react-router-dom";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandSeparator,
} from "@/components/ui/command";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { NAV_GROUPS } from "@/components/layout/nav";
import { useTheme } from "@/lib/theme";
import { useOverview } from "@/lib/queries";

/** Ctrl/Cmd + K 弹出来的命令面板：不用记地址就能去到任何一页。 */
export function CommandPalette({
  open,
  onOpenChange,
  onSignOut,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSignOut: () => void;
}) {
  const navigate = useNavigate();
  const { resolved, toggle } = useTheme();
  const { data: overview } = useOverview();

  function go(path: string) {
    onOpenChange(false);
    navigate(path);
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="glass-pop overflow-hidden border-0 p-0 sm:max-w-lg">
        <DialogTitle className="sr-only">命令</DialogTitle>
        <Command className="bg-transparent">
          <CommandInput placeholder="去哪儿，或者做什么" aria-label="命令" />
          <CommandList>
            <CommandEmpty>没有这样的命令</CommandEmpty>
            {NAV_GROUPS.map((group) => (
              <CommandGroup key={group.title} heading={group.title}>
                {group.items.map((item) => {
                  const Icon = item.icon;
                  return (
                    <CommandItem key={item.to} value={`${item.label} ${item.to}`} onSelect={() => go(item.to)}>
                      <Icon className="h-4 w-4" aria-hidden="true" />
                      <span>{item.label}</span>
                    </CommandItem>
                  );
                })}
              </CommandGroup>
            ))}
            <CommandSeparator />
            <CommandGroup heading="动作">
              <CommandItem value="换个深浅 主题 暗色 亮色" onSelect={() => { toggle(); onOpenChange(false); }}>
                {resolved === "dark" ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
                <span>{resolved === "dark" ? "换成浅色" : "换成深色"}</span>
              </CommandItem>
              {overview?.has_keys ? (
                <CommandItem
                  value="退出登录 sign out"
                  onSelect={() => {
                    onOpenChange(false);
                    onSignOut();
                  }}
                >
                  <LogOut className="h-4 w-4" aria-hidden="true" />
                  <span>退出登录</span>
                </CommandItem>
              ) : null}
            </CommandGroup>
          </CommandList>
        </Command>
      </DialogContent>
    </Dialog>
  );
}