import { Transition } from '@headlessui/react'
import { BoltIcon } from '@heroicons/react/24/outline'
import { FC, useEffect, useState } from 'react'

import { CheckboxField } from '@components/common/checkbox-field'
import { ErrorAlert } from '@components/common/error-alert'
import { Modal } from '@components/common/modal'
import { ModalFooter } from '@components/common/modal-footer'
import { Select } from '@components/common/select'
import { NumberInput } from '@components/forms/number-input'
import { errorMessage } from '@utils/errors'
import { collapsePanel } from '@utils/transitions'
import { useLatest } from '@utils/use-latest'
import { GetAvailableIPs } from '@wails/cmd/cmm/app'
import * as model from '@wails/pkg/model/models'

type SharingModalProps = {
    // library seeds the address fields from its last share.
    library: model.Library
    onClose: () => void
    onConfirm: (ip: string, port: number) => void
    open: boolean
}

const defaultSharePort = 3344

// Ports up to 1024 need root on most systems.
const isValidSharePort = (port: number) => Number.isInteger(port) && port > 1024 && port <= 65535

export const SharingModal: FC<SharingModalProps> = ({ library, onClose, onConfirm, open }) => {
    const [advanced, setAdvanced] = useState(false)
    const [ips, setIPs] = useState<string[]>([])
    const [ip, setIP] = useState('')
    const [port, setPort] = useState(defaultSharePort)
    const [error, setError] = useState('')
    const ipsCall = useLatest()

    useEffect(() => {
        if (!open) return

        setIP(library.ip ?? '')
        setPort(library.port || defaultSharePort)
        setError('')
        void ipsCall.run(GetAvailableIPs, {
            onError: (err) => setError(`Failed to list network addresses: ${errorMessage(err)}`),
            onResult: (list) => {
                setIPs(list)
                // A saved address that is gone from the list can't be picked, so it must not be sent either.
                setIP((current) => (list.includes(current) ? current : ''))
            },
        })
    }, [ipsCall, library.ip, library.port, open])

    const portValid = isValidSharePort(port)

    return (
        <Modal
            footer={
                <ModalFooter
                    confirmDisabled={!portValid}
                    confirmLabel="Start Sharing"
                    onCancel={onClose}
                    onConfirm={() => onConfirm(ip, port)}
                />
            }
            icon={<BoltIcon aria-hidden="true" className="h-6 w-6 text-amber-600 dark:text-amber-400" />}
            onClose={onClose}
            open={open}
            size="md"
            title="Share Library"
        >
            <p className="text-sm text-gray-500 dark:text-gray-400">
                Sharing your library will start a local HTTP server. Anyone on your network with the link will be able
                to access your songs. If you want to share outside your network, you'll need to port forward.
            </p>

            <div className="mt-4">
                <CheckboxField checked={advanced} label="Advanced Settings" onChange={setAdvanced} />
            </div>

            <Transition show={advanced}>
                <div className={collapsePanel}>
                    {/* The padding keeps focus rings on the fields from being clipped. */}
                    <div className="-mx-1 -mb-1 overflow-hidden px-1 pb-1">
                        <div className="space-y-4 pt-4">
                            <Select
                                label="Interface IP"
                                labelClassName="label-caps"
                                onChange={(e) => setIP(e.target.value)}
                                value={ip}
                            >
                                {/* An empty IP listens on every interface, so it must stay pickable once a specific one is saved. */}
                                <option value="">All interfaces</option>
                                {ips.map((option) => (
                                    <option key={option} value={option}>
                                        {option}
                                    </option>
                                ))}
                            </Select>
                            <NumberInput
                                error={portValid ? undefined : 'Port must be between 1025 and 65535'}
                                label="Port"
                                labelClassName="label-caps"
                                max="65535"
                                min="1025"
                                onValue={setPort}
                                value={port}
                            />
                        </div>
                    </div>
                </div>
            </Transition>

            {error && (
                <div className="mt-4">
                    <ErrorAlert message={error} />
                </div>
            )}
        </Modal>
    )
}
