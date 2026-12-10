import { Box, Link, Spinner, Text } from "@chakra-ui/react"
import type { ReactNode } from "react"
import { useNavigate, useParams } from "react-router"
import { useConnectionContext } from "../connection"
import { Failure } from "../design/SessionControls"
import type {
  InitiativeAssumption,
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

const headCell = {
  textAlign: "left",
  fontWeight: "500",
  fontSize: "12px",
  color: "text.muted",
  py: "1",
  px: "2",
  borderBottomWidth: "1px",
  borderColor: "hairline",
  overflowWrap: "anywhere",
} as const

const bodyCell = {
  py: "1",
  px: "2",
  verticalAlign: "top",
  borderBottomWidth: "1px",
  borderColor: "hairline",
  overflowWrap: "anywhere",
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

function DataTable({
  heads,
  rows,
}: {
  heads: string[]
  rows: { key: string; cells: ReactNode[] }[]
}) {
  if (rows.length === 0) return null
  return (
    <Box as="table" w="100%" borderCollapse="collapse">
      <Box as="thead">
        <Box as="tr">
          {heads.map((h) => (
            <Box as="th" key={h} {...headCell}>
              {h}
            </Box>
          ))}
        </Box>
      </Box>
      <Box as="tbody">
        {rows.map(({ key, cells }) => (
          <Box as="tr" key={key}>
            {cells.map((cell, c) => (
              <Box as="td" key={heads[c]} {...bodyCell}>
                {cell}
              </Box>
            ))}
          </Box>
        ))}
      </Box>
    </Box>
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
        link(sliceHref(existing[0]), `Impl epic: ${slugOf(existing[0].address)}`)}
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

function MilestoneBlock({ m }: { m: InitiativeMilestone }) {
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

/** The controls of an unshaped Initiative: start its shaping session, or open the running one. */
function Shaping({ data, refetch }: { data: InitiativeData; refetch: () => void }) {
  const navigate = useNavigate()
  const { run, pending } = useWrite()
  if (!data.unshaped) return null
  const start = async () => {
    await run(() => postStartSession({ address: data.address }), {
      onDone: (res) => res.session && navigate(agentPath(res.session.id)),
    })
    // Also after a refusal: the page data holds the start error.
    refetch()
  }
  return (
    <Box mt="6" display="flex" flexDirection="column" alignItems="flex-start" gap="2">
      <Text color="text.muted">Not shaped yet.</Text>
      <Failure>{data.start_error ? `The session did not start: ${data.start_error}` : ""}</Failure>
      {data.session_id ? (
        <Link href={agentHref(data.session_id)} color="tone.running.fg">
          Open session
        </Link>
      ) : (
        <Button tone="running" disabled={pending} onClick={start}>
          {pending && <Spinner size="sm" />}
          Start session
        </Button>
      )}
    </Box>
  )
}

function InitiativeBody({ data, refetch }: { data: InitiativeData; refetch: () => void }) {
  const state = INITIATIVE_STATE[data.state] ?? { label: data.state, tone: "muted" as Tone }
  const unparsed = (section: string) => data.unparsed.filter((u) => u.section === section)
  const paragraphs = data.destination.split(/\n\s*\n/).filter((p) => p.trim())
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
      <Shaping data={data} refetch={refetch} />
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
            <MilestoneBlock key={key} m={item} />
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
          <DataTable
            heads={["Item", "To", "Why", "From", "State"]}
            rows={withKeys(data.deferred, (d) => `${d.item}|${d.to}|${d.from}`).map(
              ({ key, item: d }) => ({
                key,
                cells: [d.item, d.to, d.why, d.from, <StateText key="state" value={d.state} />],
              }),
            )}
          />
        </SectionBody>
      </Section>
      <Section title="Gate notes">
        <SectionBody
          empty={
            <span data-mock-part="gate-empty">
              No gate yet. The gate runs when every Slice is merged: re-run{" "}
              <code>/gx-initiative {data.address}</code>.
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
