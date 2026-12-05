import { Browser } from '@wailsio/runtime'

// openExternal opens a link in the system browser. Only http and https links open; anything else, such as a
// file: or custom-scheme URL from a chart source, is ignored.
export const openExternal = async (url: string) => {
    if (/^https?:\/\//i.test(url)) await Browser.OpenURL(url)
}
