// plural counts a noun: "1 song", "2 songs".
export const plural = (count: number, noun: string) => `${count} ${noun}${count === 1 ? '' : 's'}`
