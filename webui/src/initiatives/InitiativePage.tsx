import { Box, Flex, Link, Spinner, Text } from "@chakra-ui/react"
import type { ReactNode } from "react"
import { useNavigate, useParams } from "react-router"
import { useConnectionContext } from "../connection"
import { Failure } from "../page/design/SessionControls"
import type {
  InitiativeAssumption,
  InitiativeDeferred,
  InitiativeGateNote,
  InitiativeMilestone,
  InitiativePage as InitiativeData,
  InitiativeSlice,
  InitiativeUnparsed,
} from "../generated/server"
import { agentHref, agentPath, archiveHref, designHref, sliceHref } from "../hrefs"
import { DetailPage } from "../page/DetailPage"
import { PageHeader } from "../page/PageHeader"
import { PageIcon } from "../page/PageIcon"
import { StateHeader } from "../page/StateHeader"
import { slugOf } from "../slug"
import { Button } from "../ui/button/Button"
import { Chip } from "../ui/chip/Chip"
import { EmptyState } from "../ui/empty-state/EmptyState"
import { FullScreenLoader } from "../ui/loader/FullScreenLoader"
import type { Tone } from "../ui/tone"
import { useFetched } from "../useFetched"
import { useFetchedReady } from "../useReady"
import { useWrite } from "../useWrite"
import { withKeys } from "../uniqueKeys"
import {
  fetchInitiative,
  INITIATIVE_STATE,
  postStartSession,
  type FetchInitiative,
} from "./initiatives"

const MILESTONE_TONE: Record<string, Tone> = {
  sketch: "muted",
  designing: "running",
  implementing: "waiting",
  merged: "done",
  gated: "done",
  broken: "deadlocked",
}

/** Assumption, Deferred and gate-note states share one colour per word. */
const VALUE_TONE: Record<string, Tone> = {
  unknown: "muted",
  confirmed: "done",
  broken: "deadlocked",
  open: "waiting",
  taken: "done",
  dropped: "muted",
}

const cardStyle = {
  borderWidth: "1px",
  borderColor: "hairline",
  borderRadius: "box",
  px: "3",
  py: "2.5",
  mb: "2",
  bg: "surface.raised",
} as const

function StateText({ value }: { value: string }) {
  return (
    <Text as="span" color={`tone.${VALUE_TONE[value] ?? "muted"}.fg`}>
      {value}
    </Text>
  )
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <Box as="section" aria-label={title} mt="6">
      <Text
        as="h2"
        fontSize="15px"
        fontWeight="600"
        textTransform="uppercase"
        letterSpacing="0.04em"
        color="text.muted"
        mb="2"
      >
        {title}
      </Text>
      {children}
    </Box>
  )
}

function Empty({ children }: { children: ReactNode }) {
  return (
    <Text color="text.muted" fontStyle="italic">
      {children}
    </Text>
  )
}

/** Lines the server could not parse, verbatim, in the section they came from. */
function UnparsedLines({ lines }: { lines: InitiativeUnparsed[] }) {
  return (
    <>
      {withKeys(lines, (u) => u.raw).map(({ key, item }) => (
        <Text key={key} color="text.muted" fontFamily="mono" whiteSpace="pre-wrap" data-unparsed>
          {item.raw}
        </Text>
      ))}
    </>
  )
}

/** Empty text when nothing parsed and nothing is unparsed; else the content plus the unparsed lines. */
function SectionBody({
  empty,
  count,
  unparsed,
  children,
}: {
  empty: ReactNode
  count: number
  unparsed: InitiativeUnparsed[]
  children: ReactNode
}) {
  if (count === 0 && unparsed.length === 0) return <Empty>{empty}</Empty>
  return (
    <>
      {children}
      <UnparsedLines lines={unparsed} />
    </>
  )
}

function SliceLinks({ slices }: { slices: InitiativeSlice[] }) {
  return (
    <Box
      as="span"
      display="inline-flex"
      flexWrap="wrap"
      columnGap="3"
      verticalAlign="top"
      data-mock-part="slice-links"
    >
      <Text as="span" color="text.dim">
        Slices:
      </Text>
      {slices.map((s) => (
        <Box as="span" key={s.address} whiteSpace="nowrap">
          {s.merged && (
            <Text as="span" role="img" aria-label="merged" color="tone.done.fg">
              {"✓ "}
            </Text>
          )}
          <Link href={sliceHref(s)} color="tone.running.fg">
            {slugOf(s.address)}
          </Link>
        </Box>
      ))}
    </Box>
  )
}

