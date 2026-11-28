import type { TicketDetail } from "../generated/server"
import { BackButton } from "./AnswerPageFrame"
import { useQuestionDraft } from "./draft"
import { QuestionBody, type QuestionBodyProps } from "./QuestionBody"

/** A question that can no longer be sent: what was typed, the banner and only a way back. */
export function StaleAnswer({
  detail,
  banner,
  onBack,
  ...body
}: QuestionBodyProps & { detail: TicketDetail; banner: string; onBack: () => void }) {
  const [answer, setAnswer] = useQuestionDraft(detail)
  if (!detail.latest) return null
  return (
    <QuestionBody
      {...body}
      latest={detail.latest}
      answer={answer}
      onChange={setAnswer}
      banner={banner}
      footer={<BackButton onClick={onBack} />}
    />
  )
}
