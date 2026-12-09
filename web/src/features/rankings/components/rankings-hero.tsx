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
import { useTranslation } from 'react-i18next'

import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { PERIOD_LABEL_KEYS } from '@/lib/time'

import type { RankingPeriod } from '../types'

// The server counts each period back from now (service/rankings.go), so the
// tabs name its length rather than a calendar day, week or month.
const PERIODS: { id: RankingPeriod; labelKey: string }[] = [
  { id: 'today', labelKey: PERIOD_LABEL_KEYS[1] },
  { id: 'week', labelKey: PERIOD_LABEL_KEYS[7] },
  { id: 'month', labelKey: PERIOD_LABEL_KEYS[30] },
  { id: 'year', labelKey: PERIOD_LABEL_KEYS[365] },
]

type RankingsHeroProps = {
  period: RankingPeriod
  onPeriodChange: (period: RankingPeriod) => void
}

/**
 * Intro strip for the rankings page: subtitle + period tabs. The page title
 * comes from `SectionPageLayout`.
 */
export function RankingsHero(props: RankingsHeroProps) {
  const { t } = useTranslation()

  return (
    <section className='flex flex-wrap items-center justify-between gap-x-6 gap-y-3 border-b pb-4'>
      <p className='text-muted-foreground max-w-xl text-sm leading-relaxed'>
        {t(
          'Discover the most-used models and rising vendors on the platform, updated from live usage data.'
        )}
      </p>

      <ToggleGroup
        value={[props.period]}
        onValueChange={([value]) => {
          if (value) props.onPeriodChange(value as RankingPeriod)
        }}
        aria-label={t('Period')}
        className='max-w-full flex-wrap border p-1'
        spacing={1}
      >
        {PERIODS.map((p) => (
          <ToggleGroupItem
            key={p.id}
            value={p.id}
            className='text-muted-foreground aria-pressed:text-foreground rounded-md text-xs'
          >
            {t(p.labelKey)}
          </ToggleGroupItem>
        ))}
      </ToggleGroup>
    </section>
  )
}
