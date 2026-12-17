import { type FormEvent, useCallback, useEffect, useMemo, useState } from "react"
import { KeyRound, Save, Trash2 } from "lucide-react"
import { toast } from "sonner"
import { useTranslation } from "react-i18next"

import { formatTime } from "@/admin-format"
import type { SandboxServiceDefault } from "@/admin-types"
import { findSandboxRegionByAPIURL, useSandboxRegions } from "@/components/sandbox-catalog-utils"
import appI18n from "@/i18n"
import {
  availableSandboxAudienceAccounts,
  normalizeSandboxAudienceLogin,
  sandboxServiceDefaultAPIURL,
  sandboxServiceDefaultStatus,
} from "@/components/sandbox-service-default-utils"
import { ServiceDefaultAudience, ServiceDefaultHeader, ServiceDefaultSwitch } from "@/components/service-default-controls"
import { Button } from "@/components/ui/button"
import { Card, CardContent } from "@/components/ui/card"
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"

type Request = (url: string, options?: RequestInit) => Promise<unknown>

const emptyConfig: SandboxServiceDefault = {
  enabled: false,
  configured: false,
  audience_mode: "all",
  audiences: [],
  available_accounts: [],
  api_url: "",
  api_key: { configured: false },
}


export function SandboxServiceDefaultSection({ request }: { request: Request }) {
  const sandboxRegions = useSandboxRegions()
  const { t, i18n } = useTranslation()
  const [config, setConfig] = useState<SandboxServiceDefault>(emptyConfig)
  const [enabled, setEnabled] = useState(false)
  const [audienceMode, setAudienceMode] = useState<"all" | "selected">("all")
  const [candidateLogin, setCandidateLogin] = useState("")
  const [apiURL, setAPIURL] = useState("")
  const [apiKey, setAPIKey] = useState("")
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [deleting, setDeleting] = useState(false)
  const [audienceMutating, setAudienceMutating] = useState(false)
  const [removeOpen, setRemoveOpen] = useState(false)
  const [error, setError] = useState("")

  const applyConfig = useCallback((next: SandboxServiceDefault) => {
    const normalized = {
      ...emptyConfig,
      ...(next || {}),
      audiences: next?.audiences ?? [],
      available_accounts: next?.available_accounts ?? [],
    }
    setConfig(normalized)
    setEnabled(Boolean(normalized.enabled))
    setAudienceMode(normalized.audience_mode === "selected" ? "selected" : "all")
    setCandidateLogin("")
    setAPIURL(sandboxServiceDefaultAPIURL(normalized.api_url || "", sandboxRegions))
    setAPIKey("")
  }, [sandboxRegions])

  const load = useCallback(async () => {
    setLoading(true)
    setError("")
    try {
      applyConfig((await request("/admin/api/sandbox-service-default")) as SandboxServiceDefault)
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : appI18n.t("admin.loadSandboxDefaultFailed"))
    } finally {
      setLoading(false)
    }
  }, [applyConfig, request])

  useEffect(() => {
    void load()
  }, [load])

  const selectedRegion = useMemo(() => findSandboxRegionByAPIURL(sandboxRegions, apiURL), [sandboxRegions, apiURL])
  const availableAccounts = useMemo(
    () => availableSandboxAudienceAccounts(config.available_accounts, config.audiences),
    [config.available_accounts, config.audiences],
  )
  const status = sandboxServiceDefaultStatus(config)
  const busy = loading || saving || deleting || audienceMutating

  const save = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (enabled && !apiURL.trim()) {
      setError(t("admin.sandboxDefaultRegionRequired"))
      return
    }
    if (enabled && !config.api_key.configured && !apiKey.trim()) {
      setError(t("admin.sandboxDefaultAPIKeyRequired"))
      return
    }
    setSaving(true)
    setError("")
    try {
      const next = (await request("/admin/api/sandbox-service-default", {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          enabled,
          audience_mode: audienceMode,
          api_url: apiURL.trim(),
          api_key: apiKey.trim(),
        }),
      })) as SandboxServiceDefault
      applyConfig(next)
      toast.success(t("admin.sandboxDefaultSaved"))
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("admin.saveSandboxDefaultFailed"))
    } finally {
      setSaving(false)
    }
  }

  const addAudience = async () => {
    const accountLogin = normalizeSandboxAudienceLogin(candidateLogin)
    if (!accountLogin) return
    setAudienceMutating(true)
    setError("")
    try {
      const next = (await request("/admin/api/sandbox-service-default/audiences", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ account_login: accountLogin }),
      })) as SandboxServiceDefault
      setConfig(next)
      setCandidateLogin("")
      toast.success(t("admin.githubAccountAdded"))
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("admin.addGitHubAccountFailed"))
    } finally {
      setAudienceMutating(false)
    }
  }

  const removeAudience = async (id: number) => {
    setAudienceMutating(true)
    setError("")
    try {
      const next = (await request(`/admin/api/sandbox-service-default/audiences/${encodeURIComponent(String(id))}`, {
        method: "DELETE",
      })) as SandboxServiceDefault
      setConfig(next)
      toast.success(t("admin.githubAccountRemoved"))
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("admin.removeGitHubAccountFailed"))
    } finally {
      setAudienceMutating(false)
    }
  }

  const removeAPIKey = async () => {
    setDeleting(true)
    setError("")
    try {
      const next = (await request("/admin/api/sandbox-service-default/api-key", {
        method: "DELETE",
      })) as SandboxServiceDefault
      applyConfig(next)
      setRemoveOpen(false)
      toast.success(t("admin.sandboxAPIKeyRemoved"))
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("admin.removeSandboxAPIKeyFailed"))
    } finally {
      setDeleting(false)
    }
  }

  return (
    <Card className="min-w-0 gap-0 py-0">
      <ServiceDefaultHeader
        title={t("admin.sandboxDefault")}
        description={t("admin.sandboxDefaultDescription")}
        status={status}
        onRefresh={load}
        busy={busy}
        loading={loading}
      />

      <form onSubmit={save}>
        <CardContent className="grid gap-6 p-5">
          <ServiceDefaultSwitch
            id="sandbox-default-enabled"
            label={t("admin.enableFallback")}
            description={t("admin.fallbackPrecedence")}
            enabled={enabled}
            busy={busy}
            onChange={checked => {
              setEnabled(checked)
              setError("")
            }}
          />

          <ServiceDefaultAudience
            groupLabel={t("admin.sandboxDefaultAvailability")}
            audienceMode={audienceMode}
            setAudienceMode={mode => {
              setAudienceMode(mode)
              setError("")
            }}
            audiences={config.audiences}
            availableAccounts={availableAccounts}
            candidateLogin={candidateLogin}
            setCandidateLogin={setCandidateLogin}
            addAudience={addAudience}
            removeAudience={account => removeAudience(account.id)}
            busy={busy}
          />

          <div className="grid gap-5 xl:grid-cols-[minmax(240px,0.8fr)_minmax(300px,1.2fr)]">
            <div className="grid min-w-0 content-start gap-2">
              <Label htmlFor="sandbox-default-region">{t("common.region")}</Label>
              <Select
                value={selectedRegion?.id ?? ""}
                onValueChange={(regionID) => {
                  const region = sandboxRegions.find((item) => item.id === regionID)
                  setAPIURL(region?.apiURL ?? "")
                  setError("")
                }}
                disabled={busy}
              >
                <SelectTrigger id="sandbox-default-region" className="w-full">
                  {selectedRegion ? (
                    <span className="truncate">{selectedRegion.label}</span>
                  ) : apiURL ? (
                    <span className="truncate">{t("admin.savedEndpoint")}</span>
                  ) : (
                    <SelectValue placeholder={t("admin.selectRegion")} />
                  )}
                </SelectTrigger>
                <SelectContent>
                  {sandboxRegions.map((region) => (
                    <SelectItem key={region.id} value={region.id} textValue={region.label}>
                      <span>{region.label}</span>
                      <span className="text-muted-foreground">{region.id}</span>
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>

            <div className="grid min-w-0 content-start gap-2">
              <Label htmlFor="sandbox-default-api-key">{t("common.apiKey")}</Label>
              <Input
                id="sandbox-default-api-key"
                type="password"
                value={apiKey}
                onChange={(event) => setAPIKey(event.target.value)}
                placeholder={config.api_key.configured ? t("admin.apiKeyReplacementPlaceholder") : t("admin.apiKeyPlaceholder")}
                autoComplete="new-password"
                disabled={busy}
              />
              <p className="text-sm text-muted-foreground">
                {config.api_key.configured
                  ? config.api_key.updated_at
                    ? t("admin.encryptedKeySavedAt", { time: formatTime(config.api_key.updated_at, i18n.resolvedLanguage) })
                    : t("admin.encryptedKeySaved")
                  : t("admin.noGlobalAPIKey")}
              </p>
            </div>
          </div>

          {error ? (
            <div className="rounded-md border border-destructive/30 bg-destructive/10 px-3 py-2 text-sm text-destructive">
              {error}
            </div>
          ) : null}

          <div className="flex flex-wrap items-center justify-between gap-3 border-t pt-5">
            <div className="flex min-w-0 items-center gap-2 text-sm text-muted-foreground">
              <KeyRound className="size-4 shrink-0" />
              <span className="truncate">{apiURL || t("admin.noEndpoint")}</span>
            </div>
            <div className="flex flex-wrap gap-2">
              {config.api_key.configured ? (
                <Button type="button" variant="outline" onClick={() => setRemoveOpen(true)} disabled={busy}>
                  <Trash2 className="size-4" />
                  {t("admin.removeAPIKey")}
                </Button>
              ) : null}
              <Button type="submit" disabled={busy || (enabled && (!apiURL.trim() || (!config.api_key.configured && !apiKey.trim())))}>
                <Save className="size-4" />
                {saving ? t("admin.saving") : t("admin.saveSettings")}
              </Button>
            </div>
          </div>
        </CardContent>
      </form>

      <Dialog open={removeOpen} onOpenChange={(open) => !deleting && setRemoveOpen(open)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("admin.removeGlobalAPIKeyTitle")}</DialogTitle>
            <DialogDescription>
              {t("admin.removeGlobalAPIKeyDescription")}
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <DialogClose asChild>
              <Button type="button" variant="outline" disabled={deleting}>
                {t("common.cancel")}
              </Button>
            </DialogClose>
            <Button type="button" variant="destructive" onClick={() => void removeAPIKey()} disabled={deleting}>
              <Trash2 className="size-4" />
              {deleting ? t("admin.removing") : t("admin.removeAPIKey")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </Card>
  )
}
