// Storage can be unavailable (a private window, blocked site data); values are then just not kept.
export const load = (key: string) => {
    try {
        return localStorage.getItem(key) ?? ''
    } catch {
        return ''
    }
}

export const save = (key: string, value: string) => {
    try {
        localStorage.setItem(key, value)
    } catch {
        // Not kept; see load.
    }
}
