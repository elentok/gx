import { Box, Text } from "@chakra-ui/react"
import type { SessionCost, SessionCostCoverage, SessionCostGroup } from "../generated/server"
import { Card } from "../ui/card/Card"
import { chartColorVar } from "../ui/day-chart/colors"
import { dayLabel } from "../ui/day-chart/dayLabel"
import { exactMoney } from "../ui/stat-card/format"
import { AXIS_GUTTER, DayTip, JUMP_COLOR, tipLines, useDayTip } from "./costTip"
import { groupColor } from "./spendBars"

const HEIGHT = 70

const latestWarningDay = (g: SessionCostGroup) =>
  g.warnings
    ?.map((w) => w.day)
    .sort()
    .at(-1)

/** The average over the whole range, every session weighted equally. */
function rangeAverage(g: SessionCostGroup) {
  const sessions = g.days.reduce((n, d) => n + d.sessions, 0)
  if (sessions === 0) return 0
  return g.days.reduce((sum, d) => sum + d.average * d.sessions, 0) / sessions
}

const slug = (name: string) => name.toLowerCase().replaceAll(" ", "-")

/** Days with no sessions are gaps: no point, and no line across them. */
function Plot({
  part,
  name,
  group,
  days,
}: {
  part: string
  /** The chart's accessible name. */
  name: string
  group: SessionCostGroup
  days: SessionCostCoverage[]
}) {
  const tip = useDayTip(days.length)
  const averages = new Map(group.days.map((d) => [d.day, d.average]))
  const values = days.map((d) => averages.get(d.day))
  const highest = Math.max(0, ...group.days.map((d) => d.average))
  const top = Math.max(0.1, highest * 1.15)
  const x = (i: number) => `${((i + 0.5) / days.length) * 100}%`
  const y = (v: number) => HEIGHT - 2 - (v / top) * (HEIGHT - 14)
  const color = chartColorVar(groupColor(group.group))
  const firstShaded = days.findIndex((d) => d.coverage !== "observed")
  const warned = new Set(group.warnings?.map((w) => w.day))
  const latestWarned = latestWarningDay(group)
  return (
    <Box>
      <Box position="relative" h={`${HEIGHT}px`} ml={`${AXIS_GUTTER}px`}>
        {/* The tooltip stays outside the slider, whose children screen readers skip. */}
        <Box
          {...tip.slider}
          role="slider"
          tabIndex={0}
          aria-label={name}
          aria-valuemin={0}
          aria-valuemax={days.length - 1}
          aria-valuenow={tip.chosen}
          aria-valuetext={tipLines(group, days[tip.chosen])
            .map((l) => l.text)
            .join(". ")}
        >
          {group.days.length > 0 && (
            <Text
              position="absolute"
              right="100%"
              mr="1"
              top={`${y(highest) - 8}px`}
              fontSize="11px"
              color="text.dim"
              whiteSpace="nowrap"
            >
              ${highest.toFixed(highest < 10 ? 2 : 0)}
            </Text>
          )}
          <svg width="100%" height={HEIGHT} style={{ overflow: "visible" }} role="img">
            <title>{`${group.group}: average cost per session by day`}</title>
            {days.map((d, i) =>
              d.coverage === "observed" ? null : (
                <rect
                  key={d.day}
                  data-testid="cost-shaded"
                  data-mock-part={i === firstShaded ? `${part}-partial-day` : undefined}
                  x={`${(i / days.length) * 100}%`}
                  width={`${100 / days.length}%`}
                  y="0"
                  height={HEIGHT - 2}
                  fill="var(--chakra-colors-text-faint)"
                  opacity="0.18"
                />
              ),
            )}
            <line
              x1="0"
              x2="100%"
              y1={HEIGHT - 2}
              y2={HEIGHT - 2}
              stroke="var(--chakra-colors-border)"
            />
            {tip.shown !== null && (
              <line
                x1={x(tip.shown)}
                x2={x(tip.shown)}
                y1="0"
                y2={HEIGHT - 2}
                stroke="var(--chakra-colors-text-dim)"
              />
            )}
            {values.map((v, i) => {
              const prev = values[i - 1]
              if (v === undefined || prev === undefined) return null
              return (
                <line
                  key={days[i].day}
                  data-testid="cost-segment"
                  x1={x(i - 1)}
                  y1={y(prev)}
                  x2={x(i)}
                  y2={y(v)}
                  stroke={color}
                  strokeWidth="1.5"
                />
              )
            })}
            {values.map((v, i) =>
              v === undefined ? null : (
                <circle
                  key={days[i].day}
                  data-testid="cost-point"
                  cx={x(i)}
                  cy={y(v)}
                  r="2"
                  fill={color}
                />
              ),
            )}
            {values.map((v, i) => {
              const { day } = days[i]
              if (v === undefined || !warned.has(day)) return null
              return (
                <g
                  key={day}
                  data-mock-part={
                    day === latestWarned ? `${part}-${slug(group.group)}-jump-mark` : undefined
                  }
                >
                  <circle
                    cx={x(i)}
                    cy={y(v)}
                    r="6"
                    fill="none"
                    stroke={JUMP_COLOR}
                    strokeWidth="2"
                  />
                  <svg x={x(i)} y={y(v) - 16} overflow="visible" role="img">
                    <title>Cost jump</title>
                    <polygon points="-4,0 4,0 0,7" fill={JUMP_COLOR} />
                  </svg>
                </g>
              )
            })}
            {/* Last, so they take the pointer over the marks. */}
            {days.map((d, i) => (
              <rect
                key={d.day}
                data-testid="cost-day"
                data-jump-day={warned.has(d.day) ? "" : undefined}
                x={`${(i / days.length) * 100}%`}
                width={`${100 / days.length}%`}
                y="0"
                height={HEIGHT}
                fill="transparent"
                {...tip.day(i)}
              />
            ))}
          </svg>
        </Box>
        {tip.shown !== null && (
          <DayTip
            lines={tipLines(group, days[tip.shown])}
            index={tip.shown}
            count={days.length}
            part={part}
          />
        )}
      </Box>
      <Box
        display="flex"
        justifyContent="space-between"
        ml={`${AXIS_GUTTER}px`}
        fontSize="11px"
        color="text.dim"
      >
        <span>{dayLabel(days[0].day)}</span>
        <span>{dayLabel(days[days.length - 1].day)}</span>
      </Box>
    </Box>
  )
}

