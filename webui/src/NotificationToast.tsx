import { useEffect } from "react"
import { notificationToastEvent, useConnectionContext } from "./connection"
import { chatOnScreen } from "./design/focus"
import { currentRoutePathname, routeTarget } from "./pwa/notificationTap"
import { showToast } from "./ui/toaster"

const EVENT_TYPE = "notification-toast"

// Shows the server's Web toast notifications. The server stores none and the page does not replay
// events from an outage, so only a page that is open when one is sent shows it.
export function NotificationToast() {
  const conn = useConnectionContext()
  useEffect(() => {
    const off = conn.onEvent((_address, type, data) => {
      if (type !== EVENT_TYPE) return
      const { title, body, path } = notificationToastEvent(data)
      if (!title) return
      // The open page already shows its own state, and so does a chat beside another page's content.
      const target = routeTarget(path)
      const chat = chatOnScreen()
      const shown = [currentRoutePathname(), chat && routeTarget(`/agents/${chat}`)?.pathname]
      if (target && shown.includes(target.pathname)) return
      showToast({
        type: "info",
        title,
        description: body,
        actions: target && [{ label: "Open", onClick: target.open }],
      })
    })
    return () => {
      off()
    }
  }, [conn])
  return null
}
