import { FC, useEffect, useRef, useState } from 'react'

import { CheckboxField } from '@components/common/checkbox-field'
import { ErrorAlert } from '@components/common/error-alert'
import { Input } from '@components/common/input'
import { Modal } from '@components/common/modal'
import { ModalFooter } from '@components/common/modal-footer'
import { LibraryPathFields } from '@components/forms/library-path-fields'
import { useAppContext } from '@context/app/context'
import { ensureSyncDirectory } from '@utils/directory'
import { checkRemoteLibrary } from '@utils/libraries'
import { useSubmit } from '@utils/use-submit'
import { CreateLibrary, UpdateLibrary } from '@wails/cmd/cmm/app'
import * as model from '@wails/pkg/model/models'

type EditLibraryModalProps = {
    // library is the library being edited, or null to create a library on the server serverID names.
    library: model.Library | null
    onClose: () => void
    open: boolean
    serverID?: string
}

// EditLibraryModal edits any library. A server library's settings there (its path, archive and sharing)
// are saved with it, in the same call.
const EditLibraryModal: FC<EditLibraryModalProps> = ({ library, onClose, open, serverID }) => {
    const { refreshLibraries } = useAppContext()

    const [name, setName] = useState('')
    const [serverPath, setServerPath] = useState('')
    const [localPath, setLocalPath] = useState('')
    const [archivePath, setArchivePath] = useState('')
    const [url, setURL] = useState('')
    const [shared, setShared] = useState(false)
    const { busy: loading, error, setError, submit } = useSubmit()

    const isCreate = !library
    const isServer = isCreate || library.type === model.LibraryType.LibraryServer
    const isRemote = library?.type === model.LibraryType.LibraryRemote
    const isLocal = library?.type === model.LibraryType.LibraryLocal
    // A server library's settings there are only known, and so editable, once its server has been reached.
    const serverSettings = library?.serverLibrary
    const canEditServer = !isServer || isCreate || !!serverSettings

    // Seeded once per open, so a list refresh can't clobber edits.
    const seededKeyRef = useRef('')

    useEffect(() => {
        if (!open) {
            seededKeyRef.current = ''
            return
        }
        const key = library?.id ?? `new:${serverID ?? ''}`
        if (seededKeyRef.current === key) return

        setName(library?.name ?? '')
        setServerPath(serverSettings?.path ?? '')
        setLocalPath(library?.path ?? '')
        setArchivePath((isServer ? serverSettings?.archivePath : library?.archivePath) ?? '')
        setURL(library?.url ?? '')
        setShared(serverSettings?.shared ?? false)
        setError('')
        seededKeyRef.current = key
    }, [open, library, serverID, serverSettings, isServer, setError])

    const handleSave = async () => {
        const saved = await submit(async () => {
            if (isRemote && url !== library?.url) await checkRemoteLibrary(url)
            if (!(await ensureSyncDirectory(localPath))) return false

            const settings =
                isServer && canEditServer
                    ? model.Library.createFrom({ ...serverSettings, archivePath, path: serverPath, shared })
                    : undefined

            if (isCreate) {
                await CreateLibrary(
                    model.Library.createFrom({
                        name,
                        path: localPath,
                        serverID,
                        serverLibrary: settings,
                        type: model.LibraryType.LibraryServer,
                    })
                )
            } else {
                await UpdateLibrary(
                    model.Library.createFrom({
                        ...library,
                        archivePath: isServer ? library.archivePath : archivePath,
                        name,
                        path: localPath,
                        serverLibrary: settings,
                        url: isRemote ? url : library.url,
                    })
                )
            }

            await refreshLibraries()
        })
        if (saved) onClose()
    }

    // An unreachable server library can still change the folder it syncs into.
    const canSave = !!name && (isServer ? !canEditServer || !!serverPath : !!localPath) && (!isRemote || !!url)

    return (
        <Modal
            description={
                isServer
                    ? 'The server path is on the server; the local path is where it syncs on this device.'
                    : undefined
            }
            footer={
                <ModalFooter
                    confirmDisabled={!canSave}
                    confirmLabel={isCreate ? 'Create Library' : 'Save Changes'}
                    loading={loading}
                    loadingLabel="Saving..."
                    onCancel={onClose}
                    onConfirm={() => void handleSave()}
                />
            }
            onClose={onClose}
            open={open}
            title={isCreate ? 'New Server Library' : 'Edit Library'}
        >
            <div className="space-y-4">
                {/* The server owns the name, so an offline edit would be reverted by the next refresh. */}
                <Input
                    disabled={!canEditServer}
                    label="Name"
                    onChange={(e) => setName(e.target.value)}
                    placeholder="My Library"
                    value={name}
                />

                {isRemote && (
                    <Input
                        label="URL"
                        onChange={(e) => {
                            setURL(e.target.value)
                            setError('')
                        }}
                        value={url}
                    />
                )}

                {isServer && canEditServer && (
                    <Input
                        label="Path (on server)"
                        onChange={(e) => setServerPath(e.target.value)}
                        placeholder="/srv/clone-hero/Songs"
                        value={serverPath}
                    />
                )}

                <LibraryPathFields
                    archivePath={archivePath}
                    local={isLocal}
                    onArchivePath={setArchivePath}
                    onPath={setLocalPath}
                    path={localPath}
                    pathPlaceholder={isServer ? 'Leave empty to not sync to this device' : undefined}
                    showArchive={canEditServer}
                />

                {isServer && canEditServer && (
                    <CheckboxField
                        checked={shared}
                        description="Lets others connect to it as a remote library."
                        label="Share this library"
                        onChange={setShared}
                    />
                )}

                <ErrorAlert message={error} />
            </div>
        </Modal>
    )
}

export default EditLibraryModal
