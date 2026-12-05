import { FC } from 'react'

import { useAppContext } from '@context/app/context'
import * as model from '@wails/pkg/model/models'

import { RankingTable } from './ranking-table'
import { SettingsPatch } from './rows'

export const RankingsTab: FC<{ settings: model.Settings; update: SettingsPatch }> = ({ settings, update }) => {
    const { iconNames } = useAppContext()

    return (
        <>
            <section>
                <h3 className="text-sm font-semibold text-gray-900 dark:text-gray-100">How duplicates are resolved</h3>
                <p className="mt-1 text-sm text-gray-500 dark:text-gray-400">
                    When cleanup finds the same song more than once, it keeps the copy with the highest combined charter
                    and game priority and archives the rest. Unlisted games and charters count as 0; negative values
                    lose to them.
                </p>
            </section>
            <RankingTable
                description="Which charter's version of a song to prefer."
                entries={(settings.charterRankings ?? {}) as Record<string, number>}
                keyLabel="Charter"
                keyPlaceholder="e.g. Neversoft"
                onChange={(charterRankings) => update({ charterRankings })}
                title="Charters"
            />
            <RankingTable
                description="Which game's version of a song to prefer, by its icon."
                entries={(settings.iconRankings ?? {}) as Record<string, number>}
                keyLabel="Game"
                keyPlaceholder="e.g. gh1"
                labelFor={(icon) => iconNames[icon.toLowerCase()] ?? icon}
                onChange={(iconRankings) => update({ iconRankings })}
                suggestions={Object.keys(iconNames)}
                title="Games"
            />
        </>
    )
}
