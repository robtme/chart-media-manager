import { FC, useEffect, useRef, useState } from 'react'

import { Button } from '@components/common/button'
import { ErrorAlert } from '@components/common/error-alert'
import { Input } from '@components/common/input'
import { Modal } from '@components/common/modal'
import { ModalFooter } from '@components/common/modal-footer'
import { useSubmit } from '@utils/use-submit'
import { CreateServer, TestServerConnection } from '@wails/cmd/cmm/app'
import * as model from '@wails/pkg/model/models'

type AddServerModalProps = {
    onClose: () => void
    onCreated: () => void
    open: boolean
}

export const AddServerModal: FC<AddServerModalProps> = ({ onClose, onCreated, open }) => {
    const [name, setName] = useState('')
    const [url, setURL] = useState('')
    const [token, setToken] = useState('')
    const [tested, setTested] = useState(false)
    const { busy, error, setError, submit } = useSubmit()
    const [testing, setTesting] = useState(false)

    // Counts edits of the URL and token, so a test finishing after one is dropped.
    const edits = useRef(0)

    useEffect(() => {
        if (!open) return

        setName('')
        setURL('')
        setToken('')
        setTested(false)
        setError('')
    }, [open, setError])

    const handleTest = async () => {
        const started = edits.current
        setTested(false)
        setTesting(true)
        const ok = await submit(() => TestServerConnection(url, token), 'Connection failed')
        if (started === edits.current) setTested(ok)
        else setError('')
        setTesting(false)
    }

    const handleCreate = async () => {
        if (!(await submit(() => CreateServer(new model.Server({ name, token, url }))))) return
        onCreated()
        onClose()
    }

    return (
        <Modal
            description="Connect a remote CMM server using its server admin token to manage its libraries."
            footer={
                <ModalFooter
                    confirmDisabled={!name || !url}
                    confirmLabel="Add Server"
                    loading={busy && !testing}
                    loadingLabel="Adding..."
                    onCancel={onClose}
                    onConfirm={() => void handleCreate()}
                />
            }
            onClose={onClose}
            open={open}
            title="Add Server"
        >
            <div className="space-y-4">
                <Input label="Name" onChange={(e) => setName(e.target.value)} placeholder="Home Server" value={name} />
                <Input
                    label="URL"
                    onChange={(e) => {
                        edits.current++
                        setURL(e.target.value)
                        setTested(false)
                        setError('')
                    }}
                    placeholder="http://192.168.1.10:3344"
                    value={url}
                />
                <Input
                    label="Admin Token"
                    onChange={(e) => {
                        edits.current++
                        setToken(e.target.value)
                        setTested(false)
                    }}
                    placeholder="server admin token"
                    type="password"
                    value={token}
                />

                <div className="flex items-center gap-3">
                    <Button
                        disabled={!url || !token}
                        loading={testing}
                        onClick={() => void handleTest()}
                        size="sm"
                        variant="secondary"
                    >
                        Test Connection
                    </Button>
                    {tested && !error && (
                        <span className="text-sm text-green-600 dark:text-green-400" role="status">
                            Connection OK
                        </span>
                    )}
                </div>

                <ErrorAlert message={error} />
            </div>
        </Modal>
    )
}
