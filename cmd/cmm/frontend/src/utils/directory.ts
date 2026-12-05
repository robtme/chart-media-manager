import { DirectoryExists } from '@wails/cmd/cmm/app'

import { confirm } from './confirm'

// Asks before using a sync path that doesn't exist yet; CreateLibrary creates it on the backend.
export const ensureSyncDirectory = async (path: string): Promise<boolean> => {
    if (!path || (await DirectoryExists(path))) return true

    return confirm('Create Directory', `The directory "${path}" doesn't exist yet. Create it?`)
}
