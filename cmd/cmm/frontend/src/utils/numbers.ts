// Parses a number input, treating a cleared field as 0 rather than NaN.
export const toInt = (value: string): number => Number.parseInt(value, 10) || 0
