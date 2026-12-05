// collapsePanel slides a headlessui panel (given `transition`) open and shut. Animating grid rows between 0fr
// and 1fr moves the height without measuring it; the panel's single child needs overflow-hidden.
export const collapsePanel =
    'grid grid-rows-[1fr] transition-all duration-200 ease-out data-closed:grid-rows-[0fr] data-closed:opacity-0 motion-reduce:transition-none'
