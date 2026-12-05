import { useEffect, useState } from 'react'

// useElapsed counts whole seconds since `since` (a Date.now() timestamp), or 0 when it's null, so a long
// wait visibly ticks instead of looking stuck. A new `since` restarts the count.
export const useElapsed = (since: null | number) => {
    const [now, setNow] = useState(Date.now)

    useEffect(() => {
        if (since === null) return

        const timer = setInterval(() => setNow(Date.now()), 1000)
        return () => clearInterval(timer)
    }, [since])

    return since === null ? 0 : Math.max(0, Math.floor((now - since) / 1000))
}
