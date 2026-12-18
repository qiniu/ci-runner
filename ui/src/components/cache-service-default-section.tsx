import { useCallback, useEffect, useState } from "react"
import { KeyRound, Save, Trash2 } from "lucide-react"
import { useTranslation } from "react-i18next"
import { toast } from "sonner"

import type { SandboxAudienceAccount } from "@/admin-types"
import type { SandboxCatalogRequest } from "@/components/sandbox-catalog-utils"
import { availableSandboxAudienceAccounts, normalizeSandboxAudienceLogin, sandboxAudienceIdentityKey, sandboxServiceDefaultStatus } from "@/components/sandbox-service-default-utils"
import { ServiceDefaultAudience, ServiceDefaultHeader, ServiceDefaultSwitch } from "@/components/service-default-controls"
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { Button } from "@/components/ui/button"
import { Card, CardContent } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { AppLink } from "@/components/app-link"

type CacheDefault = {
  revision: string
  enabled: boolean
  configured: boolean
  unreadable: boolean
  region: string
  endpoint: string
  confirmed_region: string
  bucket: string
  prefix: string
  audience_mode: "all" | "selected"
  audiences: SandboxAudienceAccount[]
  available_accounts: SandboxAudienceAccount[]
}

const endpoint = "/admin/api/cache-service-default"

