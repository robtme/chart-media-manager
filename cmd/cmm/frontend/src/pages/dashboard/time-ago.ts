const relativeTime = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' })

const units: [Intl.RelativeTimeFormatUnit, number][] = [
    ['year', 31_536_000],
    ['month', 2_592_000],
    ['week', 604_800],
    ['day', 86_400],
    ['hour', 3_600],
    ['minute', 60],
]

// timeAgo renders a unix time as "3 hours ago", "yesterday" and so on.
export const timeAgo = (unixSeconds: number) => {
    const elapsed = unixSeconds - Date.now() / 1000
    const [unit, size] = units.find(([, s]) => Math.abs(elapsed) >= s) ?? ['minute', 60]
    return relativeTime.format(Math.round(elapsed / size), unit)
}
