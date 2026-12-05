import { MinusCircleIcon, QueueListIcon } from '@heroicons/react/24/outline'
import { FC, useEffect, useEffectEvent, useState } from 'react'

import { Button } from '@components/common/button'
import { ErrorAlert } from '@components/common/error-alert'
import { Input } from '@components/common/input'
import { InstrumentIcons } from '@components/common/instrument-icons'
import { Modal } from '@components/common/modal'
import { ModalFooter } from '@components/common/modal-footer'
import { items } from '@utils/bindings'
import { describeSections } from '@utils/names'
import { useRun } from '@utils/use-run'
import { useSubmit } from '@utils/use-submit'
import { useToast } from '@utils/use-toast'
import { GenerateSongDifficulties, RemoveSongGeneratedDifficulties, UpdateSong } from '@wails/cmd/cmm/app'
import * as model from '@wails/pkg/model/models'

type EditSongModalProps = {
    libraryID: string
    onClose: () => void
    onUpdated: () => Promise<unknown>
    open: boolean
    song: model.Song | null
}

const fields = [
    { key: 'name', label: 'Name', wide: true },
    { key: 'artist', label: 'Artist' },
    { key: 'album', label: 'Album' },
    { key: 'genre', label: 'Genre' },
    { key: 'year', label: 'Year' },
    { key: 'charter', label: 'Charter', wide: true },
] as const

type SongFields = Record<(typeof fields)[number]['key'], string>

export const EditSongModal: FC<EditSongModalProps> = ({ libraryID, onClose, onUpdated, open, song }) => {
    const [values, setValues] = useState<SongFields>({
        album: '',
        artist: '',
        charter: '',
        genre: '',
        name: '',
        year: '',
    })
    const { busy: loading, error, setError, submit } = useSubmit()
    const run = useRun()
    const toast = useToast()
    const [changing, setChanging] = useState<'' | 'generate' | 'remove'>('')

    // The fields are seeded when the modal opens for a song, not when a reload swaps in a fresh copy of it,
    // which would discard what was typed.
    const seed = useEffectEvent(() => {
        if (!song) return
        setValues({
            album: song.album,
            artist: song.artist,
            charter: song.charter,
            genre: song.genre,
            name: song.name,
            year: song.year,
        })
        setError('')
    })
    const songID = song?.id
    useEffect(() => {
        if (songID && open) seed()
    }, [songID, open])

    // The song is the live row, reloaded after each change, so Go's rules decide what can be generated.
    const canGenerate = !!song?.canGenerate
    const generated = items(song?.generated)
    const canRemove = generated.length > 0

    const handleSave = async () => {
        if (!song || !(await submit(() => UpdateSong(libraryID, new model.Song({ ...song, ...values }))))) return
        onClose()
        void onUpdated()
    }

    const handleGenerate = async () => {
        if (!song) return
        let added: string[] = []
        const ok = await run(
            async () => {
                added = items(await GenerateSongDifficulties(libraryID, song.id))
                await onUpdated()
            },
            { failure: 'Failed to generate difficulties', setBusy: (busy) => setChanging(busy ? 'generate' : '') }
        )
        if (!ok) return
        toast.success(added.length ? `Generated ${describeSections(added)}` : 'No missing difficulties to generate')
    }

    const handleRemoveGenerated = async () => {
        if (!song) return
        const ok = await run(
            async () => {
                await RemoveSongGeneratedDifficulties(libraryID, song.id)
                await onUpdated()
            },
            {
                failure: 'Failed to remove generated difficulties',
                setBusy: (busy) => setChanging(busy ? 'remove' : ''),
            }
        )
        if (!ok) return
        toast.success(`Removed ${describeSections(generated)}`)
    }

    return (
        <Modal
            footer={
                <ModalFooter
                    confirmDisabled={!values.name}
                    confirmLabel="Save Changes"
                    loading={loading}
                    loadingLabel="Saving..."
                    onCancel={onClose}
                    onConfirm={() => void handleSave()}
                />
            }
            onClose={onClose}
            open={open}
            title="Edit Song"
        >
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                {fields.map((field) => (
                    <Input
                        className={'wide' in field ? 'sm:col-span-2' : ''}
                        key={field.key}
                        label={field.label}
                        onChange={(e) => setValues({ ...values, [field.key]: e.target.value })}
                        value={values[field.key]}
                    />
                ))}
                <div className="sm:col-span-2">
                    <ErrorAlert message={error} />
                </div>
            </div>

            {(canGenerate || canRemove) && (
                <section className="mt-6 border-t border-gray-200 pt-5 dark:border-gray-700">
                    <div className="flex flex-wrap items-start justify-between gap-3">
                        <div className="min-w-0">
                            <h4 className="text-sm font-medium leading-6 text-gray-900 dark:text-gray-100">
                                Difficulties
                            </h4>
                            <p className="text-xs text-gray-500 dark:text-gray-400">
                                {canRemove
                                    ? 'Green ones were generated from Expert. Removing them restores the chart exactly.'
                                    : 'Hard, Medium and Easy can be generated from Expert for parts missing them.'}
                            </p>
                        </div>
                        <div className="flex shrink-0 gap-2">
                            {canRemove && (
                                <Button
                                    disabled={!!changing}
                                    icon={<MinusCircleIcon aria-hidden="true" className="h-4 w-4" />}
                                    loading={changing === 'remove'}
                                    onClick={() => void handleRemoveGenerated()}
                                    size="sm"
                                    variant="secondary"
                                >
                                    Remove Generated
                                </Button>
                            )}
                            {canGenerate && (
                                <Button
                                    disabled={!!changing}
                                    icon={<QueueListIcon aria-hidden="true" className="h-4 w-4" />}
                                    loading={changing === 'generate'}
                                    onClick={() => void handleGenerate()}
                                    size="sm"
                                    variant="secondary"
                                >
                                    Generate Missing
                                </Button>
                            )}
                        </div>
                    </div>
                    <div className="mt-4">
                        <InstrumentIcons
                            generated={generated}
                            instruments={(song?.instruments ?? {}) as Record<string, string[]>}
                        />
                    </div>
                </section>
            )}
        </Modal>
    )
}
