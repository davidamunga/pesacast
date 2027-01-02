import { Bluetooth, BluetoothConnected, BluetoothOff } from "lucide-react";
import { BleDevice } from "@mnlphlp/plugin-blec";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardHeader,
  CardTitle,
  CardDescription,
  CardPanel,
  CardAction,
} from "@/components/ui/card";
import { StatusBadge } from "../../components/ui/status-badge";
import { TransportStatus } from "./types";

interface BluetoothSectionProps {
  bleStatus: TransportStatus;
  bleDevices: BleDevice[];
  selectedBleDevice: string | null;
  isScanning: boolean;
  scanBle: () => Promise<void>;
  connectBle: (address: string) => Promise<void>;
  disconnectBle: () => Promise<void>;
}

export function BluetoothSection({
  bleStatus,
  bleDevices,
  selectedBleDevice,
  isScanning,
  scanBle,
  connectBle,
  disconnectBle,
}: BluetoothSectionProps) {
  return (
    <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-2">
              {bleStatus === "connected" ? (
                <BluetoothConnected className="size-4 opacity-70" />
              ) : bleStatus === "error" ? (
                <BluetoothOff className="size-4 opacity-70" />
              ) : (
                <Bluetooth className="size-4 opacity-70" />
              )}
              Bluetooth
            </CardTitle>
            <CardDescription>
              On the phone, open Destinations, then A computer, and tap Use
              Bluetooth. Then press Find my phone.
            </CardDescription>
            <CardAction>
              <StatusBadge status={bleStatus} label={bleStatus} />
            </CardAction>
          </CardHeader>
          <CardPanel className="flex flex-col gap-3 pt-0">
            {bleStatus === "connected" ? (
              <Button variant="destructive" onClick={disconnectBle}>
                Disconnect
              </Button>
            ) : (
              <Button variant="default" onClick={scanBle} disabled={isScanning}>
                {isScanning ? "Looking…" : "Find my phone"}
              </Button>
            )}

            {bleDevices.length > 0 && bleStatus !== "connected" && (
              <ul className="flex flex-col gap-1.5">
                {bleDevices.map((d) => (
                  <li
                    key={d.address}
                    className="flex items-center justify-between gap-3 rounded-lg border border-border bg-muted/40 px-3 py-2"
                  >
                    <div className="flex min-w-0 flex-col">
                      <span className="truncate text-sm font-medium">
                        {d.name || "Unknown device"}
                      </span>
                      <span className="font-mono text-xs text-muted-foreground">
                        {d.address}
                      </span>
                    </div>
                    <Button
                      size="sm"
                      variant="outline"
                      onClick={() => connectBle(d.address)}
                      disabled={bleStatus === "connecting"}
                    >
                      {selectedBleDevice === d.address &&
                      bleStatus === "connecting"
                        ? "Connecting…"
                        : "Connect"}
                    </Button>
                  </li>
                ))}
              </ul>
            )}

            <p className="text-xs text-muted-foreground">
              Works up to about 10 metres. Some phones can’t connect this way,
              so use Wi-Fi then.
            </p>
          </CardPanel>
        </Card>
  );
}
