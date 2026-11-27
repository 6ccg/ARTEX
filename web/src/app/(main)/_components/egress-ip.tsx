"use client";

import { type ReactNode, useEffect, useState } from "react";

import { Globe2Icon, RefreshCwIcon } from "lucide-react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { CardDescription } from "@/components/ui/card";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { t } from "@/i18n";
import { api } from "@/lib/api";
import { setVisibleInterval } from "@/lib/polling";

export function EgressIP() {
  const [enabled, setEnabled] = useState(false);
  const [ip, setIP] = useState("");
  const [failed, setFailed] = useState(false);
  const [refresh, setRefresh] = useState(0);

  useEffect(() => {
    let stopped = false;
    const load = () =>
      api
        .settings()
        .then((s) => {
          if (!stopped) setEnabled(!!s.show_egress_ip);
        })
        .catch(() => undefined);
    const changed = () => {
      void load();
      setRefresh((v) => v + 1);
    };
    void load();
    window.addEventListener("artex-egress-settings", changed);
    return () => {
      stopped = true;
      window.removeEventListener("artex-egress-settings", changed);
    };
  }, []);

  useEffect(() => {
    if (!enabled) return;
    if (refresh > 0) {
      setIP("");
      setFailed(false);
    }
    let stopped = false;
    let running = false;
    const probe = async () => {
      if (running) return;
      running = true;
      try {
        const result = await api.egressIP();
        if (!stopped) {
          setIP(result.ip);
          setFailed(false);
        }
      } catch {
        if (!stopped) {
          setIP("");
          setFailed(true);
        }
      } finally {
        running = false;
      }
    };
    void probe();
    const stop = setVisibleInterval(probe, 60_000);
    return () => {
      stopped = true;
      stop();
    };
  }, [enabled, refresh]);

  if (!enabled) return null;
  return (
    <div className="flex items-center gap-1 text-muted-foreground text-xs" role="status">
      <Globe2Icon className="size-3.5" />
      <span>
        {t("Exit IP")} · {failed ? t("Exit IP unavailable") : ip || "…"}
      </span>
      <Button
        variant="ghost"
        size="icon"
        className="size-6"
        aria-label={t("Refresh exit IP")}
        onClick={() => setRefresh((v) => v + 1)}
      >
        <RefreshCwIcon className="size-3" />
      </Button>
    </div>
  );
}

export function ProxyDescription({ mandatory, children }: { mandatory: boolean; children: ReactNode }) {
  return (
    <CardDescription>
      {mandatory
        ? t(
            "All outbound traffic is forced through this proxy. An empty or unavailable proxy blocks outbound traffic; there is no direct fallback.",
          )
        : children}
    </CardDescription>
  );
}

export function proxyPlaceholder(mandatory: boolean) {
  return mandatory
    ? "socks5://host:1080 or http://host:port"
    : t("socks5://user:pass@host:1080 or http://host:port (empty = direct)");
}

export function EgressIPSwitch() {
  const [enabled, setEnabled] = useState<boolean | null>(null);
  const [saving, setSaving] = useState(false);
  useEffect(() => {
    let cancelled = false;
    api
      .settings()
      .then((s) => {
        if (!cancelled) setEnabled(!!s.show_egress_ip);
      })
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, []);
  const save = (value: boolean) => {
    setSaving(true);
    api
      .setSettings({ show_egress_ip: value })
      .then((s) => {
        setEnabled(!!s.show_egress_ip);
        window.dispatchEvent(new Event("artex-egress-settings"));
      })
      .catch((error) => toast.error(String(error)))
      .finally(() => setSaving(false));
  };
  return (
    <div className="flex items-center justify-between gap-4 pt-2">
      <Label htmlFor="show-egress-ip">{t("Show exit IP in the header")}</Label>
      <Switch id="show-egress-ip" checked={!!enabled} disabled={enabled === null || saving} onCheckedChange={save} />
    </div>
  );
}
