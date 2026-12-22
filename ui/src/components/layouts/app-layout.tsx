import IconMenu2 from "@tabler/icons-react/icons/IconMenu2";
import { useEffect, useState } from "react";
import { Link } from "react-aria-components/Link";

import { Button } from "@/components/ui/button";
import { DialogTrigger, Drawer } from "@/components/ui/drawer";
import { useRoutePreload } from "@/hooks/use-route-preload.ts";
import { m } from "@/paraglide/messages.js";

import type { ComponentType, ReactNode } from "react";

import styles from "@/components/layouts/app-layout.module.css";

type AppLayoutProps = {
  // The navigation of the app, which the layout renders in the side menu and, on a small screen, in
  // a drawer: there it passes onNavigate, which closes the drawer once the user follows a link.
  navigation: ComponentType<{ onNavigate?: () => void }>;
  // The controls at the end of the header, such as the color scheme's menu.
  actions?: ReactNode;
  // Renders who is signed in, such as the account's menu: at the bottom of the side menu and of the
  // drawer, below the navigation. In the drawer it gets onNavigate, as the navigation does. Its row
  // in the side menu is as tall as a large control, so that the navigation above it knows the room
  // it has.
  account?: (props: { onNavigate?: () => void }) => ReactNode;
  // The page.
  children: ReactNode;
};

// The width from which the side menu shows the navigation: --md of src/styles/media.css.
const sideMenuQuery = "(width >= 48rem)";

// The frame of every page: the header across the top, the navigation in a side menu at its start,
// with the account at its bottom, and the page on its surface. On a small screen, a button in the
// header opens the navigation and the account in a drawer instead of the side menu.
export function AppLayout({ navigation: Navigation, actions, account, children }: AppLayoutProps) {
  const [isDrawerOpen, setDrawerOpen] = useState(false);
  const brandPreloadProps = useRoutePreload("/");
  const closeDrawer = () => {
    setDrawerOpen(false);
  };

  // The drawer closes once the screen is wide enough for the side menu, as when a tablet turns:
  // its overlay would cover the side menu, which shows the same navigation.
  useEffect(() => {
    const sideMenu = matchMedia(sideMenuQuery);
    function closeOnceWide() {
      if (sideMenu.matches) {
        setDrawerOpen(false);
      }
    }
    sideMenu.addEventListener("change", closeOnceWide);
    return () => {
      sideMenu.removeEventListener("change", closeOnceWide);
    };
  }, []);

  return (
    <div className={styles.layout}>
      <header className={styles.header}>
        <div className={styles.menuButton}>
          <DialogTrigger isOpen={isDrawerOpen} onOpenChange={setDrawerOpen}>
            <Button variant="ghost" icon={IconMenu2} aria-label={m.openNavigation()} />
            <Drawer title={m.navigation()}>
              <div className={styles.drawerContent}>
                <Navigation onNavigate={closeDrawer} />
                {account && (
                  <div className={styles.drawerAccount}>{account({ onNavigate: closeDrawer })}</div>
                )}
              </div>
            </Drawer>
          </DialogTrigger>
        </div>
        <Link href="/" {...brandPreloadProps} className={styles.brand}>
          pkgsilo
        </Link>
        <div className={styles.actions}>{actions}</div>
      </header>
      <aside className={styles.sidebar}>
        <div className={styles.sidebarNavigation}>
          <Navigation />
        </div>
        {account && <div className={styles.sidebarAccount}>{account({})}</div>}
      </aside>
      <main className={styles.main}>{children}</main>
    </div>
  );
}
