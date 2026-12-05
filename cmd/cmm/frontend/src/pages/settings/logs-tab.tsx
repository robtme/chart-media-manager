import { FC } from 'react'

import { Select } from '@components/common/select'
import { logLevels } from '@utils/names'
import * as model from '@wails/pkg/model/models'

import Logs from './logs'
import { Group, Row, SettingsPatch } from './rows'

export const LogsTab: FC<{ settings: model.Settings; update: SettingsPatch }> = ({ settings, update }) => (
    <>
        <Group title="Logging">
            <Row description="How much detail is recorded. Warn keeps only problems." label="Log level">
                {(id) => (
                    <Select
                        className="w-32"
                        id={id}
                        onChange={(e) => update({ logLevel: e.target.value })}
                        value={settings.logLevel}
                    >
                        {logLevels.map((level) => (
                            <option key={level} value={level}>
                                {`${level[0].toUpperCase()}${level.slice(1)}`}
                            </option>
                        ))}
                    </Select>
                )}
            </Row>
        </Group>
        <Logs />
    </>
)
