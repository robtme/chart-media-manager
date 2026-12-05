import { FC, useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'

import { ErrorAlert } from '@components/common/error-alert'
import { Input } from '@components/common/input'
import { Modal } from '@components/common/modal'
import { ModalFooter } from '@components/common/modal-footer'
import { Select } from '@components/common/select'
import { LibraryPathFields } from '@components/forms/library-path-fields'
import { useAppContext } from '@context/app/context'
import { ensureSyncDirectory } from '@utils/directory'
import { errorMessage } from '@utils/errors'
import { checkRemoteLibrary } from '@utils/libraries'
import { useLatest } from '@utils/use-latest'
import { useSubmit } from '@utils/use-submit'
import { CreateLibrary, GetDefaultCloneHeroPath } from '@wails/cmd/cmm/app'
import * as model from '@wails/pkg/model/models'

type CreateLibraryModalProps = {
    onClose: () => void
    open: boolean
}

const CreateLibraryModal: FC<CreateLibraryModalProps> = ({ onClose, open }) => {
    const { refreshLibraries } = useAppContext()
    const navigate = useNavigate()
    const [name, setName] = useState('')
    const [path, setPath] = useState('')
    const [archivePath, setArchivePath] = useState('')
    const [url, setURL] = useState('')
    const [type, setType] = useState(model.LibraryType.LibraryLocal)
    const { busy: loading, error, setError, submit } = useSubmit()
    const defaultPath = useLatest()

    // Each open starts a fresh form, not a cancelled attempt's leftovers.
    useEffect(() => {
        if (!open) return

        setName('')
        setArchivePath('')
        setURL('')
        setType(model.LibraryType.LibraryLocal)
        setError('')
        void defaultPath.run(GetDefaultCloneHeroPath, {
            onError: (err) => setError(errorMessage(err)),
            onResult: setPath,
        })
    }, [defaultPath, open, setError])

    const handleCreate = async () => {
        let id = ''
        const created = await submit(async () => {
            if (type === model.LibraryType.LibraryRemote) await checkRemoteLibrary(url)
            if (!(await ensureSyncDirectory(path))) return false

            id = await CreateLibrary(
                new model.Library({
                    archivePath,
                    name,
                    path,
                    type,
                    url: type === model.LibraryType.LibraryRemote ? url : '',
                })
            )
        })
        if (!created) return

        onClose()
        void refreshLibraries()
        void navigate(`/library/${id}`)
    }

    return (
        <Modal
            footer={
                <ModalFooter
                    confirmDisabled={!name || !path || (type === model.LibraryType.LibraryRemote && !url)}
                    confirmLabel="Create Library"
                    loading={loading}
                    loadingLabel="Creating..."
                    onCancel={onClose}
                    onConfirm={() => void handleCreate()}
                />
            }
            onClose={onClose}
            open={open}
            title="Add New Library"
        >
            <div className="space-y-4">
                <Input label="Name" onChange={(e) => setName(e.target.value)} placeholder="My Songs" value={name} />
                <Select label="Type" onChange={(e) => setType(e.target.value as model.LibraryType)} value={type}>
                    <option value={model.LibraryType.LibraryLocal}>Local</option>
                    <option value={model.LibraryType.LibraryRemote}>Remote (URL)</option>
                </Select>
                {type === model.LibraryType.LibraryRemote && (
                    <Input
                        description="A share link, or a link to an exported manifest (.json). A manifest downloads songs from their sources only, never from the owner."
                        label="URL"
                        onChange={(e) => {
                            setURL(e.target.value)
                            setError('')
                        }}
                        placeholder="http://192.168.1.10:3344?token=..."
                        value={url}
                    />
                )}
                <ErrorAlert message={error} />
                <LibraryPathFields
                    archivePath={archivePath}
                    local={type === model.LibraryType.LibraryLocal}
                    onArchivePath={setArchivePath}
                    onPath={setPath}
                    path={path}
                />
            </div>
        </Modal>
    )
}

export default CreateLibraryModal
