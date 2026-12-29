import { Box, chakra, Text } from "@chakra-ui/react"
import { useState } from "react"
import { useParams } from "react-router"
import { useConnectionContext } from "../connection"
import { NoteBox } from "../design/NoteBox"
import type { Choice, Group, Review, Screen } from "../generated/mockreview"
import { DetailPage } from "../page/DetailPage"
import { PageHeader } from "../page/PageHeader"
import { PageIcon } from "../page/PageIcon"
import { useShell } from "../shell/ShellContext"
import { Button } from "../ui/button/Button"
import { Card } from "../ui/card/Card"
import { Chip } from "../ui/chip/Chip"
import { Compare } from "../ui/compare/Compare"
import { ProgressRing } from "../ui/progress-ring/ProgressRing"
import { Choice as AnswerButton } from "../ui/question-sheet/Choice"
import type { Tone } from "../ui/tone"
import { Switch } from "../page/schedules/Switch"
import { Segmented } from "../page/settings/parts"
import { useFetched } from "../useFetched"
import { useFetchedReady } from "../useReady"
import { useDevice, useWide } from "../useWide"
import { useWrite } from "../useWrite"
import {
  fetchMockReview,
  finishMockReview,
  saveMockAnswer,
  saveMockMark,
  type FetchMockReview,
  type FinishMockReview,
  type SaveMockAnswer,
  type SaveMockMark,
} from "./fetch"
import { picture } from "./picture"
import { SaveFailed } from "./SaveFailed"
import { Summary } from "./Summary"
import { UpdateCard } from "./UpdateCard"
import {
  draftOf,
  isMixed,
  needsNote,
  stampedRead,
  useAnswers,
  type Answers,
  type Draft,
} from "./useAnswers"
import { useFocusOn, useReviewEscape } from "./useReviewKeys"

const ANSWERS: Record<Choice, { words: string; consequence: string }> = {
  fix: { words: "Fix the build", consequence: "Creates a fix ticket" },
  keep: { words: "Keep the build", consequence: "gx updates the mock" },
}
const UPDATES = "updates"

function status(group: Group, draft: Draft, failed: boolean): [Tone, string] {
  const [first] = draft.choices
  if (
    failed ||
    draft.choices.length === 0 ||
    draft.choices.includes(undefined) ||
    // The server does not count this either.
    (needsNote(group, draft) && !draft.note.trim())
  )
    return ["muted", "Not answered"]
  return ["done", isMixed(draft) ? "Mixed" : ANSWERS[first!].words]
}

function screenLabels(screens: Screen[]) {
  const names = screens.map(({ width }) =>
    Number(width) < 640 ? "Phone" : Number(width) < 1024 ? "Tablet" : "Desktop",
  )
  // Two screens of one size are told apart by their state.
  return names.map((n, i) =>
    names.indexOf(n) === names.lastIndexOf(n) ? n : `${n} ${screens[i].state}`,
  )
}

function ListRow({
  id,
  title,
  chip: [tone, words],
  open,
  onClick,
}: {
  id: string
  title: string
  chip: [Tone, string]
  open: boolean
  onClick: () => void
}) {
  return (
    <chakra.button
      type="button"
      aria-current={open}
      data-focus={`row:${id}`}
      display="flex"
      flexDirection="column"
      alignItems="flex-start"
      gap="2"
      p="3"
      textAlign="start"
      bg={open ? "tone.running.bg" : "surface.raised"}
      borderWidth="1px"
      borderColor={open ? "tone.running.fg" : "border"}
      borderRadius="box"
      cursor="pointer"
      onClick={onClick}
    >
      <Text as="span">{title}</Text>
      <Chip tone={tone}>{words}</Chip>
    </chakra.button>
  )
}

