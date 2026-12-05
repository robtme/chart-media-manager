import { describe, expect, it, vi } from 'vitest'

import * as model from '@wails/pkg/model/models'

vi.mock('@wails/cmd/cmm/app', () => ({ CheckRemoteLibrary: vi.fn() }))

import { groupLibraries, libraryLabel } from './libraries'

const local = new model.Library({ id: 'l', name: 'Local', type: model.LibraryType.LibraryLocal })
const served = new model.Library({ id: 's', name: 'Songs', serverID: 'srv', type: model.LibraryType.LibraryServer })
const server = new model.Server({ id: 'srv', name: 'Home' })

describe('groupLibraries', () => {
    it.each([
        { libraries: [local, served], local: [local], name: 'splits local from server', servers: [[served]] },
        { libraries: [local], local: [local], name: 'keeps a server without libraries', servers: [[]] },
    ])('$name', ({ libraries, local: wantLocal, servers }) => {
        const groups = groupLibraries(libraries, [server])

        expect(groups.local).toEqual(wantLocal)
        expect(groups.servers.map((g) => g.libraries)).toEqual(servers)
    })
})

describe('libraryLabel', () => {
    it.each([
        { library: local, name: 'a local library by type', servers: [server], want: 'Local (local)' },
        { library: served, name: 'a server library by its server', servers: [server], want: 'Songs (Home)' },
        { library: served, name: 'a server library whose server is gone', servers: [], want: 'Songs (server)' },
    ])('$name', ({ library, servers, want }) => {
        expect(libraryLabel(library, servers)).toBe(want)
    })
})
