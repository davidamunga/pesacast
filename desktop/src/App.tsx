import { useEffect } from "react";
import { Moon, Sun } from "lucide-react";
import packageJson from "../package.json";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Tabs, TabsList, TabsTab, TabsPanel } from "@/components/ui/tabs";
import { useMpesaTransactions } from "@/domains/transactions/useMpesaTransactions";
import { TransactionFeed } from "@/domains/transactions/feed";
import { useBle } from "@/domains/connection/useBle";
import { useWifi } from "@/domains/connection/useWifi";
import { BluetoothSection } from "@/domains/connection/bluetooth-section";
import { WifiSection } from "@/domains/connection/wifi-section";
import { StatusBadge } from "@/components/ui/status-badge";
import { ScrollArea } from "@/components/ui/scroll-area";
import { useTheme } from "@/hooks/use-theme";
import { ensureNotificationPermission } from "@/hooks/use-notification-permission";
import { UpdateBanner } from "@/domains/updater/update-banner";
import { PersistenceSettings } from "@/domains/persistence/persistence-settings";
import { WsServerInfo } from "@/domains/ws-server/ws-server-info";

function App() {
  const { isDark, setIsDark } = useTheme();
  const { transactions } = useMpesaTransactions();
  const ble = useBle();
  const wifi = useWifi();
  useEffect(() => {
    ensureNotificationPermission();
  }, []);

  return (
    <div className="flex h-screen flex-col bg-background text-foreground">
      <header className="flex shrink-0 items-center justify-between border-b border-border px-4 py-2.5">
        <div className="flex items-center gap-2.5">
          <div className="flex size-8 items-center justify-center rounded-lg bg-primary text-primary-foreground">
            <img src="/logo.png" alt="PesaCast" className="size-8" />
          </div>
          <div>
            <h1 className="font-heading text-sm font-semibold leading-none">
              PesaCast
            </h1>
            <p className="mt-0.5 text-[11px] text-muted-foreground">
              M-PESA payments on your computer
            </p>
          </div>
        </div>
        <div className="flex items-center gap-2">
          <WsServerInfo />
          <PersistenceSettings />
          <StatusBadge
            status={ble.bleStatus}
            label={ble.bleStatus === "connected" ? "Bluetooth" : "Bluetooth off"}
          />
          <StatusBadge
            status={wifi.wifiStatus}
            label={wifi.wifiStatus === "connected" ? "Wi-Fi" : "Wi-Fi off"}
          />
          <Button
            variant="ghost"
            size="icon-sm"
            onClick={() => setIsDark((d) => !d)}
            aria-label="Toggle theme"
          >
            {isDark ? <Sun /> : <Moon />}
          </Button>
        </div>
      </header>

      <Tabs
        defaultValue="feed"
        className="flex min-h-0 flex-1 flex-col gap-0 px-4 pt-3"
      >
        <TabsList className="w-full">
          <TabsTab value="feed" className="flex-1">
            Payments
            {transactions.length > 0 && (
              <Badge className="ml-1.5" size="sm">
                {transactions.length}
              </Badge>
            )}
          </TabsTab>
          <TabsTab value="connect" className="flex-1">
            Connect
          </TabsTab>
        </TabsList>

        <TabsPanel value="feed" className="mt-3 min-h-0 flex-1">
          <TransactionFeed transactions={transactions} />
        </TabsPanel>

        <TabsPanel value="connect" className="mt-3 min-h-0 flex-1">
          <ScrollArea className="h-full">
            <div className="flex flex-col gap-4 pb-4">
              <BluetoothSection {...ble} />
              <WifiSection {...wifi} />
            </div>
          </ScrollArea>
        </TabsPanel>
      </Tabs>

      <footer className="flex items-center justify-center shrink-0 border-t border-border px-4 py-2 text-center text-[11px] text-muted-foreground">
        <div>Made by&nbsp;</div>
        <a
          href="https://x.com/davidamunga_"
          target="_blank"
          rel="noopener noreferrer"
          className="underline underline-offset-2 hover:text-foreground"
        >
          David Amunga
        </a>
        <div>&nbsp;·&nbsp;</div>
        <a
          href="https://github.com/davidamunga/pesacast"
          target="_blank"
          rel="noopener noreferrer"
          className="underline underline-offset-2 hover:text-foreground"
        >
          GitHub
        </a>
        <div>&nbsp;·&nbsp;</div>
        <span>v{packageJson.version}</span>
        <UpdateBanner />
      </footer>
    </div>
  );
}

export default App;