function DesignLinks({ m }: { m: InitiativeMilestone }) {
  const link = (href: string, text: string) => (
    <Link href={href} color="tone.running.fg" mr="3">
      {text}
    </Link>
  )
  const split = m.slices.length > 1
  const existing = m.slices.filter((s) => s.exists)
  return (
    <>
      {link(
        m.design_archived ? archiveHref(m.design_address) : designHref(m.design_address),
        `Design: ${m.design}`,
      )}
      {split && existing.length > 0 && <SliceLinks slices={existing} />}
      {!split &&
        existing.length > 0 &&
        link(sliceHref(existing[0]), `Implementation epic: ${slugOf(existing[0].address)}`)}
    </>
  )
}

function MilestoneLinks({ m }: { m: InitiativeMilestone }) {
  if (m.broken) {
    return (
      <Text as="span" color="text.muted">
        <Text as="span" color="tone.deadlocked.fg">
          broken link
        </Text>{" "}
        Design: {m.design}
      </Text>
    )
  }
  if (!m.design) {
    return (
      <Text as="span" color="text.muted">
        Sketch only: no Design yet
      </Text>
    )
  }
  return <DesignLinks m={m} />
}

function MilestoneBlock({ m, children }: { m: InitiativeMilestone; children?: ReactNode }) {
  const tone = MILESTONE_TONE[m.state] ?? "muted"
  return (
    <Box {...cardStyle} data-mock-part="milestone">
      <Box display="flex" gap="2" alignItems="center" flexWrap="wrap">
        <Text as="span" fontWeight="600">
          {m.number}. {m.name}
        </Text>
        <Chip tone={tone} fontSize="12px">
          {m.state}
        </Chip>
        <Text as="span" color="text.muted">
          {m.goal}
        </Text>
      </Box>
      <Box>
        <MilestoneLinks m={m} />
      </Box>
      {children}
    </Box>
  )
}

function AssumptionCard({ assumption }: { assumption: InitiativeAssumption }) {
  const id = `A${assumption.n}`
  return (
    <Box as="article" aria-label={id} {...cardStyle} overflowWrap="anywhere">
      <Box display="flex" alignItems="center" flexWrap="wrap" gap="2">
        <Text as="h3" fontWeight="600">
          {id}
        </Text>
        <Chip tone={VALUE_TONE[assumption.state] ?? "muted"}>{assumption.state}</Chip>
      </Box>
      <Text mt="2">{assumption.text}</Text>
      <Text mt="2" color="text.muted">
        Tested by {assumption.tested_by}
      </Text>
      <Box as="dl" mt="2">
        <Text as="dt" color="text.muted">
          Evidence
        </Text>
        <Text as="dd">{assumption.evidence}</Text>
      </Box>
    </Box>
  )
}

function DeferredCard({ deferred }: { deferred: InitiativeDeferred }) {
  const fields = [
    { label: "To", value: deferred.to },
    { label: "From", value: deferred.from },
    { label: "Why", value: deferred.why },
  ]
  return (
    <Box as="article" aria-label={deferred.item} {...cardStyle} overflowWrap="anywhere">
      <Flex align="center" wrap="wrap" gap="2">
        <Text as="h3" fontWeight="600" minW="0">
          {deferred.item}
        </Text>
        <Chip tone={VALUE_TONE[deferred.state] ?? "muted"}>{deferred.state}</Chip>
      </Flex>
      <Box as="dl" mt="2">
        {fields.map(({ label, value }) => (
          <Box key={label}>
            <Text as="dt" display="inline" color="text.muted">
              {label}
            </Text>{" "}
            <Text as="dd" display="inline">
              {value}
            </Text>
          </Box>
        ))}
      </Box>
    </Box>
  )
}

function GateNoteBlock({ g }: { g: InitiativeGateNote }) {
  const label = (text: string) => (
    <Text as="span" color="text.muted">
      {text}
    </Text>
  )
  return (
    <Box borderLeftWidth="3px" borderColor="tone.running.fg" px="3" py="1" mb="2.5">
      <Text>
        <b>{g.slug}</b> · outcome <b>{g.outcome}</b>
      </Text>
      {g.assumptions.map((a) => (
        <Text key={a.n}>
          A{a.n} · <StateText value={a.state} /> · {a.evidence}
        </Text>
      ))}
      <Text>
        {label("Taught:")} {g.taught.join("; ")}
      </Text>
      <Text>
        {label("Placements:")} {g.placed.join("; ")}
      </Text>
    </Box>
  )
}

function InitiativeSession({
  data,
  label,
  refetch,
}: {
  data: InitiativeData
  label: string
  refetch: () => void
}) {
  const navigate = useNavigate()
  const { run, pending } = useWrite()
  const start = async () => {
    await run(
      () => postStartSession({ address: data.address, milestone_action: data.milestone_action }),
      { onDone: (res) => res.session && navigate(agentPath(res.session.id)) },
    )
    // Also after a refusal: the page data holds the start error.
    refetch()
  }
  return (
    <>
      <Failure>{data.start_error ? `The session did not start: ${data.start_error}` : ""}</Failure>
      {data.session_id ? (
        <Link href={agentHref(data.session_id)} color="tone.running.fg">
          Open session
        </Link>
      ) : (
        <Button tone="running" disabled={pending} onClick={start}>
          {pending && <Spinner size="sm" />}
          {label}
        </Button>
      )}
    </>
  )
}

