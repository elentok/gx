import { costsHref } from "../hrefs"
import { Button } from "../ui/button/Button"

// A "Costs" link to the costs page of a Design and its Slices.
export function CostsLink({ address }: { address: string }) {
  return (
    <Button asChild emphasis="secondary" size="sm" data-mock-part="costs">
      <a href={costsHref(address)}>Costs</a>
    </Button>
  )
}
