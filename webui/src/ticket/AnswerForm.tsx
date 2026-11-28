import { Text } from "@chakra-ui/react"
import { useState } from "react"
import { ActionAnswer, type TicketDetail } from "../generated/server"
import { Button } from "../ui/button/Button"
import {
  answerBody,
  isReady,
  isTextKind,
  postAnswer,
  ReasonStale,
  refusalText,
  sentOf,
  type PostAnswer,
  type Sent,
} from "./answer"
import { clearDraft, useQuestionDraft } from "./draft"
import { FOOTER_BUTTON } from "./footerButton"
import { QuestionBody, type QuestionBodyProps } from "./QuestionBody"

// The answer area. The server decides whether it shows (the detail's actions).
// A scroll body with the Send footer outside it, for the answer page.
export function AnswerForm({
  detail,
  post = postAnswer,
  onSent,
  onStale,
  ...body
}: QuestionBodyProps & {
  detail: TicketDetail
  post?: PostAnswer
  onSent?: (sent: Sent) => void
  /** The question changed under the person: refetch so the current one shows. */
  onStale?: () => void
}) {
  const { latest } = detail
  // A new question clears the pick and the text; the note stays so a stale refusal loses nothing.
  const [answer, setAnswer] = useQuestionDraft(detail)
  const [pending, setPending] = useState(false)
  const [error, setError] = useState("")
  const [sentSeq, setSentSeq] = useState<number | null>(null)

  if (!latest || !detail.actions.includes(ActionAnswer) || sentSeq === latest.seq) return null

  const isText = isTextKind(latest.kind)
  const ready = isReady(answer, isText)

  const send = async () => {
    if (!ready || pending) return
    setPending(true)
    setError("")
    try {
      const res = await post(answerBody(detail, answer, isText))
      if ("refused" in res) {
        setError(refusalText(res))
        if (res.reason === ReasonStale) onStale?.()
      } else {
        setSentSeq(latest.seq)
        clearDraft(detail.address)
        onSent?.(sentOf(latest.seq, detail.address, res, answer.choice || answer.text))
      }
    } catch {
      setError("Could not send the answer. Try again.")
    } finally {
      setPending(false)
    }
  }

  return (
    <QuestionBody
      {...body}
      latest={latest}
      answer={answer}
      onChange={setAnswer}
      footer={
        <>
          {error && <Text role="alert">{error}</Text>}
          <Button {...FOOTER_BUTTON} disabled={!ready || pending} onClick={send}>
            Send answer
          </Button>
        </>
      }
    />
  )
}
