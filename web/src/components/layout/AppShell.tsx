import { useIsFetching, useIsMutating, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { Outlet, useLocation, useNavigate } from "react-router-dom";
import { Sheet, SheetContent, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { Sidebar, SidebarNav } from "@/components/layout/Sidebar";
import { Topbar } from "@/components/layout/Topbar";
import { CommandPalette } from "@/components/layout/CommandPalette";
import { titleFor } from "@/components/layout/nav";
import { useOverview } from "@/lib/queries";
import { signOut } from "@/lib/api";
import { cn } from "@/lib/utils";

const SIDE_KEY = "mmxcode-side";

/** 壳：左边一条深色玻璃轨，上面一块玻璃顶栏，中间是实体底色的内容。 */
export function AppShell() {
  const [collapsed, setCollapsed] = useState(() => {
    try {
      return window.localStorage.getItem(SIDE_KEY) === "min";
    } catch {
      return false;
    }
  });
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [mobileOpen, setMobileOpen] = useState(false);
  const location = useLocation();
  const navigate = useNavigate();
  const qc = useQueryClient();
  const { data: overview } = useOverview();
  const fetching = useIsFetching();
  const mutating = useIsMutating();

  function toggleSide() {
    setCollapsed((c) => {
      const next = !c;
      try {
        window.localStorage.setItem(SIDE_KEY, next ? "min" : "full");
      } catch {
        // 存不下就算了：这一次还是收起来了。
      }
      return next;
    });
  }

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setPaletteOpen((o) => !o);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  async function handleSignOut() {
    await signOut();
    qc.clear();
    navigate("/signin");
  }

  return (
    <div className="min-h-screen">
      <Sidebar collapsed={collapsed} onToggle={toggleSide} />

      <Sheet open={mobileOpen} onOpenChange={setMobileOpen}>
        <SheetContent side="left" className="rail w-60 border-0 p-0">
          <SheetHeader className="sr-only">
            <SheetTitle>导航</SheetTitle>
          </SheetHeader>
          <div className="flex h-full flex-col pt-3">
            <SidebarNav onNavigate={() => setMobileOpen(false)} />
          </div>
        </SheetContent>
      </Sheet>

      <div
        className={cn(
          "min-h-screen transition-[padding] duration-200 ease-out",
          collapsed ? "md:pl-14" : "md:pl-52",
        )}
      >
        <Topbar
          title={titleFor(location.pathname)}
          busy={fetching + mutating > 0}
          hasKeys={!!overview?.has_keys}
          onOpenPalette={() => setPaletteOpen(true)}
          onOpenMobileNav={() => setMobileOpen(true)}
          onSignOut={handleSignOut}
        />
        <main className="mx-auto w-full max-w-[1440px] px-4 py-5 md:px-6">
          <Outlet />
        </main>
      </div>

      <CommandPalette open={paletteOpen} onOpenChange={setPaletteOpen} onSignOut={handleSignOut} />
    </div>
  );
}