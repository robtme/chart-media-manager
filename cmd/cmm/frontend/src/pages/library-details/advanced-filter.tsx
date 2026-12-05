import { ArrowRightIcon } from '@heroicons/react/24/outline'
import { FC } from 'react'
import { useNavigate } from 'react-router-dom'

import { FilterField, FilterPills } from '@components/common/filter-pills'
import { difficulties, getInstrumentPrettyName } from '@utils/names'
import { stripTags } from '@utils/rich-text'
import * as model from '@wails/pkg/model/models'

type FilterKey = 'album' | 'artist' | 'charter' | 'difficulty' | 'genre' | 'instrument' | 'name' | 'year'

const fields: FilterField<FilterKey>[] = [
    { key: 'name', label: 'Song' },
    { key: 'artist', label: 'Artist' },
    { key: 'album', label: 'Album' },
    { key: 'charter', label: 'Charter' },
    { key: 'genre', label: 'Genre' },
    { key: 'year', label: 'Year' },
    {
        key: 'instrument',
        label: 'Instrument',
        options: ['guitar', 'bass', 'drums', 'keys', 'rhythm', 'ghlguitar'].map((key) => [
            key,
            getInstrumentPrettyName(key),
        ]),
    },
    { key: 'difficulty', label: 'Difficulty', options: difficulties.map((d) => [d, d]) },
]

// AdvancedFilter narrows a library's songs by any of their fields, and links an artist filter to a chart search.
export const AdvancedFilter: FC<{ filter: model.SongFilter; onChange: (filter: model.SongFilter) => void }> = ({
    filter,
    onChange,
}) => {
    const navigate = useNavigate()
    const artist = stripTags(filter.artist ?? '').trim()

    return (
        <FilterPills
            className="border-t border-gray-100 px-4 py-2.5 dark:border-gray-700 sm:px-6"
            emptyHint="Narrow the list by artist, album, charter…"
            fields={fields}
            onChange={(key, value) => onChange(model.SongFilter.createFrom({ ...filter, [key]: value }))}
            onClear={() => onChange(new model.SongFilter())}
            trailing={
                artist && (
                    <button
                        className="flex items-center gap-1 text-sky-600 transition-colors hover:text-sky-700 dark:text-sky-400 dark:hover:text-sky-300"
                        onClick={() => void navigate(`/chorus?artist=${encodeURIComponent(artist)}`)}
                        type="button"
                    >
                        Find more charts by {artist}
                        <ArrowRightIcon aria-hidden="true" className="h-4 w-4" />
                    </button>
                )
            }
            values={filter}
        />
    )
}
