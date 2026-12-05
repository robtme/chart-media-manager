import { FC, useCallback, useEffect, useState } from 'react'
import { Route, BrowserRouter as Router, Routes, useLocation, useSearchParams } from 'react-router-dom'

import { AppProvider } from '@context/app'
import { DownloadQueueProvider } from '@context/download-queue'
import { PreviewProvider } from '@context/preview'
import { ToastProvider } from '@context/toast'
import MainLayout from '@layouts/main'
import Dashboard from '@pages/dashboard'
import DownloadQueue from '@pages/download-queue'
import FindCharts from '@pages/find-charts'
import Library from '@pages/library'
import LibraryDetails from '@pages/library-details'
import Settings from '@pages/settings'

const findChartsPath = '/chorus'

// Find Charts stays mounted once visited, so its search and results survive navigating away. It mounts
// on first visit rather than at startup so it doesn't fetch the latest charts until it's wanted.
const PersistentFindCharts: FC = () => {
    const { pathname } = useLocation()
    const [searchParams, setSearchParams] = useSearchParams()
    const [visited, setVisited] = useState(false)
    // Bumping the key remounts the page, which is how Clear resets every field and result.
    const [resets, setResets] = useState(0)
    const [linkedArtist, setLinkedArtist] = useState<string>()
    if (!visited && pathname === findChartsPath) setVisited(true)

    // Stable, so the memoized page isn't re-rendered by every navigation.
    const handleReset = useCallback(() => {
        setLinkedArtist(undefined)
        setResets((n) => n + 1)
    }, [])

    // A link to /chorus?artist=… starts the page over on that artist's charts. The parameter is then
    // dropped, so coming back to the page later doesn't search again.
    const artistParam = pathname === findChartsPath ? searchParams.get('artist') : null
    useEffect(() => {
        if (!artistParam) return
        setLinkedArtist(artistParam)
        setResets((n) => n + 1)
        setSearchParams({}, { replace: true })
    }, [artistParam, setSearchParams])

    // Hidden with content-visibility rather than display: none, so the browser keeps the page's layout and
    // showing it again doesn't lay out hundreds of results from scratch. It's still unpainted, unfocusable
    // and out of the accessibility tree, and takes no space.
    return visited ? (
        <div className={pathname === findChartsPath ? '' : '[content-visibility:hidden]'}>
            <FindCharts key={resets} linkedArtist={linkedArtist} onReset={handleReset} />
        </div>
    ) : null
}

const App: FC = () => (
    <ToastProvider>
        <AppProvider>
            <DownloadQueueProvider>
                <Router>
                    <PreviewProvider>
                        <MainLayout>
                            <Routes>
                                <Route element={<Dashboard />} path="/" />
                                {/* Rendered by PersistentFindCharts; the empty route keeps the path matched. */}
                                <Route element={null} path={findChartsPath} />
                                <Route element={<DownloadQueue />} path="/queue" />
                                <Route element={<Library />} path="/library" />
                                <Route element={<LibraryDetails />} path="/library/:id" />
                                <Route element={<Settings />} path="/settings" />
                            </Routes>
                            <PersistentFindCharts />
                        </MainLayout>
                    </PreviewProvider>
                </Router>
            </DownloadQueueProvider>
        </AppProvider>
    </ToastProvider>
)

export default App
