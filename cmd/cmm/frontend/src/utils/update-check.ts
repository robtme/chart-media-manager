import { UpdateAvailable } from '@wails/cmd/cmm/app'

// One check per launch, shared by the sidebar and the homepage version. Offline or rate-limited checks
// fail quietly; the About tab's button reports errors.
let check: Promise<string> | undefined

export const updateCheck = (): Promise<string> => (check ??= UpdateAvailable().catch(() => ''))
