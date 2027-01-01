import { Box, chakra, Text } from "@chakra-ui/react"
import { useState } from "react"
import { BionicText } from "../../page/bionic/BionicText"
import { useBionicReading } from "../../bionicReading"
import { NoteBox } from "../../design/NoteBox"
import { Markdown } from "../../page/markdown/Markdown"
import { Button } from "../button/Button"
import { Compare } from "../compare/Compare"
import { PromptBox } from "../expandable-text/PromptBox"
import { Choice } from "./Choice"
import { PreviewLayout } from "./PreviewPane"
import {
  choicesOf,
  hasPreview,
  isAnswered,
  nameOf,
  type Answer,
  type Answers,
  type QuestionCard,
  type QuestionMode,
} from "./round"

const letterOf = (k: number) => String.fromCharCode(65 + (k % 26))

// One question of a card. `big` is the Questions-view size. `mode` says whether it shows Huh? and a note.
export function Question({
  card,
  answer,
  onChange,
  onPicked,
  big,
  mode = "round",
  onChatAbout,
}: {
  card: QuestionCard
  answer: Answer
  onChange: (a: Answer) => void
  onPicked: () => void
  big?: boolean
  mode?: QuestionMode
  /** Set on an Option preview card: declines the whole call so the person can talk about it first. */
  onChatAbout?: () => void
}) {
  const bionic = useBionicReading()
  const huh = mode === "round"
  const notes = mode !== "plain"
  const [noteOpen, setNoteOpen] = useState(!!answer.note)
  const choices = choicesOf(card)
  const text = card.kind === "text" || choices.length === 0
  const multi = card.kind === "multi-select"
  const chosen = answer.choices ?? []
  const textRow = choices.find(
    (c) => c.text && (multi ? chosen.includes(c.id) : answer.choice === c.id),
  )
  const lettered = card.kind !== "yes-no"
  const preview = hasPreview(card)
  // The option whose preview the pane shows: the pick, else the terminal's highlight, else the first.
  const shown = Math.max(
    0,
    choices.findIndex((c) => c.id === (answer.choice ?? card.highlighted)),
  )
  const rows = choices.map((c, k) => {
    const on = multi ? chosen.includes(c.id) : answer.choice === c.id
    return (
      <Choice
        key={c.id}
        label={c.label}
        letter={lettered ? letterOf(k) : undefined}
        id={lettered && !preview ? c.id : undefined}
        consequence={preview ? c.description : c.consequence}
        radius={preview ? "box" : undefined}
        bionic={bionic && lettered}
        on={on}
        recommended={card.recommended === c.id || !!card.recommended_ids?.includes(c.id)}
        onClick={() => {
          if (multi) {
            onChange({
              ...answer,
              huh: false,
              choices: on ? chosen.filter((id) => id !== c.id) : [...chosen, c.id],
            })
            return
          }
          onChange({
            ...answer,
            huh: false,
            choice: on ? undefined : c.id,
          })
          if (!on) onPicked()
        }}
      />
    )
  })
  const rowText = textRow && (
    <PromptBox
      size="sm"
      rows={big ? 5 : 2}
      label={`Answer to question ${card.label}`}
      name="question-row-text"
      title={`${textRow.label} - ${nameOf(card)}`}
      editorLabel={`Answer to question ${card.label}`}
      placeholder="Your answer"
      value={answer.text ?? ""}
      onChange={(t) => onChange({ ...answer, huh: false, text: t })}
    />
  )
  return (
    <Box display="flex" flexDirection="column" gap={big ? "3" : "2"}>
      {card.context &&
        (card.contextHref ? (
          // A new tab, so the draft and the place in the questions stay put while the ticket is read.
          <chakra.a
            href={card.contextHref}
            target="_blank"
            rel="noreferrer"
            fontSize="xs"
            color="text.dim"
            textDecoration="underline"
            aria-label={`Open ticket: ${card.context}`}
          >
            {card.context} ↗
          </chakra.a>
        ) : (
          <Text fontSize="xs" color="text.dim">
            {card.context}
          </Text>
        ))}
      <Markdown
        inline
        data-mock-part="title"
        fontSize={big ? "title" : "subtitle"}
        fontWeight="600"
      >{`${nameOf(card)} - ${card.title}`}</Markdown>
      {card.body && (
        <Markdown bionic={bionic} fontSize={big ? "lg" : "md"}>
          {card.body}
        </Markdown>
      )}
      {card.links && card.links.length > 0 && (
        <Box display="flex" flexWrap="wrap" gap="2">
          {card.links.map((l) => (
            // A new tab, so the draft and the place in the questions stay put.
            <chakra.a
              key={l.url}
              href={l.url}
              target="_blank"
              rel="noreferrer"
              fontSize="sm"
              borderWidth="1px"
              borderRadius="control"
              px="3"
              py="1"
              textDecoration="none"
            >
              {l.label} ↗
            </chakra.a>
          ))}
        </Box>
      )}
      {card.pictures && (
        <Box data-mock-part="question-pictures">
          <Compare left={card.pictures[0]} right={card.pictures[1]} />
        </Box>
      )}
      {text ? (
        <>
          {card.note && (
            <Text fontSize="xs" color="text.dim">
              <BionicText on={bionic}>{card.note}</BionicText>
            </Text>
          )}
          <PromptBox
            size="sm"
            rows={big ? 5 : 2}
            label={`Answer to question ${card.label}`}
            name="question-answer"
            title={`Answer to ${nameOf(card)} - ${card.title}`}
            placeholder="Your answer"
            value={answer.text ?? ""}
            onChange={(t) => onChange({ ...answer, huh: false, text: t })}
          />
        </>
      ) : preview ? (
        <PreviewLayout
          name={`${letterOf(shown)} ${choices[shown].label}`}
          preview={choices[shown].preview}
          missing={
            card.highlighted
              ? "This preview is on the terminal screen."
              : "No preview for this option."
          }
        >
          {rows}
          {rowText}
        </PreviewLayout>
      ) : (
        <Box display="flex" flexDirection="column" gap="2" data-mock-part="answers">
          {rows}
          {rowText}
        </Box>
      )}
      {huh && (
        <Box>
          <Choice
            label="Huh?"
            on={!!answer.huh}
            recommended={false}
            onClick={() => {
              const on = !answer.huh
              onChange({
                ...answer,
                huh: on,
                choice: on ? undefined : answer.choice,
                choices: on ? undefined : answer.choices,
              })
              if (on) onPicked()
            }}
          />
        </Box>
      )}
      {notes && (
        <Box display="flex" justifyContent="space-between" flexWrap="wrap">
          <Button
            data-mock-part="note"
            emphasis="ghost"
            tone="muted"
            size="sm"
            aria-label={`Note on question ${card.label}`}
            aria-pressed={noteOpen}
            data-note-toggle=""
            onClick={() => setNoteOpen((o) => !o)}
          >
            <svg
              width="16"
              height="16"
              viewBox="0 0 16 16"
              fill="none"
              stroke="currentColor"
              strokeWidth="1.5"
              strokeLinecap="round"
              aria-hidden="true"
            >
              <path d="M3 13l.7-3L10.5 3.2a1.4 1.4 0 0 1 2 2L5.7 12 3 13z" />
            </svg>
            Note
          </Button>
          {onChatAbout && (
            <Button
              data-mock-part="chat"
              emphasis="ghost"
              tone="muted"
              size="sm"
              onClick={onChatAbout}
            >
              Chat about this
            </Button>
          )}
        </Box>
      )}
      {notes && noteOpen && (
        <NoteBox
          name={`question ${card.label}`}
          fieldName="question-note"
          title={`Note on ${nameOf(card)} - ${card.title}`}
          placeholder="Note on this question"
          bg="surface"
          value={answer.note ?? ""}
          onChange={(note) => onChange({ ...answer, note })}
        />
      )}
    </Box>
  )
}

// A circle per question: ✓ once answered, filled for the current one. Clicking one opens it.
export function QuestionDots({
  round,
  answers,
  current,
  onPick,
}: {
  round: QuestionCard[]
  answers: Answers
  current?: number
  onPick: (k: number) => void
}) {
  return (
    <Box display="flex" gap="1.5" flexWrap="wrap">
      {round.map((c, k) => {
        const answered = isAnswered(answers[c.label], c)
        const on = k === current
        return (
          <chakra.button
            key={c.label}
            type="button"
            aria-label={`Question ${c.label}${answered ? ", answered" : ""}`}
            aria-current={on ? "step" : undefined}
            w="7"
            h="7"
            borderRadius="full"
            borderWidth="2px"
            fontSize={c.label.length > 2 ? "2xs" : "xs"}
            fontWeight="600"
            cursor="pointer"
            borderColor={answered ? "tone.done.fg" : on ? "tone.waiting.fg" : "border"}
            bg={answered ? "tone.done.fg" : on ? "tone.waiting.fg" : "transparent"}
            color={answered || on ? "surface" : "text.muted"}
            onClick={() => onPick(k)}
          >
            {answered ? "✓" : c.label}
          </chakra.button>
        )
      })}
    </Box>
  )
}
