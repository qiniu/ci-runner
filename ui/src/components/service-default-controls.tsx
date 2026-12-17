import { useId } from "react"
import { Building2, Plus, RefreshCw, ShieldCheck, UserRound, X } from "lucide-react"
import { useTranslation } from "react-i18next"

import type { SandboxAudienceAccount } from "@/admin-types"
import { normalizeSandboxAudienceLogin, sandboxAudienceIdentityKey, sandboxServiceDefaultStatus } from "@/components/sandbox-service-default-utils"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Switch } from "@/components/ui/switch"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { cn } from "@/lib/utils"

export function ServiceDefaultHeader({ title, description, status, onRefresh, busy, loading }: {
  title: string
  description: string
  status: ReturnType<typeof sandboxServiceDefaultStatus>
  onRefresh: () => void
  busy: boolean
  loading: boolean
}) {
  const { t } = useTranslation()
  return (
    <CardHeader className="border-b px-5 py-4">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
        <div className="min-w-0">
          <CardTitle className="flex items-center gap-2 text-base">
            <ShieldCheck className="size-4 text-primary" />
            {title}
          </CardTitle>
          <CardDescription className="mt-1">
            {description}
          </CardDescription>
        </div>
        <div className="flex items-center gap-2">
          <Badge variant={status === "Enabled" ? "success" : status === "Incomplete" ? "warning" : "outline"}>
            {t(status === "Enabled" ? "admin.sandboxDefaultEnabled" : status === "Incomplete" ? "admin.sandboxDefaultIncomplete" : "admin.sandboxDefaultDisabled")}
          </Badge>
          <Button type="button" variant="outline" size="icon" onClick={onRefresh} disabled={busy} aria-label={t("common.refresh")} title={t("common.refresh")}>
            <RefreshCw className={cn("size-4", loading && "animate-spin")} />
          </Button>
        </div>
      </div>
    </CardHeader>
  )
}

export function ServiceDefaultSwitch({ id, label, description, enabled, busy, onChange }: {
  id: string
  label: string
  description: string
  enabled: boolean
  busy: boolean
  onChange: (enabled: boolean) => void
}) {
  return (
    <div className="flex flex-col gap-3 border-b pb-5 sm:flex-row sm:items-center sm:justify-between">
      <div className="min-w-0">
        <Label htmlFor={id} className="text-sm font-medium">
          {label}
        </Label>
        <p className="mt-1 text-sm text-muted-foreground">
          {description}
        </p>
      </div>
      <Switch
        id={id}
        checked={enabled}
        onCheckedChange={onChange}
        disabled={busy}
      />
    </div>
  )
}

type Mode = "all" | "selected"

