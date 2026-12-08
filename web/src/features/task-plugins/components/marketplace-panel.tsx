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
import {
  ArrowCounterClockwiseIcon,
  ArrowsClockwiseIcon,
  WarningIcon,
} from '@phosphor-icons/react'
import { useQuery } from '@tanstack/react-query'
import { useId, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyTitle,
} from '@/components/ui/empty'
import { Skeleton } from '@/components/ui/skeleton'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import { listMarketplaceSources, type listTaskPlugins } from '../api'
import {
  deriveInstallState,
  fetchMarketplaceIndex,
  getMarketplaceUpdates,
  indexHasIntegrityHashes,
  marketplaceSourceKind,
} from '../lib/marketplace'
import {
  countPluginKinds,
  defaultPluginKind,
  type PluginKind,
} from '../lib/plugin-kinds'
import { resolvePluginParts } from '../lib/plugin-parts'
import { taskPluginsQueryOptions } from '../lib/plugins-query'
import type {
  MarketplaceIndex,
  MarketplacePlugin,
  MarketplaceSource,
} from '../types'
import {
  MarketplaceInstallDialog,
  type MarketplaceInstallTarget,
} from './marketplace-install-dialog'
import { MarketplacePluginCard } from './marketplace-plugin-card'
import { MarketplaceSourceMenu } from './marketplace-source-menu'
import { MarketplaceSourcesDialog } from './marketplace-sources-dialog'
import {
  MarketplaceUpdatesDialog,
  type MarketplaceUpdateSelection,
} from './marketplace-updates-dialog'
import { PluginCodeLookup, type PluginCodeMatch } from './plugin-code-lookup'
import { PluginKindSwitch } from './plugin-kind-switch'

type MarketplacePanelProps = {
  /** The kind the page URL names; without one the default kind is shown. */
  kind?: PluginKind
  onKindChange: (kind: PluginKind) => void
}

const marketplacePluginParts = (plugin: MarketplacePlugin) =>
  resolvePluginParts({ ...plugin, meta: plugin })

