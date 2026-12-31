// The one place Stats counts and money are formatted: short for headlines and small lines, exact for
// the day popup. It lives under ui because StatCard defaults to it.
const short = new Intl.NumberFormat("en-US", { notation: "compact", maximumFractionDigits: 1 })
const exact = new Intl.NumberFormat("en-US")
const cents = new Intl.NumberFormat("en-US", {
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
})

export const shortCount = (n: number) => short.format(n)
export const exactCount = (n: number) => exact.format(n)
export const exactMoney = (n: number) => `$${cents.format(n)}`
/** `percent` is 0 to 100. */
export const exactPercent = (percent: number) => `${percent.toFixed(1)}%`
// The threshold applies to the rounded value, so no amount reads "$1,000.00" here.
export const shortMoney = (n: number) =>
  Math.round(n * 100) / 100 >= 1000 ? `$${shortCount(n)}` : exactMoney(n)