export function ServiceDefaultAudience<T extends SandboxAudienceAccount>({
  groupLabel, audienceMode, setAudienceMode, audiences, availableAccounts,
  suggestionValue, candidateLogin, setCandidateLogin, addAudience, removeAudience, busy,
}: {
  groupLabel: string
  audienceMode: Mode
  setAudienceMode: (mode: Mode) => void
  audiences: T[]
  availableAccounts: SandboxAudienceAccount[]
  suggestionValue?: (account: SandboxAudienceAccount) => string
  candidateLogin: string
  setCandidateLogin: (login: string) => void
  addAudience: () => void
  removeAudience: (account: T) => void
  busy: boolean
}) {
  const { t } = useTranslation()
  const suggestions = useId()
  return (
    <div className="grid gap-4 border-b pb-5">
      <div className="flex min-w-0 flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div className="min-w-0">
          <Label className="text-sm font-medium">{t("admin.availability")}</Label>
          <p className="mt-1 text-sm text-muted-foreground">
            {t("admin.availabilityDescription")}
          </p>
        </div>
        <div className="inline-flex max-w-full self-start rounded-md border bg-muted/30 p-0.5 sm:shrink-0 sm:self-auto" role="radiogroup" aria-label={groupLabel}>
          {(["all", "selected"] as const).map((mode) => (
            <Button
              key={mode}
              type="button"
              size="sm"
              variant="ghost"
              role="radio"
              aria-checked={audienceMode === mode}
              className={cn("h-8 rounded-[5px] px-3", audienceMode === mode && "bg-background shadow-sm hover:bg-background")}
              onClick={() => setAudienceMode(mode)}
              disabled={busy}
            >
              {mode === "all" ? t("admin.allAccounts") : t("admin.selectedAccounts")}
            </Button>
          ))}
        </div>
      </div>

      {audienceMode === "selected" ? (
        <div className="grid min-w-0 gap-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="text-sm font-medium">
              {audiences.length === 0
                ? t("admin.noGitHubAccountsSelected")
                : t("admin.availableSelectedAccounts", { count: audiences.length })}
            </span>
            {audiences.length === 0 ? <Badge variant="warning">{t("admin.matchesNobody")}</Badge> : null}
          </div>
          <div className="flex min-w-0 gap-2">
            <Input
              value={candidateLogin}
              onChange={(event) => setCandidateLogin(event.target.value)}
              onKeyDown={(event) => {
                if (event.key === "Enter" && !event.nativeEvent.isComposing) {
                  event.preventDefault()
                  if (normalizeSandboxAudienceLogin(candidateLogin)) void addAudience()
                }
              }}
              list={suggestions}
              aria-label={t("admin.githubAccount")}
              placeholder={t("admin.githubAccountPlaceholder")}
              autoComplete="off"
              disabled={busy}
            />
            <datalist id={suggestions}>
              {availableAccounts.map((account) => (
                <option key={sandboxAudienceIdentityKey(account)} value={suggestionValue?.(account) ?? account.account_login}>
                  {account.account_type === "organization" ? t("admin.organization") : t("common.user")}
                </option>
              ))}
            </datalist>
            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  type="button"
                  size="icon"
                  variant="outline"
                  onClick={() => void addAudience()}
                  disabled={busy || !normalizeSandboxAudienceLogin(candidateLogin)}
                >
                  <Plus className="size-4" />
                  <span className="sr-only">{t("admin.addGitHubAccount")}</span>
                </Button>
              </TooltipTrigger>
              <TooltipContent>{t("admin.addGitHubAccount")}</TooltipContent>
            </Tooltip>
          </div>

          {audiences.length > 0 ? (
            <div className="divide-y rounded-md border">
              {audiences.map((audience) => (
                <div key={sandboxAudienceIdentityKey(audience)} className="flex min-w-0 items-center gap-3 px-3 py-2.5">
                  {audience.account_type === "organization" ? (
                    <Building2 className="size-4 shrink-0 text-muted-foreground" />
                  ) : (
                    <UserRound className="size-4 shrink-0 text-muted-foreground" />
                  )}
                  <div className="min-w-0 flex-1">
                    <div className="truncate text-sm font-medium">{audience.account_login}</div>
                    <div className="truncate text-xs text-muted-foreground">
                      {t("admin.githubAccountID", {
                        type: audience.account_type === "organization" ? t("admin.organization") : t("common.user"),
                        id: audience.github_account_id,
                      })}
                    </div>
                  </div>
                  <Tooltip>
                    <TooltipTrigger asChild>
                      <Button type="button" size="icon" variant="ghost" className="size-8" onClick={() => void removeAudience(audience)} disabled={busy}>
                        <X className="size-4" />
                        <span className="sr-only">{t("admin.removeNamedAccount", { login: audience.account_login })}</span>
                      </Button>
                    </TooltipTrigger>
                    <TooltipContent>{t("admin.removeAccount")}</TooltipContent>
                  </Tooltip>
                </div>
              ))}
            </div>
          ) : (
            <p className="text-sm text-muted-foreground">
              {t("admin.noSelectedGitHubAccounts")}
            </p>
          )}
        </div>
      ) : null}
    </div>
  )
}
