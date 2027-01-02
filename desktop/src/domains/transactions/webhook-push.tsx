import { useState, useEffect } from "react";
import { fetch } from "@tauri-apps/plugin-http";
import { Send, CheckCircle2, AlertCircle, Loader2, Globe } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Popover,
  PopoverTrigger,
  PopoverPopup,
  PopoverTitle,
} from "@/components/ui/popover";
import { MpesaTransaction } from "./types";
import { buildWebhookBody, buildWebhookHeaders, getDeviceId, isTestTransaction } from "./webhook-payload";

export const WEBHOOK_STORAGE_KEY_URL = "pesacast:webhook-push-url";
export const WEBHOOK_STORAGE_KEY_TOKEN = "pesacast:webhook-push-token";
export const WEBHOOK_STORAGE_KEY_AUTO_PUSH = "pesacast:webhook-auto-push";

const STORAGE_KEY_URL = WEBHOOK_STORAGE_KEY_URL;
const STORAGE_KEY_TOKEN = WEBHOOK_STORAGE_KEY_TOKEN;

type PushStatus = "idle" | "loading" | "success" | "error";

interface WebhookPushProps {
  transactions: MpesaTransaction[];
  filteredTransactions: MpesaTransaction[];
}

export function WebhookPush({
  transactions: allShown,
  filteredTransactions: filteredShown,
}: WebhookPushProps) {
  const transactions = allShown.filter((txn) => !isTestTransaction(txn));
  const filteredTransactions = filteredShown.filter((txn) => !isTestTransaction(txn));
  const [url, setUrl] = useState(
    () => localStorage.getItem(STORAGE_KEY_URL) ?? "",
  );
  const [token, setToken] = useState(
    () => localStorage.getItem(STORAGE_KEY_TOKEN) ?? "",
  );
  const [autoPush, setAutoPush] = useState(
    () => localStorage.getItem(WEBHOOK_STORAGE_KEY_AUTO_PUSH) === "true",
  );
  const [scope, setScope] = useState<"filtered" | "all">("filtered");
  const [status, setStatus] = useState<PushStatus>("idle");
  const [errorMessage, setErrorMessage] = useState("");
  const [responseInfo, setResponseInfo] = useState("");

  const isFiltered = filteredTransactions.length !== transactions.length;
  const targetTransactions =
    scope === "all" ? transactions : filteredTransactions;

  useEffect(() => {
    localStorage.setItem(STORAGE_KEY_URL, url);
  }, [url]);

  useEffect(() => {
    localStorage.setItem(STORAGE_KEY_TOKEN, token);
  }, [token]);

  useEffect(() => {
    localStorage.setItem(WEBHOOK_STORAGE_KEY_AUTO_PUSH, String(autoPush));
  }, [autoPush]);

  async function handlePush() {
    const trimmedUrl = url.trim();
    if (!trimmedUrl) return;

    setStatus("loading");
    setErrorMessage("");
    setResponseInfo("");

    const deviceId = getDeviceId();

    try {
      const res = await fetch(trimmedUrl, {
        method: "POST",
        headers: buildWebhookHeaders(token, deviceId, targetTransactions),
        body: JSON.stringify(buildWebhookBody(targetTransactions, deviceId)),
      });

      if (res.ok) {
        setStatus("success");
        setResponseInfo(`${res.status} ${res.statusText}`);
        setTimeout(() => {
          setStatus("idle");
          setResponseInfo("");
        }, 3000);
      } else {
        setStatus("error");
        setErrorMessage(`${res.status} ${res.statusText}`);
      }
    } catch (err) {
      setStatus("error");
      setErrorMessage(err instanceof Error ? err.message : String(err));
    }
  }

  return (
    <Popover>
      <PopoverTrigger
        render={
          <Button variant="outline" size="sm" className="gap-1.5">
            <Globe className="size-3.5" />
            Webhook
          </Button>
        }
      />
      <PopoverPopup side="bottom" align="end" className="w-72">
        <div className="flex flex-col gap-3">
          <div>
            <PopoverTitle>Webhook</PopoverTitle>
            <p className="mt-1 text-xs text-muted-foreground">
              Sends payment details to your software. No money moves.
            </p>
          </div>

          <div className="flex flex-col gap-1.5">
            <Label htmlFor="api-url" className="text-xs">
              Address
            </Label>
            <Input
              id="api-url"
              placeholder="https://shop.example.com/payments"
              value={url}
              onChange={(e) => setUrl((e.target as HTMLInputElement).value)}
              className="text-xs"
            />
          </div>

          <div className="flex flex-col gap-1.5">
            <Label htmlFor="api-token" className="text-xs">
              Access token
              <span className="ml-1 font-normal text-muted-foreground">
                (optional)
              </span>
            </Label>
            <Input
              id="api-token"
              type="password"
              placeholder="••••••••••••"
              value={token}
              onChange={(e) => setToken((e.target as HTMLInputElement).value)}
              className="text-xs"
            />
          </div>

          <div className="flex items-center gap-2 rounded-md border border-border bg-muted/40 px-3 py-2">
            <input
              id="auto-push"
              type="checkbox"
              checked={autoPush}
              onChange={(e) => setAutoPush((e.target as HTMLInputElement).checked)}
              className="accent-primary"
            />
            <label
              htmlFor="auto-push"
              className="cursor-pointer text-xs font-medium leading-none"
            >
              Send new ones automatically
            </label>
          </div>

          <div className="flex flex-col gap-1.5">
            <span className="text-xs font-medium text-foreground">
              Which payments
            </span>
            <div className="flex flex-col gap-1">
              <label className="flex cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 text-sm hover:bg-accent/50">
                <input
                  type="radio"
                  name="push-scope"
                  value="filtered"
                  checked={scope === "filtered"}
                  onChange={() => setScope("filtered")}
                  className="accent-primary"
                />
                <span>
                  {isFiltered ? "These results" : "All payments"}
                  <span className="ml-1.5 text-xs text-muted-foreground">
                    ({filteredTransactions.length})
                  </span>
                </span>
              </label>
              {isFiltered && (
                <label className="flex cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 text-sm hover:bg-accent/50">
                  <input
                    type="radio"
                    name="push-scope"
                    value="all"
                    checked={scope === "all"}
                    onChange={() => setScope("all")}
                    className="accent-primary"
                  />
                  <span>
                    All payments
                    <span className="ml-1.5 text-xs text-muted-foreground">
                      ({transactions.length})
                    </span>
                  </span>
                </label>
              )}
            </div>
          </div>

          {status === "error" && (
            <div className="flex items-start gap-2 rounded-md border border-destructive/30 bg-destructive/8 px-3 py-2">
              <AlertCircle className="mt-0.5 size-3.5 shrink-0 text-destructive" />
              <span className="text-xs text-destructive">{errorMessage}</span>
            </div>
          )}

          {status === "success" && (
            <div className="flex items-center gap-2 rounded-md border border-success/30 bg-success/8 px-3 py-2">
              <CheckCircle2 className="size-3.5 shrink-0 text-success-foreground" />
              <span className="text-xs text-success-foreground">
                Sent ({responseInfo})
              </span>
            </div>
          )}

          <Button
            variant="default"
            size="sm"
            onClick={handlePush}
            disabled={
              !url.trim() ||
              targetTransactions.length === 0 ||
              status === "loading"
            }
          >
            {status === "loading" ? (
              <>
                <Loader2 className="size-3.5 animate-spin" />
                Sending…
              </>
            ) : (
              <>
                <Send className="size-3.5" />
                Send details of {targetTransactions.length} payment
                {targetTransactions.length !== 1 ? "s" : ""}
              </>
            )}
          </Button>
        </div>
      </PopoverPopup>
    </Popover>
  );
}
