import { FC, ReactNode, useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useLocation } from 'react-router-dom'

import { errorMessage } from '@utils/errors'
import { findPreview } from '@utils/preview'
import { songLabel } from '@utils/rich-text'
import { useToast } from '@utils/use-toast'

import { PreviewControlsContext, PreviewSong, PreviewState, PreviewStateContext } from './context'

// previewVolume tames iTunes previews, which are mastered loud and otherwise play at full volume.
const previewVolume = 0.4

// fadeSeconds ramps a preview in and out, so neither end cuts a waveform mid-sample and clicks.
const fadeSeconds = 0.03

// suspendDelayMS lets the fade-out and the silence after it reach the output before the context suspends;
// suspending sooner leaves the cut-off tail in WebKit's output buffer, which plays as a pop on resume.
const suspendDelayMS = 500

const keyOf = (song: PreviewSong) => `${song.artist}\n${song.title}`

// PreviewProvider plays one song preview at a time across the app; toggling the playing song stops it. It
// plays through the Web Audio API rather than an <audio> element, because macOS hands media elements the
// system media keys and Now Playing controls, which previews have no business taking over.
export const PreviewProvider: FC<{ children: ReactNode }> = ({ children }) => {
    const toast = useToast()
    const { pathname } = useLocation()
    // The context is made on the first click and suspended while nothing plays, so WebKit doesn't keep the
    // output device running between previews.
    const output = useRef<{ context: AudioContext; gain: GainNode } | null>(null)
    const getOutput = useCallback(() => {
        if (!output.current) {
            const context = new AudioContext()
            const gain = context.createGain()
            gain.gain.value = previewVolume
            gain.connect(context.destination)
            output.current = { context, gain }
        }
        return output.current
    }, [])
    const [current, setCurrent] = useState<{ key: string; state: PreviewState } | null>(null)
    // The newest toggle wins; lookups for anything older are dropped when they resolve.
    const latest = useRef('')
    const source = useRef<AudioBufferSourceNode | null>(null)
    const suspendTimer = useRef<number | undefined>(undefined)

    // silence fades out and stops whatever is playing. The ref is cleared first, so the stopped source's
    // ended event doesn't also stop the next preview.
    const silence = useCallback(() => {
        const playing = source.current
        source.current = null
        if (!playing || !output.current) return

        const { context, gain } = output.current
        const now = context.currentTime
        gain.gain.cancelScheduledValues(now)
        gain.gain.setValueAtTime(gain.gain.value, now)
        gain.gain.linearRampToValueAtTime(0, now + fadeSeconds)
        playing.stop(now + fadeSeconds)
    }, [])

    const stop = useCallback(() => {
        silence()
        latest.current = ''
        setCurrent(null)
        window.clearTimeout(suspendTimer.current)
        suspendTimer.current = window.setTimeout(() => void output.current?.context.suspend(), suspendDelayMS)
    }, [silence])

    // Returning stop as the cleanup ends a preview whenever the page changes.
    useEffect(() => stop, [pathname, stop])

    const toggle = useCallback(
        async (song: PreviewSong) => {
            const key = keyOf(song)
            if (latest.current === key) {
                stop()
                return
            }

            silence()
            latest.current = key
            setCurrent({ key, state: 'loading' })

            // WebKit only lets audio start during the click itself, so the context is unlocked now, before the
            // lookup and download below end the gesture.
            window.clearTimeout(suspendTimer.current)
            const { context, gain } = getOutput()
            const resumed = context.resume()

            try {
                const url = await findPreview(song)
                if (!url) throw new Error('no preview found')

                const res = await fetch(url)
                if (!res.ok) throw new Error(res.statusText)

                const buffer = await context.decodeAudioData(await res.arrayBuffer())
                await resumed
                // Nothing is awaited from here on, so a newer click can't slip in before this preview starts.
                if (latest.current !== key) return

                silence()
                const node = context.createBufferSource()
                node.buffer = buffer
                node.connect(gain)
                node.onended = () => {
                    if (source.current === node) stop()
                }
                const now = context.currentTime
                gain.gain.cancelScheduledValues(now)
                gain.gain.setValueAtTime(0, now)
                gain.gain.linearRampToValueAtTime(previewVolume, now + fadeSeconds)
                node.start(now)
                source.current = node
                setCurrent({ key, state: 'playing' })
            } catch (err) {
                if (latest.current !== key) return

                stop()
                toast.error(`Couldn't preview ${songLabel(song.artist, song.title)}: ${errorMessage(err)}`)
            }
        },
        [getOutput, silence, stop, toast]
    )

    const controls = useMemo(() => ({ stop, toggle: (song: PreviewSong) => void toggle(song) }), [stop, toggle])
    const state = useMemo(
        () => ({ stateOf: (song: PreviewSong) => (current?.key === keyOf(song) ? current.state : undefined) }),
        [current]
    )

    return (
        <PreviewControlsContext.Provider value={controls}>
            <PreviewStateContext.Provider value={state}>{children}</PreviewStateContext.Provider>
        </PreviewControlsContext.Provider>
    )
}
