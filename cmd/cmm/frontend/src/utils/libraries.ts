import { BadgeVariant } from '@components/common/badge'
import { CheckRemoteLibrary } from '@wails/cmd/cmm/app'
import * as model from '@wails/pkg/model/models'

import { confirm } from './confirm'
import { errorMessage } from './errors'

// groupLibraries splits libraries into this device's (local and remote) and each server's.
export const groupLibraries = (libraries: model.Library[], servers: model.Server[]) => {
    return {
        local: libraries.filter((lib) => lib.type !== model.LibraryType.LibraryServer),
        servers: servers.map((server) => ({
            libraries: libraries.filter((lib) => lib.serverID === server.id),
            server,
        })),
    }
}

// libraryLabel names a library for pickers: a server library by its server, others by their type.
export const libraryLabel = (library: model.Library, servers: model.Server[]) => {
    if (library.type === model.LibraryType.LibraryServer) {
        return `${library.name} (${servers.find((server) => server.id === library.serverID)?.name ?? 'server'})`
    }

    return `${library.name} (${library.type})`
}

// confirmDeleteLibrary asks whether to delete a library. A server library is deleted for everyone on the server;
// clearing a local path stops syncing instead.
export const confirmDeleteLibrary = (library: model.Library) => {
    if (library.type === model.LibraryType.LibraryServer) {
        return confirm(
            'Delete Library',
            `Delete ${library.name} on the server? This removes it for everyone connected to the server. Downloaded files on your disk are left in place.`,
            'warning'
        )
    }

    return confirm(
        'Delete Library',
        `Are you sure you want to delete this library from the app? This will NOT delete any files in the library folder.${
            library.archivePath ? '' : ' Its archived songs are deleted too.'
        }`,
        'question'
    )
}

// checkRemoteLibrary throws when a remote library's URL can't be reached, saying so.
export const checkRemoteLibrary = async (url: string) => {
    try {
        await CheckRemoteLibrary(url)
    } catch (err) {
        throw new Error(`Remote library unreachable: ${errorMessage(err)}`, { cause: err })
    }
}

const libraryVariants: Record<model.LibraryType, BadgeVariant> = {
    [model.LibraryType.$zero]: 'gray',
    [model.LibraryType.LibraryLocal]: 'sky',
    [model.LibraryType.LibraryRemote]: 'green',
    [model.LibraryType.LibraryServer]: 'purple',
}

// libraryVariant is the colour a library's type is shown in, wherever it's shown.
export const libraryVariant = (library: model.Library) => libraryVariants[library.type]