export function MarketplacePanel(props: MarketplacePanelProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [sourcesOpen, setSourcesOpen] = useState(false)
  const [selectedSourceUrl, setSelectedSourceUrl] = useState('')
  const [installTarget, setInstallTarget] =
    useState<MarketplaceInstallTarget | null>(null)
  const [codeMatch, setCodeMatch] = useState<PluginCodeMatch | null>(null)
  const [updateSelection, setUpdateSelection] =
    useState<MarketplaceUpdateSelection | null>(null)

  const sourcesQuery = useQuery({
    queryKey: ['task-plugin-marketplace-sources'],
    queryFn: listMarketplaceSources,
  })
  const installedQuery = useQuery(taskPluginsQueryOptions)
  const sources = sourcesQuery.data ?? []
  // The code lookup searches the built-in lists only.
  const officialSources = sources.filter(
    (source) => marketplaceSourceKind(source.index_url) === 'official'
  )
  const communitySource = sources.find(
    (source) => marketplaceSourceKind(source.index_url) === 'community'
  )
  const selectedSource =
    sources.find((source) => source.index_url === selectedSourceUrl) ??
    sources[0]

  // Only the selected source is requested. Alternate sources stay idle until
  // the administrator explicitly switches to them.
  const indexQuery = useQuery({
    queryKey: ['task-plugin-marketplace', selectedSource?.index_url],
    enabled: Boolean(selectedSource),
    retry: false,
    meta: { errorToast: false },
    queryFn: (): Promise<MarketplaceIndex> => {
      if (!selectedSource) throw new Error('marketplace source is not selected')
      return fetchMarketplaceIndex(selectedSource.index_url)
    },
  })
  const indexPlugins = indexQuery.data?.plugins
  const updates = useMemo(
    () =>
      indexQuery.data && installedQuery.data
        ? getMarketplaceUpdates(indexQuery.data, installedQuery.data)
        : [],
    [indexQuery.data, installedQuery.data]
  )
  const updateCount = updates.filter((item) => !item.skip).length
  const kindCounts = useMemo(
    () => countPluginKinds((indexPlugins ?? []).map(marketplacePluginParts)),
    [indexPlugins]
  )
  const kind = props.kind ?? defaultPluginKind(kindCounts)
  // Codes are looked up in the official indexes and on the community site.
  const canLookUpCode = officialSources.length > 0 || Boolean(communitySource)
  const titleId = useId()
  const missingHashes = indexQuery.data
    ? !indexHasIntegrityHashes(indexQuery.data)
    : false

  return (
    <>
      <div className='h-full space-y-4 overflow-y-auto'>
        {/* What to browse on the left, finding a plugin by its code on the right. */}
        <div className='flex flex-wrap items-start justify-between gap-x-6 gap-y-2'>
          <PluginKindSwitch
            value={kind}
            counts={kindCounts}
            onValueChange={props.onKindChange}
          />
          {canLookUpCode && (
            <PluginCodeLookup
              officialSources={officialSources}
              communitySource={communitySource}
              onResult={setCodeMatch}
            />
          )}
        </div>

        {sourcesQuery.isLoading && <Skeleton className='h-24 w-full' />}

        {codeMatch && (
          <PluginCodeResult
            match={codeMatch}
            kind={kind}
            installed={installedQuery.data ?? []}
            onInstall={setInstallTarget}
            onClear={() => setCodeMatch(null)}
          />
        )}

        {!sourcesQuery.isLoading && sources.length === 0 && (
          <Empty className='border'>
            <EmptyHeader>
              <EmptyTitle>{t('No marketplace sources configured.')}</EmptyTitle>
              <EmptyDescription>
                {t('Add a source to browse its plugins.')}
              </EmptyDescription>
            </EmptyHeader>
            <Button onClick={() => setSourcesOpen(true)}>
              {t('Manage sources')}
            </Button>
          </Empty>
        )}

        {selectedSource && (
          <section aria-labelledby={titleId} className='space-y-3'>
            {/* The list's name on the left; where it is downloaded from on the right. */}
            <div className='flex flex-wrap items-center justify-between gap-2'>
              <div className='flex min-w-0 flex-wrap items-center gap-2'>
                <h3 id={titleId} className='text-ui font-mono font-semibold'>
                  {indexQuery.data?.name || selectedSource.name}
                </h3>
                {missingHashes && (
                  <Badge tone='danger'>
                    <WarningIcon aria-hidden='true' />
                    {t('No integrity verification')}
                  </Badge>
                )}
              </div>
              <div className='flex max-w-full flex-wrap items-center gap-2'>
                <MarketplaceSourceMenu
                  sources={sources}
                  selected={selectedSource}
                  onSelect={(source) => setSelectedSourceUrl(source.index_url)}
                  onManage={() => setSourcesOpen(true)}
                />
                <Button
                  variant='outline'
                  size='sm'
                  disabled={indexQuery.isFetching}
                  onClick={() => void indexQuery.refetch()}
                >
                  <ArrowsClockwiseIcon />
                  {t('Refresh')}
                </Button>
                {updates.length > 0 && (
                  <Button
                    size='sm'
                    variant={updateCount ? 'default' : 'outline'}
                    disabled={
                      indexQuery.isError ||
                      installedQuery.isError ||
                      indexQuery.isFetching ||
                      installedQuery.isFetching
                    }
                    onClick={() =>
                      setUpdateSelection({ source: selectedSource, updates })
                    }
                  >
                    <ArrowCounterClockwiseIcon aria-hidden='true' />
                    {updateCount
                      ? t('Update all ({{total}})', {
                          total: formatNumber(updateCount, locale),
                        })
                      : t('Skipped ({{total}})', {
                          total: formatNumber(updates.length, locale),
                        })}
                  </Button>
                )}
              </div>
            </div>

            <MarketplaceSourceSection
              key={`${selectedSource.index_url}|${selectedSource.name}`}
              source={selectedSource}
              index={indexQuery.data}
              isLoading={indexQuery.isLoading}
              error={indexQuery.error}
              installed={installedQuery.data ?? []}
              kind={kind}
              onInstall={setInstallTarget}
            />
          </section>
        )}
      </div>

      <MarketplaceSourcesDialog
        open={sourcesOpen}
        onOpenChange={setSourcesOpen}
      />
      {updateSelection && (
        <MarketplaceUpdatesDialog
          {...updateSelection}
          onClose={() => setUpdateSelection(null)}
        />
      )}
      <MarketplaceInstallDialog
        key={`${installTarget?.plugin.key ?? ''}-${installTarget?.version ?? ''}`}
        target={installTarget}
        onOpenChange={(open) => {
          if (!open) setInstallTarget(null)
        }}
      />
    </>
  )
}

type PluginCodeResultProps = {
  match: PluginCodeMatch
  kind: PluginKind
  installed: Awaited<ReturnType<typeof listTaskPlugins>>
  onInstall: (target: MarketplaceInstallTarget) => void
  onClear: () => void
}

