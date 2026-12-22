import { chakra, Text } from "@chakra-ui/react"
import { Button } from "../ui/button/Button"
import { SETTINGS_HREF } from "../hrefs"
import { modelShortName } from "../modelName"
import type { SessionInfo } from "../generated/server"

/** The chat's newer-model banner: "Use it" only stages the model; Switch still sends it. */
export function LatestModelBanner({
  session,
  disabled,
  onUse,
  onSettings,
}: {
  session: SessionInfo
  disabled: boolean
  onUse: (model: string, effort: string) => void
  onSettings: () => void
}) {
  const { latest_model: latest, latest_effort: kept = "", latest_tiers: tiers = [] } = session
  if (!latest) return null
  const name = modelShortName(latest, session.harness)
  return (
    <>
      <chakra.div
        data-mock-part="latest-model"
        display="flex"
        alignItems="center"
        gap="2"
        mx="3"
        mt="2.5"
        px="2.5"
        py="1.5"
        borderRadius="control"
        bg="tone.running.bg"
        fontSize="xs"
      >
        <Text flex="1" color="text.muted">
          {kept ? (
            <>
              {name} is out. Keeps effort {kept}.
            </>
          ) : (
            <>{name} is out. Its default effort is used.</>
          )}
        </Text>
        <Button
          type="button"
          size="sm"
          emphasis="ghost"
          tone="running"
          disabled={disabled}
          onClick={() => onUse(latest, kept)}
        >
          Use it
        </Button>
      </chakra.div>
      {tiers.length > 0 && (
        <Text mx="3" px="2.5" pt="1" fontSize="xs" color="text.dim">
          Settings use {modelShortName(session.model ?? "", session.harness)} for the{" "}
          {tiers.join(", ")} {tiers.length === 1 ? "tier" : "tiers"}.{" "}
          <chakra.a
            href={`${SETTINGS_HREF}/s/models`}
            onClick={onSettings}
            textDecoration="underline"
          >
            Open Models settings
          </chakra.a>
          . This switch does not change Settings.
        </Text>
      )}
    </>
  )
}
