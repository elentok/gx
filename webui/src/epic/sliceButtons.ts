import { slugOf } from "../slug"

/** The open buttons of a Design's Slices; the caller picks where each one goes. */
export function sliceOpenButtons(slices: { address: string; exists?: boolean }[]) {
  // A split counts its missing Slices too, so its names stay when only one exists.
  const split = slices.length > 1
  return slices
    .filter((s) => s.exists)
    .map(({ address }) => ({
      address,
      label: split ? `Open ${slugOf(address)}` : "Open implementation epic",
    }))
}