/** The plugin a code lookup found, as a card; installing starts from its button. */
function PluginCodeResult(props: PluginCodeResultProps) {
  const { t } = useTranslation()
  const { source, plugin } = props.match
  const sourceKind = marketplaceSourceKind(source.index_url)
  const installState = deriveInstallState(plugin, props.installed)
  return (
    <section className='space-y-3'>
      <div className='flex flex-wrap items-center gap-2'>
        <h3 className='text-ui font-mono font-semibold'>
          {t('Result for plugin code {{code}}', { code: props.match.code })}
        </h3>
        <Badge>
          {sourceKind === 'official' ? t('Official') : t('Community')}
        </Badge>
        <Button
          variant='ghost'
          size='sm'
          className='ml-auto'
          onClick={props.onClear}
        >
          {t('Clear')}
        </Button>
      </div>
      <div className='grid grid-cols-1 gap-3 sm:grid-cols-2 sm:gap-4 xl:grid-cols-3'>
        <MarketplacePluginCard
          kind={props.kind}
          plugin={plugin}
          indexUrl={source.index_url}
          installState={installState}
          installed={props.installed.find(
            (item) => item.meta.key === plugin.key
          )}
          onInstall={() =>
            props.onInstall({
              source,
              plugin,
              version: plugin.latest,
              installState,
            })
          }
        />
      </div>
    </section>
  )
}

type MarketplaceSourceSectionProps = {
  source: MarketplaceSource
  index?: MarketplaceIndex
  isLoading: boolean
  error: Error | null
  installed: Awaited<ReturnType<typeof listTaskPlugins>>
  kind: PluginKind
  onInstall: (target: MarketplaceInstallTarget) => void
}

/** The selected list's plugins of the chosen kind; the panel draws its header. */
function MarketplaceSourceSection(props: MarketplaceSourceSectionProps) {
  const { t } = useTranslation()
  const sourceKind = marketplaceSourceKind(props.source.index_url)
  const kindPlugins = (props.index?.plugins ?? []).filter(
    (plugin) => marketplacePluginParts(plugin)[props.kind]
  )
  // Only the built-in official and community lists decide what is
  // recommended; a list added by the administrator cannot.
  const recommended =
    sourceKind === 'third_party'
      ? []
      : kindPlugins.filter((plugin) => plugin.recommended)
  const groups = [{ title: '', plugins: kindPlugins }]
  if (recommended.length > 0 && recommended.length < kindPlugins.length) {
    groups.splice(
      0,
      1,
      { title: t('Recommended'), plugins: recommended },
      {
        title: t('More plugins'),
        plugins: kindPlugins.filter((plugin) => !plugin.recommended),
      }
    )
  }
  const renderCard = (plugin: MarketplacePlugin) => {
    const installState = deriveInstallState(plugin, props.installed)
    return (
      <MarketplacePluginCard
        key={plugin.key}
        kind={props.kind}
        plugin={plugin}
        indexUrl={props.source.index_url}
        installState={installState}
        installed={props.installed.find((item) => item.meta.key === plugin.key)}
        onInstall={() =>
          props.onInstall({
            source: props.source,
            plugin,
            version: plugin.latest,
            installState,
          })
        }
      />
    )
  }

  return (
    <>
      {props.isLoading && (
        <div className='grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-3'>
          <Skeleton className='h-40 w-full' />
          <Skeleton className='h-40 w-full' />
          <Skeleton className='h-40 w-full' />
        </div>
      )}

      {props.error && (
        <Alert tone='danger'>
          <WarningIcon />
          <AlertTitle>{t('Could not load this source')}</AlertTitle>
          <AlertDescription>
            {t('Check the source address and try again. Details: {{message}}', {
              message: props.error.message,
            })}
          </AlertDescription>
        </Alert>
      )}

      {props.index && props.index.plugins.length === 0 && (
        <p className='text-muted-foreground text-sm'>
          {t('This source lists no plugins.')}
        </p>
      )}

      {props.index &&
        props.index.plugins.length > 0 &&
        kindPlugins.length === 0 && (
          <p className='text-muted-foreground text-sm'>
            {t('This source lists no plugins of this kind.')}
          </p>
        )}

      {kindPlugins.length > 0 &&
        groups.map((item) => (
          <div key={item.title} className='space-y-2'>
            {item.title && (
              <h4 className='text-ui font-mono font-semibold'>{item.title}</h4>
            )}
            <div className='grid grid-cols-1 gap-3 sm:grid-cols-2 sm:gap-4 xl:grid-cols-3'>
              {item.plugins.map(renderCard)}
            </div>
          </div>
        ))}
    </>
  )
}