function InitiativeBody({ data, refetch }: { data: InitiativeData; refetch: () => void }) {
  const state = INITIATIVE_STATE[data.state] ?? { label: data.state, tone: "muted" as Tone }
  const unparsed = (section: string) => data.unparsed.filter((u) => u.section === section)
  const paragraphs = data.destination.split(/\n\s*\n/).filter((p) => p.trim())
  const action = data.milestone_action
  return (
    <Box maxW="860px" mx="auto" w="100%">
      <PageHeader
        title={data.slug}
        icon={<PageIcon kind="initiative" />}
        actions={
          <Chip tone={state.tone} fontSize="12px">
            {state.label}
          </Chip>
        }
        subtitle={`${data.project} · initiative`}
      />
      {data.unshaped && (
        <Box mt="6" display="flex" flexDirection="column" alignItems="flex-start" gap="2">
          <Text color="text.muted">Not shaped yet.</Text>
          <InitiativeSession data={data} label="Start session" refetch={refetch} />
        </Box>
      )}
      <Section title="Destination">
        <SectionBody empty="No Destination written yet." count={paragraphs.length} unparsed={[]}>
          {withKeys(paragraphs, (p) => p).map(({ key, item }) => (
            <Text key={key}>{item}</Text>
          ))}
        </SectionBody>
      </Section>
      <Section title="Milestones">
        <SectionBody
          empty="No Milestones yet."
          count={data.milestones.length}
          unparsed={unparsed("Milestones")}
        >
          {withKeys(data.milestones, (m) => String(m.number)).map(({ key, item }) => (
            <MilestoneBlock key={key} m={item}>
              {action?.milestone === item.slug && (
                <Box mt="2">
                  <InitiativeSession
                    key={action.kind}
                    data={data}
                    label={action.kind === "review" ? "Review milestone" : "Plan this milestone"}
                    refetch={refetch}
                  />
                </Box>
              )}
            </MilestoneBlock>
          ))}
        </SectionBody>
      </Section>
      <Section title="Assumptions">
        <SectionBody
          empty="No Assumptions yet."
          count={data.assumptions.length}
          unparsed={unparsed("Assumptions")}
        >
          {withKeys(data.assumptions, (a) => String(a.n)).map(({ key, item }) => (
            <AssumptionCard key={key} assumption={item} />
          ))}
        </SectionBody>
      </Section>
      <Section title="Deferred">
        <SectionBody
          empty="Nothing deferred."
          count={data.deferred.length}
          unparsed={unparsed("Deferred")}
        >
          {withKeys(data.deferred, (d) => `${d.item}|${d.to}|${d.from}`).map(({ key, item }) => (
            <DeferredCard key={key} deferred={item} />
          ))}
        </SectionBody>
      </Section>
      <Section title="Gate notes">
        <SectionBody
          empty={
            <span data-mock-part="gate-empty">
              No gate yet. The gate runs when every Slice is merged.
            </span>
          }
          count={data.gate_notes.length}
          unparsed={unparsed("Gate notes")}
        >
          {withKeys(data.gate_notes, (g) => g.slug).map(({ key, item }) => (
            <GateNoteBlock key={key} g={item} />
          ))}
        </SectionBody>
      </Section>
    </Box>
  )
}

export function InitiativePage({
  fetchDetail = fetchInitiative,
}: {
  fetchDetail?: FetchInitiative
}) {
  const address = useParams()["*"] ?? ""
  const conn = useConnectionContext()
  const name = address.slice(address.indexOf(":") + 1)
  const { data, failed, source, retry } = useFetched(
    "initiative",
    () => fetchDetail(address),
    conn,
    { id: address },
  )
  useFetchedReady({ failed, source }, data?.kind === "not-found")

  return (
    <DetailPage title={{ kind: "Initiative", name }}>
      {failed ? (
        <>
          <StateHeader title={name} />
          <Box mt="6" display="flex" alignItems="center" gap="3">
            <Text color="text.muted">Could not load the initiative</Text>
            <Button emphasis="ghost" onClick={retry}>
              Retry
            </Button>
          </Box>
        </>
      ) : !data ? (
        <>
          <StateHeader title={name} />
          <FullScreenLoader label="Loading initiative" />
        </>
      ) : data.kind === "not-found" ? (
        <>
          <StateHeader title={name} />
          <EmptyState title="Initiative not found">{address} does not exist.</EmptyState>
        </>
      ) : (
        <InitiativeBody data={data.detail} refetch={retry} />
      )}
    </DetailPage>
  )
}
