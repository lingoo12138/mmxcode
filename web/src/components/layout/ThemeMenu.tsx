import { Check, Monitor, Moon, Palette, Sun } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { ACCENTS, useTheme, type ThemeMode } from "@/lib/theme";
import { cn } from "@/lib/utils";

const MODES: { id: ThemeMode; label: string; icon: typeof Sun }[] = [
  { id: "light", label: "浅色", icon: Sun },
  { id: "dark", label: "深色", icon: Moon },
  { id: "system", label: "跟着系统", icon: Monitor },
];

/** 明暗 + 六套强调色。换的是 <html> 上的两个属性，不重渲染页面。 */
export function ThemeMenu() {
  const { mode, resolved, accent, setMode, setAccent, toggle } = useTheme();

  return (
    <div className="flex items-center gap-1">
      <Tooltip>
        <TooltipTrigger asChild>
          <Button
            type="button"
            variant="ghost"
            size="icon"
            className="h-8 w-8"
            aria-label="换个深浅"
            title="换个深浅"
            onClick={toggle}
          >
            {resolved === "dark" ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
          </Button>
        </TooltipTrigger>
        <TooltipContent>换个深浅</TooltipContent>
      </Tooltip>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button
            type="button"
            variant="ghost"
            size="icon"
            className="h-8 w-8"
            aria-label="外观"
            title="外观"
          >
            <Palette className="h-4 w-4" />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="glass-pop w-44 border-0">
          <DropdownMenuLabel className="text-[11px] font-medium text-muted-foreground">明暗</DropdownMenuLabel>
          {MODES.map((m) => {
            const Icon = m.icon;
            return (
              <DropdownMenuItem key={m.id} onSelect={() => setMode(m.id)} className="gap-2">
                <Icon className="h-4 w-4" />
                <span className="flex-1">{m.label}</span>
                {mode === m.id ? <Check className="h-3.5 w-3.5" /> : null}
              </DropdownMenuItem>
            );
          })}
          <DropdownMenuSeparator />
          <DropdownMenuLabel className="text-[11px] font-medium text-muted-foreground">强调色</DropdownMenuLabel>
          {ACCENTS.map((a) => (
            <DropdownMenuItem key={a.id} onSelect={() => setAccent(a.id)} className="gap-2">
              <span
                className={cn(
                  "h-3.5 w-3.5 rounded-full ring-1 ring-black/10",
                  accent === a.id && "ring-2 ring-foreground ring-offset-1 ring-offset-popover",
                )}
                style={{ background: a.swatch }}
                aria-hidden="true"
              />
              <span className="flex-1">{a.label}</span>
              {accent === a.id ? <Check className="h-3.5 w-3.5" /> : null}
            </DropdownMenuItem>
          ))}
        </DropdownMenuContent>
      </DropdownMenu>
    </div>
  );
}