function GroupDetail({ group, answers }: { group: Group; answers: Answers }) {
  const draft = answers.draft(group)
  const screen = group.screens[draft.screen]
  const picked = draft.choices[draft.screen]
  const several = group.screens.length > 1
  const unshowable = group.screens.some((s) => s.unshown?.length)
  // A pick for the whole group covers every screen, so one that did not open rules out keep.
  const noKeep = draft.each ? screen?.failed : group.failed
  return (
    <Card>
      <Box display="flex" flexDirection="column" gap="3">
        <Box display="flex" flexDirection="column" gap="1">
          <Text
            as="h2"
            data-focus="title"
            tabIndex={-1}
            fontFamily="condensed"
            fontSize="lg"
            fontWeight="600"
          >
            {group.title}
          </Text>
          <Text color="text.muted">{group.reason}</Text>
          {screen?.note && <Text color="text.muted">The build Agent's note: {screen.note}</Text>}
          {screen?.changes
            .filter((c) => c.property.endsWith(" element"))
            .map((c) => (
              <Text key={`${c.part} ${c.property}`} fontSize="sm" overflowWrap="anywhere">
                {c.built_value === "absent"
                  ? `Missing: ${c.mock_value}`
                  : `Added: ${c.built_value}`}
              </Text>
            ))}
        </Box>
        {screen?.mock ? (
          <Compare
            left={picture(
              "Mock",
              screen.mock,
              screen.changes.map((c) => c.mock_box),
            )}
            right={
              screen.built
                ? picture(
                    "Build",
                    screen.built,
                    screen.changes.map((c) => c.built_box),
                  )
                : null
            }
          />
        ) : (
          <Text color="text.muted">The screen did not open, so it has no pictures.</Text>
        )}
        {several && (
          <Box display="flex" flexWrap="wrap" alignItems="center" gap="3" data-mock-part="screens">
            <Segmented
              label="Screen"
              value={String(draft.screen)}
              options={screenLabels(group.screens).map((label, i) => ({ value: String(i), label }))}
              onChange={(i) => answers.showScreen(group, Number(i))}
            />
            <Box display="flex" alignItems="center" gap="2">
              <Switch
                label="Answer each screen"
                on={draft.each}
                disabled={false}
                onToggle={() => answers.toggleEach(group)}
              />
              <Text fontSize="sm">Answer each screen</Text>
            </Box>
          </Box>
        )}
        <Box
          display="grid"
          gridTemplateColumns="repeat(auto-fit, minmax(240px, 1fr))"
          gap="2"
          data-mock-part="answers"
        >
          {(["fix", "keep"] as const).map((choice) => {
            const unkeepable = noKeep && choice === "keep"
            return (
              <AnswerButton
                key={choice}
                label={ANSWERS[choice].words}
                consequence={
                  unkeepable
                    ? "gx cannot picture a screen that does not open"
                    : unshowable && choice === "keep"
                      ? "gx stops checking this part"
                      : ANSWERS[choice].consequence
                }
                on={picked === choice}
                recommended={group.recommendation === choice}
                disabled={unkeepable}
                onClick={() => answers.pick(group, choice)}
              />
            )
          })}
        </Box>
        {answers.failed(group) && <SaveFailed onRetry={() => answers.retry(group)} />}
        {draft.choices.some(Boolean) && (
          <Box data-mock-part="note">
            <NoteBox
              key={group.id}
              name="group"
              fieldName="review-note"
              title={`Note on ${group.title}`}
              placeholder={
                needsNote(group, draft)
                  ? "Note (required): what should the build change?"
                  : "Note (optional)"
              }
              bg="surface"
              value={draft.note}
              onChange={(note) => answers.setNote(group, note)}
            />
          </Box>
        )}
      </Box>
    </Card>
  )
}

function FinishRow({
  left,
  total,
  unsaved,
  finish,
}: {
  left: number
  total: number
  unsaved: boolean
  finish: () => Promise<void>
}) {
  const { run, pending, error } = useWrite()
  const press = () =>
    run(async () => {
      await finish()
      return {}
    })
  return (
    <Card data-mock-part="finish-row">
      <Box display="flex" justifyContent="space-between" alignItems="center" gap="3">
        <Text color="text.muted">
          {total === 0 ? "Nothing to answer." : `${left} left. Answers are kept.`}
        </Text>
        <Button tone="running" disabled={left > 0 || unsaved || pending} onClick={press}>
          Finish review
        </Button>
      </Box>
      {error && (
        <Text role="alert" mt="2" color="tone.failed.fg">
          {error}
        </Text>
      )}
    </Card>
  )
}

function Body({
  review,
  answers,
  picked,
  onOpen,
  onBack,
}: {
  review: Review
  answers: Answers
  picked: string | null
  onOpen: (id: string) => void
  onBack: () => void
}) {
  const wide = useWide()
  const { repairs } = review
  const first = review.groups[0]?.id ?? (repairs.length > 0 ? UPDATES : null)
  const openId = picked ?? (wide ? first : null)
  const group = review.groups.find((g) => g.id === openId)
  const list = (
    <Box display="flex" flexDirection="column" gap="3" data-mock-part="group-list">
      {review.groups.map((g) => (
        <ListRow
          key={g.id}
          id={g.id}
          title={g.title}
          chip={status(g, answers.draft(g), answers.failed(g))}
          open={openId === g.id}
          onClick={() => onOpen(g.id)}
        />
      ))}
      {repairs.length > 0 && (
        <ListRow
          id={UPDATES}
          title={`Mock updates (${repairs.length})`}
          chip={repairs.every(answers.undone) ? ["muted", "Undone"] : ["waiting", "To check"]}
          open={openId === UPDATES}
          onClick={() => onOpen(UPDATES)}
        />
      )}
    </Box>
  )
  const detail = group ? (
    <GroupDetail key={group.id} group={group} answers={answers} />
  ) : (
    openId === UPDATES && <UpdateCard repairs={repairs} answers={answers} />
  )
  if (wide) {
    return (
      <Box display="grid" gridTemplateColumns="300px minmax(0, 1fr)" gap="4" alignItems="start">
        {list}
        {detail}
      </Box>
    )
  }
  if (openId === null) return list
  return (
    <>
      <Box>
        <Button size="sm" emphasis="secondary" onClick={onBack}>
          ‹ All groups
        </Button>
      </Box>
      {detail}
    </>
  )
}

interface Props {
  fetchReview?: FetchMockReview
  saveAnswer?: SaveMockAnswer
  finishReview?: FinishMockReview
  saveMark?: SaveMockMark
}

export function MockReviewPage(props: Props) {
  const address = useParams().address ?? ""
  // Keyed, so picks never carry over to another epic's review.
  return <AddressedReview key={address} address={address} {...props} />
}

function AddressedReview({
  address,
  fetchReview = fetchMockReview,
  saveAnswer = saveMockAnswer,
  finishReview = finishMockReview,
  saveMark = saveMockMark,
}: Props & { address: string }) {
  const conn = useConnectionContext()
  const wide = useWide()
  const { data, failed, source, retry } = useFetched(
    "mock-review",
    () => stampedRead(() => fetchReview(address)),
    conn,
    { id: address },
  )
  useFetchedReady({ failed, source })
  const review = data && data.state !== "none" ? data : null
  const answers = useAnswers(review, address, saveAnswer, saveMark)
  // Null until the Person picks, so a wide page opens the first entry and a phone the list.
  const [picked, setPicked] = useState<string | null>(null)
  const { root, focusOn } = useFocusOn(review?.state)
  const open = (id: string) => {
    setPicked(id)
    focusOn("title")
  }
  const back = () => {
    setPicked(null)
    focusOn(`row:${picked}`)
  }
  const shell = useShell()
  const drawer = useDevice() !== "desktop" && shell?.sidebarOpen ? shell : null
  useReviewEscape(() => {
    if (drawer) return drawer.close()
    if (!wide && picked !== null && review?.state === "waiting") back()
  })
  const { answered } = answers
  const count = review && `${answered}/${review.total}`
  const name = address.split(":")[1] ?? address
  return (
    <DetailPage title={{ kind: "Epic", name: "Mock review" }}>
      <PageHeader
        title="Mock review"
        icon={<PageIcon kind="epic" />}
        subtitle={
          review &&
          `${name} · ${review.later_round ? "second review · " : ""}${answered} of ${review.total} groups answered`
        }
        actions={
          review && (
            <Box data-mock-part="progress">
              <ProgressRing
                progress={review.total ? answered / review.total : 1}
                tone={answered === review.total ? "done" : "waiting"}
                kind="implementation"
                label={count!}
                size={wide ? "header" : "headerSm"}
              />
            </Box>
          )
        }
        separator
      />
      {failed ? (
        <Box mt="4" display="flex" alignItems="center" gap="3">
          <Text color="text.muted">Could not load the mock review</Text>
          <Button emphasis="ghost" onClick={retry}>
            Retry
          </Button>
        </Box>
      ) : (
        review && (
          <Box ref={root} display="flex" flexDirection="column" gap="4" mt="4" pb="6">
            {review.state === "finished" ? (
              <Summary review={review} answerWords={(g) => status(g, draftOf(g), false)[1]} />
            ) : (
              <>
                <Body
                  review={review}
                  answers={answers}
                  picked={picked}
                  onOpen={open}
                  onBack={back}
                />
                <FinishRow
                  left={review.total - answered}
                  total={review.total}
                  unsaved={answers.unsaved}
                  finish={async () => {
                    await finishReview(address)
                    focusOn("summary")
                    await retry()
                  }}
                />
              </>
            )}
          </Box>
        )
      )}
      {!failed && data?.state === "none" && (
        <Box mt="4">
          <Card data-mock-part="review-empty">
            <Text color="text.muted">No mock review is waiting.</Text>
          </Card>
        </Box>
      )}
    </DetailPage>
  )
}
