// The color tokens under `chart` in the theme.
export const CHART_COLORS = [
  "blue",
  "purple",
  "pink",
  "cyan",
  "light-gray",
  "gray",
  "green",
  "blue-green",
  "amber",
  "orange",
  "red",
  "sand",
] as const

export type ChartColor = (typeof CHART_COLORS)[number]

export const chartColorVar = (color: ChartColor) => `var(--chakra-colors-chart-${color})`