function footnote(days: SessionCostCoverage[], groups: SessionCostGroup[]) {
  const shaded = days.filter((d) => d.coverage !== "observed")
  const quiet = ["Chat", "Other"].filter((name) => groups.some((g) => g.group === name))
  return [
    "Estimated dollars. The number by a group is its average over the last 2 days. A session counts on the day it starts.",
    shaded.length === 1 && `The shaded day, ${dayLabel(shaded[0].day)}, may be incomplete.`,
    shaded.length > 1 && "Shaded days may be incomplete.",
    quiet.length > 0 && `${quiet.join(" and ")} never ${quiet.length === 1 ? "warns" : "warn"}.`,
  ]
    .filter(Boolean)
    .join(" ")
}

/** One small chart per Agent group, each on its own scale: a Harness's average cost per session. */
export function CostPerSession({ cost }: { cost: SessionCost }) {
  const { harness, days } = cost
  const key = harness.toLowerCase()
  // Warned groups first, then the most expensive.
  const groups = [...cost.groups].sort(
    (a, b) =>
      Number(!!b.warnings?.length) - Number(!!a.warnings?.length) ||
      rangeAverage(b) - rangeAverage(a),
  )
  return (
    <Card data-mock-part={`${key}-cost-per-session`}>
      <Box display="flex" justifyContent="space-between" flexWrap="wrap" columnGap="2">
        <Text fontFamily="condensed" fontSize="17px" fontWeight="600">
          {harness} · average cost per session
        </Text>
        <Text color="text.dim" fontSize="13px">
          {dayLabel(days[0].day)} to {dayLabel(days[days.length - 1].day)} · all projects
        </Text>
      </Box>
      {groups.length === 0 ? (
        <Text color="text.muted" fontSize="13px" mt="2">
          No sessions in this range
        </Text>
      ) : (
        <>
          <Box
            display="grid"
            gridTemplateColumns={
              groups.length === 1
                ? "minmax(0, 1fr)"
                : {
                    base: "minmax(0, 1fr)",
                    sm: "repeat(2, minmax(0, 1fr))",
                    lg: "repeat(3, minmax(0, 1fr))",
                  }
            }
            gap="4"
            mt="2"
          >
            {groups.map((g) => {
              const part = `${key}-${slug(g.group)}`
              const jumped = latestWarningDay(g)
              return (
                <Box key={g.group} data-mock-part={`${key}-panel-${slug(g.group)}`}>
                  <Box display="flex" justifyContent="space-between" alignItems="baseline">
                    <Text fontSize="sm" fontWeight="600">
                      <Box
                        as="span"
                        display="inline-block"
                        w="8px"
                        h="8px"
                        borderRadius="full"
                        mr="1.5"
                        style={{ background: chartColorVar(groupColor(g.group)) }}
                      />
                      {g.group}
                      {/* The space stays outside, so a narrow header wraps before the mark. */}
                      {jumped && " "}
                      {jumped && (
                        <Box
                          as="span"
                          fontWeight="400"
                          whiteSpace="nowrap"
                          style={{ color: JUMP_COLOR }}
                        >
                          ▼ jumped {dayLabel(jumped)}
                        </Box>
                      )}
                    </Text>
                    <Text fontSize="sm">{g.latest === undefined ? "—" : exactMoney(g.latest)}</Text>
                  </Box>
                  <Plot
                    part={part}
                    name={`${harness} ${g.group}, average cost per session`}
                    group={g}
                    days={days}
                  />
                </Box>
              )
            })}
          </Box>
          <Text color="text.dim" fontSize="13px" mt="2">
            {footnote(days, groups)}
          </Text>
        </>
      )}
    </Card>
  )
}
