/*
Copyright (C) 2023-2026 SuperMind

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

*/
import { ArrowsClockwiseIcon } from '@phosphor-icons/react'
import { useState, useEffect, useMemo, useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import {
  StatusBadge,
  dotColorMap,
  textColorMap,
} from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Progress } from '@/components/ui/progress'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import {
  getPublicPlans,
  getSelfSubscriptionFull,
  updateBillingPreference,
} from '@/features/subscriptions/api'
import { SubscriptionPurchaseDialog } from '@/features/subscriptions/components/dialogs/subscription-purchase-dialog'
import { formatDuration, formatResetPeriod } from '@/features/subscriptions/lib'
import type {
  PlanRecord,
  UserSubscriptionRecord,
} from '@/features/subscriptions/types'
import { toIntlLocale } from '@/i18n/languages'
import { formatQuota, formatUnitCount } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'

import type { PaymentMethod, TopupInfo } from '../types'

const PLAN_PREVIEW_COUNT = 3

interface SubscriptionPlansCardProps {
  topupInfo: TopupInfo | null
  userQuota?: number
  onPurchaseSuccess?: () => void | Promise<void>
}

function getEpayMethods(payMethods: PaymentMethod[] = []): PaymentMethod[] {
  return payMethods.filter(
    (m) => m?.type && m.type !== 'stripe' && m.type !== 'creem'
  )
}

function getBillingPreferenceLabel(
  preference: string,
  t: (key: string) => string
): string {
  switch (preference) {
    case 'subscription_first':
      return t('Subscription First')
    case 'wallet_first':
      return t('Wallet First')
    case 'subscription_only':
      return t('Subscription Only')
    case 'wallet_only':
      return t('Wallet Only')
    default:
      return preference
  }
}

