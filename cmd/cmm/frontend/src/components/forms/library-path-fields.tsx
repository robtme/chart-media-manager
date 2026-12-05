import { FC } from 'react'

import { FilePickerInput } from '@components/common/file-picker-input'

type LibraryPathFieldsProps = {
    archivePath: string
    // local is whether the library's own folder is the path, rather than a sync destination.
    local: boolean
    onArchivePath: (value: string) => void
    onPath: (value: string) => void
    path: string
    pathPlaceholder?: string
    showArchive?: boolean
}

// LibraryPathFields picks a library's folder and, optionally, where its archived songs go.
export const LibraryPathFields: FC<LibraryPathFieldsProps> = ({
    archivePath,
    local,
    onArchivePath,
    onPath,
    path,
    pathPlaceholder = '/path/to/songs',
    showArchive = true,
}) => (
    <>
        <FilePickerInput
            dialogTitle="Select Library Path"
            label={local ? 'Path' : 'Local Path (Sync Destination)'}
            onChange={onPath}
            placeholder={pathPlaceholder}
            value={path}
        />
        {showArchive && (
            <FilePickerInput
                dialogTitle="Select Archive Path"
                label="Archive Path (Optional)"
                onChange={onArchivePath}
                placeholder="Leave empty for default"
                value={archivePath}
            />
        )}
    </>
)
