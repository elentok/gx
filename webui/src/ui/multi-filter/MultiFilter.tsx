import { Box, chakra, Popover, Portal } from "@chakra-ui/react"
import { useRef, useState } from "react"

/** A multi-pick filter: a checkbox list in a popover. No ticks means all. */
export function MultiFilter({
  name,
  plural,
  options,
  selected,
  onChange,
  labelOf = (value) => value,
}: {
  /** The button's accessible name, such as "Project". */
  name: string
  /** What the labels count, such as "projects". */
  plural: string
  options: readonly string[]
  selected: string[]
  onChange: (next: string[]) => void
  /** The text shown for an option, where it is not the value itself. */
  labelOf?: (value: string) => string
}) {
  const anchor = useRef<HTMLButtonElement>(null)
  const [open, setOpen] = useState(false)
  const all = `All ${plural}`
  const label =
    selected.length === 0
      ? all
      : selected.length === 1
        ? labelOf(selected[0])
        : `${selected.length} ${plural}`
  const toggle = (v: string) =>
    onChange(selected.includes(v) ? selected.filter((s) => s !== v) : [...selected, v])
  return (
    <>
      <chakra.button
        ref={anchor}
        type="button"
        aria-label={name}
        aria-haspopup="dialog"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        bg="surface"
        borderWidth="1px"
        borderColor="border"
        borderRadius="control"
        px="3"
        h="40px"
        fontSize="16px"
        flexShrink="0"
        cursor="pointer"
      >
        {label} ▾
      </chakra.button>
      <Popover.Root
        open={open}
        onOpenChange={(e) => !e.open && setOpen(false)}
        finalFocusEl={() => anchor.current}
        persistentElements={[() => anchor.current]}
        positioning={{
          placement: "bottom-end",
          gutter: 6,
          getAnchorRect: () => anchor.current?.getBoundingClientRect() ?? null,
        }}
        lazyMount
        unmountOnExit
      >
        <Portal>
          <Popover.Positioner>
            <Popover.Content
              aria-label={plural.charAt(0).toUpperCase() + plural.slice(1)}
              bg="surface.raised"
              borderWidth="1px"
              borderColor="border"
              borderRadius="box"
              boxShadow="lg"
              color="text"
              w="min(260px, calc(100vw - 32px))"
              py="1"
              css={{ "--popover-bg": "colors.surface.raised" }}
            >
              <chakra.button
                type="button"
                onClick={() => onChange([])}
                w="full"
                px="4"
                py="2"
                textAlign="left"
                bg="transparent"
                cursor="pointer"
                color="text.dim"
                fontSize="sm"
                disabled={selected.length === 0}
                _disabled={{ opacity: 0.5, cursor: "default" }}
              >
                {all}
              </chakra.button>
              {options.map((v) => (
                <Box
                  as="label"
                  key={v}
                  display="flex"
                  alignItems="center"
                  gap="3"
                  px="4"
                  py="2"
                  cursor="pointer"
                  _hover={{ bg: "tone.muted.bg" }}
                >
                  <input
                    type="checkbox"
                    checked={selected.includes(v)}
                    onChange={() => toggle(v)}
                  />
                  {labelOf(v)}
                </Box>
              ))}
            </Popover.Content>
          </Popover.Positioner>
        </Portal>
      </Popover.Root>
    </>
  )
}