export function CacheServiceDefaultSection({ request }: { request: SandboxCatalogRequest }) {
  const { t } = useTranslation()
  const [draft, setDraft] = useState<CacheDefault>()
  const [confirmed, setConfirmed] = useState(false)
  const [active, setActive] = useState(false)
  const [query, setQuery] = useState("")
  const [pending, setPending] = useState("")
  const [removeOpen, setRemoveOpen] = useState(false)
  const busy = !!pending
  const [error, setError] = useState("")
  const [ak, setAK] = useState("")
  const [sk, setSK] = useState("")

  const update = useCallback(async (method: string, body?: unknown, signal?: AbortSignal) => {
    setPending(method)
    setError("")
    try {
      const data = await request(endpoint, {
        method, signal, headers: { "Content-Type": "application/json" }, body: JSON.stringify(body),
      }) as CacheDefault
      if (signal?.aborted) return
      setDraft({ ...data, audiences: data.audiences ?? [] })
      setActive(data.enabled)
      setConfirmed(false)
      setAK("")
      setSK("")
      setQuery("")
      setRemoveOpen(false)
      if (method === "PUT") toast.success(t("user.cacheS3SettingsSaved"))
      if (method === "DELETE") toast.success(t("user.cacheS3SettingsRemoved"))
    } catch (cause) {
      if (!signal?.aborted) setError(cause instanceof Error ? cause.message : t("user.cacheS3SaveFailed"))
    } finally {
      if (!signal?.aborted) setPending("")
    }
  }, [request, t])

  useEffect(() => {
    const controller = new AbortController()
    void update("GET", undefined, controller.signal)
    return () => controller.abort()
  }, [update])

  const available = availableSandboxAudienceAccounts(draft?.available_accounts ?? [], draft?.audiences ?? [])
  const missingAudience = draft?.enabled && draft.audience_mode === "selected" && !draft.audiences.length
  const keysReady = (draft?.configured && !ak && !sk) || (ak.trim() && sk.trim())

  const mapped = !!draft?.region && !!draft.endpoint
  const regionChanged = mapped && draft.configured && draft.confirmed_region !== draft.region
  const canSave = draft && !busy && !missingAudience && draft.bucket.trim() && keysReady &&
    ((!draft.enabled && draft.configured) || (mapped && (!regionChanged || confirmed)))

  const accountLabel = (account: SandboxAudienceAccount) =>
    `${account.account_login} · ${t("admin.githubAccountID", {
      type: account.account_type === "organization" ? t("admin.organization") : t("common.user"),
      id: account.github_account_id,
    })}`

  const addAudience = () => {
    if (!draft) return
    const login = normalizeSandboxAudienceLogin(query).toLowerCase()
    if (!login) return
    // Check the full directory so selecting one of two namesakes never
    // makes a bare login silently match the other one.
    const matches = (draft.available_accounts ?? []).filter(account => account.account_login.toLowerCase() === login)
    if (matches.length > 1) {
      setError(t("admin.cacheDefaultAmbiguous"))
      return
    }
    const owner = available.find(account => matches.length === 1
      ? sandboxAudienceIdentityKey(account) === sandboxAudienceIdentityKey(matches[0])
      : accountLabel(account) === query.trim())
    if (!owner) {
      setError(t("admin.cacheDefaultEmpty"))
      return
    }
    setDraft({ ...draft, audiences: [...draft.audiences, owner] })
    setQuery("")
    setError("")
  }

  return (
    <Card className="min-w-0 gap-0 py-0">
      <ServiceDefaultHeader
        title={t("admin.cacheDefaultTitle")}
        description={t("admin.cacheDefaultDescription")}
        status={sandboxServiceDefaultStatus({ configured: !!draft?.configured && mapped && !regionChanged, enabled: active })}
        onRefresh={() => void update("GET")}
        busy={busy}
        loading={pending === "GET"}
      />
      {!draft && error && <p role="alert" className="p-5 text-sm text-destructive">{error}</p>}
      {draft && (
        <form onSubmit={event => {
          event.preventDefault()
          if (!canSave) return
          const { revision, enabled, bucket, prefix, audience_mode, audiences } = draft
          void update("PUT", { revision, enabled, bucket, prefix, audience_mode, audiences, confirm_region: confirmed, access_key_id: ak, secret_access_key: sk })
        }}>
          <CardContent className="grid gap-6 p-5">
            {draft.unreadable && <p role="alert" className="text-sm text-destructive">{t("admin.cacheDefaultUnreadable")}</p>}
            <ServiceDefaultSwitch
              id="cache-enabled"
              label={t("admin.cacheDefaultEnable")}
              description={t("admin.cacheDefaultPrecedence")}
              enabled={draft.enabled}
              busy={busy}
              onChange={enabled => setDraft({ ...draft, enabled })}
            />

            <ServiceDefaultAudience
              suggestionValue={accountLabel}
              groupLabel={t("admin.cacheDefaultAudience")}
              audienceMode={draft.audience_mode}
              setAudienceMode={audience_mode => {
                setDraft({ ...draft, audience_mode })
                setError("")
              }}
              audiences={draft.audiences}
              availableAccounts={available}
              candidateLogin={query}
              setCandidateLogin={value => {
                setQuery(value)
                setError("")
              }}
              addAudience={addAudience}
              removeAudience={owner => setDraft({ ...draft, audiences: draft.audiences.filter(a => a !== owner) })}
              busy={busy}
            />

            <fieldset disabled={busy} className="grid min-w-0 gap-5">
              <div className="grid gap-2">
                <div className="flex flex-wrap items-center justify-between gap-2 text-sm">
                  <span className="font-medium">{t("admin.cacheDefaultRegion")}</span>
                  <AppLink className="text-primary hover:underline" href="/admin/sandbox_service">{t("sidebar.sandboxService")}</AppLink>
                </div>
                {mapped ? (
                  <div className="flex flex-wrap gap-x-6 gap-y-1 rounded-md border bg-muted/40 px-3 py-2 text-sm text-muted-foreground">
                    <span><span className="font-medium text-foreground">{t("user.cacheS3Region")}</span> {draft.region}</span>
                    <span className="break-all"><span className="font-medium text-foreground">{t("user.cacheS3Endpoint")}</span> {draft.endpoint}</span>
                  </div>
                ) : (
                  <p role="alert" className="rounded-md border border-destructive/30 bg-destructive/10 px-3 py-2 text-sm text-destructive">
                    {t("admin.cacheDefaultNoRegion")}
                  </p>
                )}
                {regionChanged && (
                  <div className="grid gap-2 rounded-md border border-amber-500/30 bg-amber-500/10 p-3 text-sm">
                    <p>{t("admin.cacheDefaultChanged", { previous: draft.confirmed_region, region: draft.region })}</p>
                    <Label>
                      <input type="checkbox" checked={confirmed} onChange={event => setConfirmed(event.target.checked)} />
                      {t("admin.cacheDefaultConfirm", { region: draft.region })}
                    </Label>
                  </div>
                )}
              </div>
              <div className="grid gap-5 xl:grid-cols-2">
                <Label className="grid min-w-0 content-start gap-2">{t("user.cacheS3Bucket")}
                  <Input required value={draft.bucket} placeholder={t("user.cacheS3BucketPlaceholder")} onChange={e => {
                    setConfirmed(false)
                    setDraft({ ...draft, bucket: e.target.value })
                  }} />
                </Label>
                <Label className="grid min-w-0 content-start gap-2">{t("user.cacheS3Prefix")}
                  <Input value={draft.prefix} placeholder={t("user.cacheS3PrefixPlaceholder")} onChange={e => setDraft({ ...draft, prefix: e.target.value })} />
                </Label>
              </div>
              <div className="grid gap-5 xl:grid-cols-2">
                <Label className="grid min-w-0 content-start gap-2">{t("user.cacheS3AccessKeyID")}
                  <Input type="password" autoComplete="new-password" required={!draft.configured || !!sk} placeholder={draft.configured ? t("user.cacheS3AccessKeyIDPlaceholderNew") : t("user.cacheS3AccessKeyIDPlaceholder")} value={ak} onChange={e => setAK(e.target.value)} />
                </Label>
                <Label className="grid min-w-0 content-start gap-2">{t("user.cacheS3SecretAccessKey")}
                  <Input type="password" autoComplete="new-password" required={!draft.configured || !!ak} placeholder={draft.configured ? t("user.cacheS3SecretAccessKeyPlaceholderNew") : t("user.cacheS3SecretAccessKeyPlaceholder")} value={sk} onChange={e => setSK(e.target.value)} />
                </Label>
              </div>
              {draft.configured && <p className="text-sm text-muted-foreground">{t("admin.cacheDefaultKeys")}</p>}
            </fieldset>

            {error && (
              <div role="alert" className="rounded-md border border-destructive/30 bg-destructive/10 px-3 py-2 text-sm text-destructive">
                {error}
              </div>
            )}

            <div className="flex flex-wrap items-center justify-between gap-3 border-t pt-5">
              <div className="flex min-w-0 items-center gap-2 text-sm text-muted-foreground">
                <KeyRound className="size-4 shrink-0" />
                <span>{draft.configured ? t("admin.encryptedKeySaved") : t("user.cacheS3NotConfigured")}</span>
              </div>
              <div className="flex flex-wrap gap-2">
                {(draft.configured || draft.unreadable) && (
                  <Button type="button" variant="outline" onClick={() => setRemoveOpen(true)} disabled={busy}>
                    <Trash2 className="size-4" />
                    {t("admin.cacheDefaultRemove")}
                  </Button>
                )}
                <Button type="submit" disabled={!canSave}>
                  <Save className="size-4" />
                  {pending === "PUT" ? t("admin.saving") : t("admin.saveSettings")}
                </Button>
              </div>
            </div>
          </CardContent>
        </form>
      )}
      <Dialog open={removeOpen} onOpenChange={open => !busy && setRemoveOpen(open)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("admin.cacheDefaultRemove")}</DialogTitle>
            <DialogDescription>{t("admin.cacheDefaultDelete")}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <DialogClose asChild>
              <Button type="button" variant="outline" disabled={busy}>{t("common.cancel")}</Button>
            </DialogClose>
            <Button type="button" variant="destructive" disabled={busy} onClick={() => {
              setRemoveOpen(false)
              void update("DELETE", { revision: draft?.revision })
            }}>
              <Trash2 className="size-4" />
              {t("common.delete")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </Card>
  )
}
