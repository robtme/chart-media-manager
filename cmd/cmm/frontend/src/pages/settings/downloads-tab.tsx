import { FC } from 'react'

import { Badge } from '@components/common/badge'
import { ExternalLink } from '@components/common/external-link'
import { NumberInput } from '@components/forms/number-input'
import { useAppContext } from '@context/app/context'
import * as model from '@wails/pkg/model/models'

import { Group, Row, SettingsPatch } from './rows'

type DownloadsTabProps = {
    settings: model.Settings
    update: SettingsPatch
}

// onyxState describes the automatic Onyx install in a word; the banner explains failures.
const onyxState = (status: model.OnyxStatus | null) => {
    if (!status || status.installing) return <Badge variant="sky">Installing</Badge>
    if (status.error) return <Badge variant="amber">{status.path ? 'Update failed' : 'Not installed'}</Badge>
    return <Badge variant="green">Ready</Badge>
}

export const DownloadsTab: FC<DownloadsTabProps> = ({ settings, update }) => {
    const { onyxStatus } = useAppContext()

    return (
        <>
            <Group title="Downloads">
                <Row
                    description="More is faster, but downloads and conversions are CPU and disk heavy."
                    label="Simultaneous downloads"
                >
                    {(id) => (
                        <NumberInput
                            className="w-24"
                            id={id}
                            min={1}
                            onValue={(v) => update({ maxDownloadConcurrency: Math.max(1, v) })}
                            value={settings.maxDownloadConcurrency}
                        />
                    )}
                </Row>
                <Row
                    description="Find Charts loads up to this many results per search. 0 shows one page at a time."
                    label="Results per search"
                >
                    {(id) => (
                        <NumberInput
                            className="w-24"
                            id={id}
                            min={0}
                            onValue={(v) => update({ autoPaginateThreshold: Math.max(0, v) })}
                            value={settings.autoPaginateThreshold}
                        />
                    )}
                </Row>
            </Group>

            <Group title="Onyx">
                <Row
                    description={
                        <>
                            <ExternalLink href="https://github.com/mtolly/onyx">Onyx</ExternalLink> by{' '}
                            <ExternalLink href="https://onyxite.org">Melody Tolly</ExternalLink> converts Rock Band
                            songs. CMM installs it and keeps it up to date.
                        </>
                    }
                    label="Status"
                >
                    {() => (
                        <span className="flex items-center gap-2 text-sm text-gray-600 dark:text-gray-300">
                            {onyxStatus?.version} {onyxState(onyxStatus)}
                        </span>
                    )}
                </Row>
            </Group>
        </>
    )
}
