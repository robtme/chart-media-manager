import { ArrowLongLeftIcon, ArrowLongRightIcon } from '@heroicons/react/24/outline'
import { FC } from 'react'

import { usePreviewControls } from '@context/preview/context'

type PaginationProps = {
    currentPage: number
    // disabled blocks paging while a page loads.
    disabled?: boolean
    // itemsPerPage and totalItems add a "Showing x to y of z" summary and page numbers; sources that page
    // by token omit them, since they can only step to the next page.
    itemsPerPage?: number
    onPageChange: (page: number) => void
    totalItems?: number
    totalPages: number
}

// Borderless buttons for Previous, Next and the page numbers between.
const plainButton =
    'relative inline-flex h-9 min-w-9 items-center justify-center gap-1.5 rounded-lg px-2.5 text-sm font-semibold text-gray-900 transition-colors hover:bg-gray-950/5 focus:outline-hidden focus-visible:ring-2 focus-visible:ring-sky-500 disabled:cursor-default disabled:opacity-40 disabled:hover:bg-transparent dark:text-gray-100 dark:hover:bg-white/10'

// pageItems lists the page numbers to show, with "gap" for runs of hidden pages. A gap never stands in
// for a single page; that page is shown instead.
const pageItems = (page: number, total: number): (number | 'gap')[] => {
    if (total <= 5) return Array.from({ length: total }, (_, i) => i + 1)

    const start = page <= 3 ? 1 : page >= total - 2 ? total - 4 : page - 2
    const end = start + 4
    const items: (number | 'gap')[] = []

    if (start > 1) {
        items.push(1)
        if (start === 3) items.push(2)
        else if (start > 3) items.push('gap')
    }

    for (let n = start; n <= end; n++) items.push(n)

    if (end < total) {
        if (end === total - 2) items.push(total - 1)
        else if (end < total - 2) items.push('gap')
        items.push(total)
    }

    return items
}

export const pageSize = 50

export const Pagination: FC<PaginationProps> = ({
    currentPage,
    disabled,
    itemsPerPage,
    onPageChange: setPage,
    totalItems,
    totalPages,
}) => {
    const { stop } = usePreviewControls()
    // A preview belongs to the page it was started from, so paging away ends it.
    const onPageChange = (page: number) => {
        stop()
        setPage(page)
    }

    if (totalPages <= 1) {
        return null
    }

    const exact = itemsPerPage !== undefined && totalItems !== undefined

    return (
        <div className="flex flex-col items-center justify-between gap-y-3 border-t border-gray-200 bg-white px-4 py-3 dark:border-gray-700 dark:bg-gray-800 sm:flex-row sm:px-6">
            <p className="text-sm text-gray-500 dark:text-gray-400">
                {exact ? (
                    <>
                        Showing{' '}
                        <span className="font-medium text-gray-900 dark:text-gray-100">
                            {(currentPage - 1) * itemsPerPage + 1}
                        </span>{' '}
                        to{' '}
                        <span className="font-medium text-gray-900 dark:text-gray-100">
                            {Math.min(currentPage * itemsPerPage, totalItems)}
                        </span>{' '}
                        of <span className="font-medium text-gray-900 dark:text-gray-100">{totalItems}</span> results
                    </>
                ) : (
                    <>
                        Page <span className="font-medium text-gray-900 dark:text-gray-100">{currentPage}</span> of{' '}
                        <span className="font-medium text-gray-900 dark:text-gray-100">{totalPages}</span>
                    </>
                )}
            </p>

            <nav aria-label="Page navigation" className="flex items-center gap-x-2">
                <button
                    aria-label="Previous page"
                    className={plainButton}
                    disabled={disabled || currentPage === 1}
                    onClick={() => onPageChange(currentPage - 1)}
                    type="button"
                >
                    <ArrowLongLeftIcon aria-hidden="true" className="h-4 w-4" />
                    Previous
                </button>

                {exact && (
                    <span className="hidden items-center gap-x-1 sm:flex">
                        {pageItems(currentPage, totalPages).map((item, i) =>
                            item === 'gap' ? (
                                <span
                                    aria-hidden="true"
                                    className="w-9 select-none text-center text-sm font-semibold text-gray-900 dark:text-gray-100"
                                    key={`gap-${i}`}
                                >
                                    &hellip;
                                </span>
                            ) : (
                                <button
                                    aria-current={item === currentPage ? 'page' : undefined}
                                    aria-label={`Page ${item}`}
                                    className={`${plainButton} ${item === currentPage ? 'bg-gray-950/5 dark:bg-white/10' : ''}`}
                                    disabled={disabled}
                                    key={item}
                                    onClick={() => onPageChange(item)}
                                    type="button"
                                >
                                    {item}
                                </button>
                            )
                        )}
                    </span>
                )}

                <button
                    aria-label="Next page"
                    className={plainButton}
                    disabled={disabled || currentPage === totalPages}
                    onClick={() => onPageChange(currentPage + 1)}
                    type="button"
                >
                    Next
                    <ArrowLongRightIcon aria-hidden="true" className="h-4 w-4" />
                </button>
            </nav>
        </div>
    )
}
