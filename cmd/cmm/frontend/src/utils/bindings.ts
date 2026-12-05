// Wails v3 types Go's []*T as (T | null)[]. The backend never sends nil elements, and nil slices
// arrive as null, so this narrows to T[].
export const items = <T>(list: (T | null)[] | null | undefined): T[] => (list ?? []) as T[]
