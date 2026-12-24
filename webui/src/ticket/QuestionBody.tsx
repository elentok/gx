import type { ReactNode } from "react"
import type { DetailRound } from "../generated/server"
import { Question } from "../ui/question-sheet/Question"
import type { Answer, QuestionCard } from "../ui/question-sheet/round"
import { AnswerPageFrame } from "./AnswerPageFrame"

export interface QuestionBodyProps {
  /** Scroll content above the question. */
  lead?: ReactNode
  /** Scroll content below the question. */
  children?: ReactNode
}

/** One question on the answer page, drawn the same whether it can still be sent or is stale. */
export function QuestionBody({
  latest,
  answer,
  onChange,
  banner,
  footer,
  lead,
  children,
}: QuestionBodyProps & {
  latest: DetailRound
  answer: Answer
  onChange: (a: Answer) => void
  banner?: string
  footer: ReactNode
}) {
  const card: QuestionCard = {
    label: String(latest.seq),
    title: latest.summary,
    body: latest.text,
    kind: latest.kind ?? "text",
    yes: latest.yes,
    no: latest.no,
    options: latest.options,
    recommended: latest.recommended,
    links: latest.links,
    pictures: latest.pictures,
  }
  return (
    <AnswerPageFrame form banner={banner} footer={footer}>
      {lead}
      <Question card={card} answer={answer} onChange={onChange} onPicked={() => {}} />
      {children}
    </AnswerPageFrame>
  )
}