export function SubscriptionPlansCard({
  topupInfo,
  userQuota,
  onPurchaseSuccess,
}: SubscriptionPlansCardProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)

  const [plans, setPlans] = useState<PlanRecord[]>([])
  const [showAllPlans, setShowAllPlans] = useState(false)
  const visiblePlans = showAllPlans ? plans : plans.slice(0, PLAN_PREVIEW_COUNT)
  const [activeSubscriptions, setActiveSubscriptions] = useState<
    UserSubscriptionRecord[]
  >([])
  const [allSubscriptions, setAllSubscriptions] = useState<
    UserSubscriptionRecord[]
  >([])
  const [billingPreference, setBillingPreference] =
    useState('subscription_first')
  const [loading, setLoading] = useState(true)
  const [refreshing, setRefreshing] = useState(false)

  const [purchaseOpen, setPurchaseOpen] = useState(false)
  const [selectedPlan, setSelectedPlan] = useState<PlanRecord | null>(null)

  const enableStripe = !!topupInfo?.enable_stripe_topup
  const enableCreem = !!topupInfo?.enable_creem_topup
  const enableWaffoPancake = !!topupInfo?.enable_waffo_pancake_topup
  const enableOnlineTopUp = !!topupInfo?.enable_online_topup
  const epayMethods = useMemo(
    () => getEpayMethods(topupInfo?.pay_methods),
    [topupInfo?.pay_methods]
  )

  const fetchPlans = useCallback(async () => {
    try {
      const res = requireServerSuccess(await getPublicPlans())
      if (res.success) {
        setPlans(res.data || [])
      }
    } catch (error) {
      handleServerError(error)
      setPlans([])
    }
  }, [])

  const fetchSelfSubscription = useCallback(async () => {
    try {
      const res = requireServerSuccess(await getSelfSubscriptionFull())
      if (res.success && res.data) {
        setBillingPreference(
          res.data.billing_preference || 'subscription_first'
        )
        setActiveSubscriptions(res.data.subscriptions || [])
        setAllSubscriptions(res.data.all_subscriptions || [])
      }
    } catch (error) {
      handleServerError(error)
    }
  }, [])

  useEffect(() => {
    const init = async () => {
      setLoading(true)
      await Promise.all([fetchPlans(), fetchSelfSubscription()])
      setLoading(false)
    }
    init()
  }, [fetchPlans, fetchSelfSubscription])

  const handleRefresh = async () => {
    setRefreshing(true)
    try {
      await fetchSelfSubscription()
    } finally {
      setRefreshing(false)
    }
  }

  const handlePreferenceChange = async (pref: string) => {
    const previous = billingPreference
    setBillingPreference(pref)
    try {
      const res = await updateBillingPreference(pref)
      if (res.success) {
        toast.success(t('Updated successfully'))
        const normalized = res.data?.billing_preference || pref
        setBillingPreference(normalized)
      } else {
        handleServerError(res, t('Update failed'))
        setBillingPreference(previous)
      }
    } catch (error) {
      handleServerError(error, t('Request failed'))
      setBillingPreference(previous)
    }
  }

  const hasActive = activeSubscriptions.length > 0
  const hasAny = allSubscriptions.length > 0
  const disablePref = !hasActive
  // Without an active subscription every preference but subscription_only
  // charges the wallet (service/billing_session.go), so the card says that
  // instead of showing a choice that changes nothing. subscription_only keeps
  // the select: it rejects every request until the user picks a wallet option.
  const showPreference = hasActive || billingPreference === 'subscription_only'

  const planPurchaseCountMap = useMemo(() => {
    const map = new Map<number, number>()
    for (const sub of allSubscriptions) {
      const planId = sub?.subscription?.plan_id
      if (!planId) continue
      map.set(planId, (map.get(planId) || 0) + 1)
    }
    return map
  }, [allSubscriptions])

  const planTitleMap = useMemo(() => {
    const map = new Map<number, string>()
    for (const p of plans) {
      if (p?.plan?.id) {
        map.set(p.plan.id, p.plan.title || '')
      }
    }
    return map
  }, [plans])

  const getRemainingDays = (sub: UserSubscriptionRecord) => {
    const endTime = sub?.subscription?.end_time || 0
    if (!endTime) return 0
    const now = Date.now() / 1000
    return Math.max(0, Math.ceil((endTime - now) / 86400))
  }

  const getUsagePercent = (sub: UserSubscriptionRecord) => {
    const total = Number(sub?.subscription?.amount_total || 0)
    const used = Number(sub?.subscription?.amount_used || 0)
    if (total <= 0) return 0
    return Math.round((used / total) * 100)
  }

  if (loading) {
    return (
      <Card>
        <CardHeader className='border-b'>
          <Skeleton className='h-6 w-32' />
        </CardHeader>
        <CardContent className='flex flex-col gap-4'>
          {['first', 'second', 'third'].map((key) => (
            <Skeleton key={key} className='h-14 w-full' />
          ))}
        </CardContent>
      </Card>
    )
  }

  if (plans.length === 0 && !hasAny) {
    return null
  }

  return (
    <>
      <Card className='@container/plans gap-0 py-0'>
        <CardHeader className='border-b py-4'>
          <CardTitle>
            {/* Wallet sections are second-level headings under the page title. */}
            <h2>{t('Subscription Plans')}</h2>
          </CardTitle>
          <CardDescription>
            {t('Subscribe to a plan for model access')}
          </CardDescription>
        </CardHeader>

        {/* My subscriptions & billing preference */}
        <div className='border-b p-4'>
          <div className='flex flex-wrap items-center justify-between gap-2.5 sm:gap-3'>
            <div className='flex min-w-0 flex-wrap items-center gap-2'>
              <span className='text-sm font-medium'>
                {t('My Subscriptions')}
              </span>
              <span className='flex items-center gap-1.5 text-xs font-medium'>
                <span
                  className={cn(
                    'size-1.5 shrink-0 rounded-full',
                    hasActive ? dotColorMap.success : dotColorMap.neutral
                  )}
                  aria-hidden='true'
                />
                {hasActive ? (
                  <span className={cn(textColorMap.success)}>
                    {t('{{count}} active', {
                      count: activeSubscriptions.length,
                    })}
                  </span>
                ) : (
                  <span className='text-muted-foreground'>
                    {t('No Active')}
                  </span>
                )}
                {allSubscriptions.length > activeSubscriptions.length && (
                  <>
                    <span className='text-subtle-foreground'>·</span>
                    <span className='text-muted-foreground'>
                      {t('{{count}} expired', {
                        count:
                          allSubscriptions.length - activeSubscriptions.length,
                      })}
                    </span>
                  </>
                )}
              </span>
            </div>
            <div className='flex w-full items-center gap-2 sm:w-auto'>
              {showPreference && (
                <Select
                  items={[
                    {
                      value: 'subscription_first',
                      label: getBillingPreferenceLabel('subscription_first', t),
                    },
                    {
                      value: 'wallet_first',
                      label: getBillingPreferenceLabel('wallet_first', t),
                    },
                    {
                      value: 'subscription_only',
                      label: getBillingPreferenceLabel('subscription_only', t),
                    },
                    {
                      value: 'wallet_only',
                      label: getBillingPreferenceLabel('wallet_only', t),
                    },
                  ]}
                  value={billingPreference}
                  onValueChange={(v) => v !== null && handlePreferenceChange(v)}
                >
                  <SelectTrigger
                    aria-label={t('Billing preference')}
                    className='flex-1 sm:min-w-48 sm:flex-none'
                  >
                    <SelectValue>
                      {getBillingPreferenceLabel(billingPreference, t)}
                    </SelectValue>
                  </SelectTrigger>
                  <SelectContent alignItemWithTrigger={false}>
                    <SelectGroup>
                      <SelectItem
                        value='subscription_first'
                        disabled={disablePref}
                      >
                        {getBillingPreferenceLabel('subscription_first', t)}
                      </SelectItem>
                      <SelectItem value='wallet_first'>
                        {getBillingPreferenceLabel('wallet_first', t)}
                      </SelectItem>
                      <SelectItem
                        value='subscription_only'
                        disabled={disablePref}
                      >
                        {getBillingPreferenceLabel('subscription_only', t)}
                      </SelectItem>
                      <SelectItem value='wallet_only'>
                        {getBillingPreferenceLabel('wallet_only', t)}
                      </SelectItem>
                    </SelectGroup>
                  </SelectContent>
                </Select>
              )}
              <Button
                variant='ghost'
                size='icon'
                className={cn(!showPreference && 'ms-auto')}
                onClick={handleRefresh}
                disabled={refreshing}
                aria-label={t('Refresh')}
              >
                <ArrowsClockwiseIcon
                  aria-hidden='true'
                  className={`size-3.5 ${refreshing ? 'animate-spin' : ''}`}
                />
              </Button>
            </div>
          </div>

          {!hasActive && (
            <p
              className={cn(
                'mt-2 text-xs',
                showPreference ? 'text-destructive' : 'text-muted-foreground'
              )}
            >
              {showPreference
                ? t(
                    'Billing is set to subscription only and no subscription is active, so requests are rejected. Choose a wallet option to keep them running.'
                  )
                : t(
                    'Requests are paid from the wallet until a subscription is active.'
                  )}
            </p>
          )}

          {hasAny && (
            <ul className='mt-3 max-h-64 divide-y overflow-y-auto border-t'>
              {allSubscriptions.map((sub) => {
                const subscription = sub.subscription
                const totalAmount = Number(subscription?.amount_total || 0)
                const usedAmount = Number(subscription?.amount_used || 0)
                const remainAmount =
                  totalAmount > 0 ? Math.max(0, totalAmount - usedAmount) : 0
                // Settlement may charge the last request of a period past
                // the plan total; that overage is shown, not hidden.
                const overageAmount =
                  totalAmount > 0 ? Math.max(0, usedAmount - totalAmount) : 0
                const planTitle = planTitleMap.get(subscription?.plan_id) || ''
                const remainDays = getRemainingDays(sub)
                const usagePercent = getUsagePercent(sub)
                const now = Date.now() / 1000
                const isExpired = (subscription?.end_time || 0) < now
                const isCancelled = subscription?.status === 'cancelled'
                const isActive = subscription?.status === 'active' && !isExpired
                const nextResetTime = subscription?.next_reset_time ?? 0
                let statusBadge = (
                  <StatusBadge
                    label={t('Expired')}
                    variant='neutral'
                    copyable={false}
                  />
                )
                if (isActive) {
                  statusBadge = (
                    <StatusBadge
                      label={t('Active')}
                      variant='success'
                      copyable={false}
                    />
                  )
                } else if (isCancelled) {
                  statusBadge = (
                    <StatusBadge
                      label={t('Cancelled')}
                      variant='neutral'
                      copyable={false}
                    />
                  )
                }

                let endTimeLabel = t('Expired at')
                if (isActive) {
                  endTimeLabel = t('Until')
                } else if (isCancelled) {
                  endTimeLabel = t('Cancelled at')
                }

                return (
                  <li key={subscription?.id} className='py-3 text-xs'>
                    <div className='flex items-center justify-between'>
                      <div className='flex items-center gap-2'>
                        <span className='font-medium'>
                          {planTitle
                            ? `${planTitle} · ${t('Subscription')} #${subscription?.id}`
                            : `${t('Subscription')} #${subscription?.id}`}
                        </span>
                        {statusBadge}
                      </div>
                      {isActive && (
                        <span className='text-muted-foreground'>
                          {t('{{duration}} remaining', {
                            duration: formatUnitCount(
                              remainDays,
                              'day',
                              locale
                            ),
                          })}
                        </span>
                      )}
                    </div>
                    <div className='text-muted-foreground mt-1.5'>
                      {endTimeLabel}{' '}
                      {new Date(
                        (subscription?.end_time || 0) * 1000
                      ).toLocaleString()}
                    </div>
                    {isActive && nextResetTime > 0 && (
                      <div className='text-muted-foreground mt-1'>
                        {t('Next reset')}:{' '}
                        {new Date(nextResetTime * 1000).toLocaleString()}
                      </div>
                    )}
                    <div className='text-muted-foreground mt-1'>
                      {t('Total Quota')}:{' '}
                      {totalAmount > 0 ? (
                        <Tooltip>
                          <TooltipTrigger
                            render={<span className='cursor-help' />}
                          >
                            {formatQuota(usedAmount)}/{formatQuota(totalAmount)}{' '}
                            · {t('Remaining')} {formatQuota(remainAmount)}
                          </TooltipTrigger>
                          <TooltipContent>
                            {t('Raw Quota')}: {usedAmount}/{totalAmount} ·{' '}
                            {t('Remaining')} {remainAmount}
                          </TooltipContent>
                        </Tooltip>
                      ) : (
                        t('Unlimited')
                      )}
                      {totalAmount > 0 && (
                        <span className='ml-2'>
                          {t('Used')} {usagePercent}%
                        </span>
                      )}
                      {overageAmount > 0 && (
                        <span className='text-destructive ml-2 font-medium'>
                          {t('Over plan quota by {{amount}}', {
                            amount: formatQuota(overageAmount),
                          })}
                        </span>
                      )}
                    </div>
                    {totalAmount > 0 && isActive && (
                      <Progress
                        value={Math.min(usagePercent, 100)}
                        className='mt-2 h-1.5'
                      />
                    )}
                  </li>
                )
              })}
            </ul>
          )}
        </div>

        {/* Available plans grid */}
        {plans.length > 0 ? (
          <ul
            id='wallet-plan-list'
            aria-label={t('Subscription Plans')}
            className='divide-y'
          >
            {visiblePlans.map((p, index) => {
              const plan = p?.plan
              if (!plan) return null
              const totalAmount = Number(plan.total_amount || 0)
              const price = Number(plan.price_amount || 0).toFixed(2)
              const isPopular = index === 0 && plans.length > 1
              const limit = Number(plan.max_purchase_per_user || 0)
              const count = planPurchaseCountMap.get(plan.id) || 0
              const reached = limit > 0 && count >= limit

              const benefits = [
                `${t('Validity Period')}: ${formatDuration(plan, locale)}`,
                formatResetPeriod(plan, t, locale) !== t('No Reset')
                  ? `${t('Quota Reset')}: ${formatResetPeriod(plan, t, locale)}`
                  : null,
                totalAmount > 0
                  ? `${t('Total Quota')}: ${formatQuota(totalAmount)}`
                  : `${t('Total Quota')}: ${t('Unlimited')}`,
                limit > 0 ? `${t('Purchase Limit')}: ${limit}` : null,
                plan.upgrade_group
                  ? `${t('Upgrade Group')}: ${plan.upgrade_group}`
                  : null,
              ].filter(Boolean) as string[]

              return (
                <li
                  key={plan.id}
                  className='grid gap-3 p-4 @lg/plans:grid-cols-[minmax(0,1fr)_auto] @lg/plans:items-center @lg/plans:gap-6'
                >
                  <div className='flex min-w-0 flex-col gap-1.5'>
                    <div className='flex flex-wrap items-center gap-2'>
                      <h3 className='text-ui font-mono font-semibold wrap-anywhere'>
                        {plan.title || t('Subscription Plans')}
                      </h3>
                      {isPopular && (
                        <StatusBadge
                          variant='info'
                          copyable={false}
                          className='shrink-0'
                        >
                          {t('Recommended')}
                        </StatusBadge>
                      )}
                    </div>
                    {plan.subtitle && (
                      <p className='text-muted-foreground text-xs wrap-anywhere'>
                        {plan.subtitle}
                      </p>
                    )}
                    <ul className='text-muted-foreground flex flex-wrap gap-x-4 gap-y-1 text-xs'>
                      {benefits.map((label) => (
                        <li key={label} className='min-w-0 wrap-anywhere'>
                          {label}
                        </li>
                      ))}
                    </ul>
                  </div>

                  <div className='flex items-center justify-between gap-4 @lg/plans:justify-end'>
                    <span className='font-mono text-lg font-semibold tabular-nums'>
                      ${price}
                    </span>
                    {reached ? (
                      <Tooltip>
                        <TooltipTrigger render={<div />}>
                          <Button variant='outline' disabled>
                            {t('Limit Reached')}
                          </Button>
                        </TooltipTrigger>
                        <TooltipContent>
                          {t('Purchase limit reached')} ({count}/{limit})
                        </TooltipContent>
                      </Tooltip>
                    ) : (
                      <Button
                        variant='outline'
                        onClick={() => {
                          setSelectedPlan(p)
                          setPurchaseOpen(true)
                        }}
                      >
                        {t('Subscribe Now')}
                      </Button>
                    )}
                  </div>
                </li>
              )
            })}
          </ul>
        ) : (
          <p className='text-muted-foreground p-4 text-center text-sm'>
            {t('No plans available')}
          </p>
        )}
        {plans.length > PLAN_PREVIEW_COUNT && (
          <div className='border-t p-3'>
            <Button
              variant='ghost'
              className='w-full'
              aria-expanded={showAllPlans}
              aria-controls='wallet-plan-list'
              onClick={() => setShowAllPlans(!showAllPlans)}
            >
              {showAllPlans
                ? t('Show fewer plans')
                : t('Show all plans ({{count}})', { count: plans.length })}
            </Button>
          </div>
        )}
      </Card>

      <SubscriptionPurchaseDialog
        open={purchaseOpen}
        onOpenChange={(open) => {
          setPurchaseOpen(open)
          if (!open) {
            fetchSelfSubscription()
          }
        }}
        plan={selectedPlan}
        enableStripe={enableStripe}
        enableCreem={enableCreem}
        enableWaffoPancake={enableWaffoPancake}
        enableOnlineTopUp={enableOnlineTopUp}
        epayMethods={epayMethods}
        userQuota={userQuota}
        onPurchaseSuccess={onPurchaseSuccess}
        purchaseLimit={
          selectedPlan?.plan?.max_purchase_per_user
            ? Number(selectedPlan.plan.max_purchase_per_user)
            : undefined
        }
        purchaseCount={
          selectedPlan?.plan?.id
            ? planPurchaseCountMap.get(selectedPlan.plan.id)
            : undefined
        }
      />
    </>
  )
}
