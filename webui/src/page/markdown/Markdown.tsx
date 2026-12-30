import { Box, type BoxProps } from "@chakra-ui/react"
import { memo, type ReactNode, useMemo } from "react"
import ReactMarkdown, { type Components, defaultUrlTransform } from "react-markdown"
import remarkGfm from "remark-gfm"
import { BionicText } from "../bionic/BionicText"
import { rehypeBionic } from "../../bionic/rehypeBionic"
import { ticketHref } from "../../hrefs"
import { FileLink } from "../files/FileLink"
import { useFileLinks, useFileLinksOn, useFoundFile } from "../../files/FileLinkContext"
import { MermaidDiagram } from "../files/MermaidDiagram"
import { detectPaths } from "../../files/paths"
import { rawUrl } from "../../files/rawUrl"
import { FILE_CANDIDATE, remarkFileCandidates } from "../../files/remarkCandidates"

const inlineElements = ["strong", "em", "del", "code", "a", "span"]

const remarkPlugins = [remarkGfm]
const remarkPluginsWithFiles = [remarkGfm, remarkFileCandidates]
const rehypePlugins = [rehypeBionic]
const noRehypePlugins: never[] = []

const hasScheme = /^[a-z][a-z0-9+.-]*:/i

/** The absolute path of a relative `src` next to `file`, or undefined for anything else. */
function resolveRelative(file: string, src: string): string | undefined {
  if (
    !src ||
    src.startsWith("/") ||
    src.startsWith("#") ||
    src.startsWith("~/") ||
    hasScheme.test(src)
  ) {
    return undefined
  }
  const parts = file.split("/").slice(0, -1)
  for (const seg of decode(src.split(/[?#]/)[0]).split("/")) {
    if (seg === "..") parts.pop()
    else if (seg !== "." && seg !== "") parts.push(seg)
  }
  return parts.join("/") || "/"
}

const siblingTicketLink = /^(?:issues\/)?(\d+[a-z]*)-[^/]*\.md$/

const ticketAddressLink = /^[\w.-]+:[\w.-]+\/\d+[a-z]*$/

// react-markdown reads a "project:" prefix as an unsafe protocol and blanks the href.
const keepTicketAddresses = (url: string) =>
  ticketAddressLink.test(url) ? url : defaultUrlTransform(url)

function decode(href: string) {
  try {
    return decodeURI(href)
  } catch {
    return href
  }
}

// A link target that is neither http(s) nor a sibling ticket: a file path, maybe with a `#heading`.
function FileTarget({ href, children }: { href: string; children?: ReactNode }) {
  const ctx = useFileLinks()
  const target = decode(href)
  const hash = target.indexOf("#")
  const pathPart = hash < 0 ? target : target.slice(0, hash)
  const heading = hash < 0 ? undefined : target.slice(hash + 1) || undefined
  const hit =
    pathPart && !hasScheme.test(pathPart)
      ? detectPaths(pathPart, { wholeText: true })[0]
      : undefined
  const found = useFoundFile(hit?.path)
  if (!pathPart) {
    if (!ctx?.file || !heading) return <>{children}</>
    return (
      <FileLink path={ctx.file} heading={heading}>
        {children}
      </FileLink>
    )
  }
  if (!found?.path) return <>{children}</>
  return (
    <FileLink path={found.path} line={hit?.line} heading={heading}>
      {children}
    </FileLink>
  )
}

const viewerRoute = /^https:\/\/[^/?#]+\/?#\/files\//i

function ExternalLink({ href, children }: { href: string; children?: ReactNode }) {
  return (
    <a href={href} target="_blank" rel="noopener noreferrer">
      {children}
    </a>
  )
}

// A full link to a viewer page. The server says whether it is its own: then it is a
// file link, which opens in this window. Any other one stays an external link.
function ViewerLinkTarget({ href, children }: { href: string; children?: ReactNode }) {
  const found = useFoundFile(href)
  if (!found?.path) return <ExternalLink href={href}>{children}</ExternalLink>
  const query = new URLSearchParams(href.split("#")[1].split("?")[1])
  return (
    <FileLink
      path={found.path}
      line={Number(query.get("line")) || undefined}
      heading={query.get("heading") ?? undefined}
    >
      {children}
    </FileLink>
  )
}

function Candidate({
  path,
  line,
  bionic = false,
  children,
}: {
  path: string
  line?: number
  bionic?: boolean
  children?: ReactNode
}) {
  const found = useFoundFile(path)
  if (!found?.path) {
    // A file-candidate span holds one text child (set by `remarkFileCandidates`); any other child stays plain on purpose.
    if (typeof children === "string") return <BionicText on={bionic}>{children}</BionicText>
    return <>{children}</>
  }
  return (
    <FileLink path={found.path} line={line}>
      {children}
    </FileLink>
  )
}

function candidateProps(props: object) {
  const p = props as { [FILE_CANDIDATE.attr]?: string; "data-line"?: string }
  const path = p[FILE_CANDIDATE.attr]
  if (!path) return null
  return { path, line: p["data-line"] ? Number(p["data-line"]) : undefined }
}

const mermaidFence = /(?:^|\s)language-mermaid(?:\s|$)/

function buildComponents(
  epic: string | undefined,
  files: boolean,
  card: boolean,
  onDiagramSettled: (() => void) | undefined,
  plainTicketLinks: boolean,
  bionic: boolean,
): Components {
  const components: Components = {
    a: function MarkdownLink({ href, children }) {
      if (href && /^https?:\/\//i.test(href)) {
        if (files && viewerRoute.test(href)) {
          return <ViewerLinkTarget href={href}>{children}</ViewerLinkTarget>
        }
        return <ExternalLink href={href}>{children}</ExternalLink>
      }
      // A page of this app: only a hash route, so it cannot carry a scheme.
      if (href?.startsWith("#/")) return <a href={href}>{children}</a>
      const id = href?.match(siblingTicketLink)?.[1]
      const isAddress = !!href && ticketAddressLink.test(href)
      if (plainTicketLinks && (id || isAddress)) return <>{children}</>
      if (isAddress) return <a href={ticketHref(href)}>{children}</a>
      if (epic && id) return <a href={ticketHref(`${epic}/${id}`)}>{children}</a>
      if (files && href) return <FileTarget href={href}>{children}</FileTarget>
      return <>{children}</>
    },
  }
  if (onDiagramSettled) {
    // A diagram replaces the whole <pre>, so it gets no code-block box.
    components.pre = function MarkdownPre({ node, children }) {
      const first = node?.children[0]
      const cls = first?.type === "element" ? first.properties.className : undefined
      return Array.isArray(cls) && cls.includes("language-mermaid") ? (
        children
      ) : (
        <pre>{children}</pre>
      )
    }
  }
  if (files) {
    components.img = function MarkdownImage({ node: _node, src, alt }) {
      const ctx = useFileLinks()
      const abs = ctx?.file && typeof src === "string" ? resolveRelative(ctx.file, src) : undefined
      if (!abs) return <img src={src} alt={alt} />
      return <img src={rawUrl(abs)} alt={alt} />
    }
    components.span = function MarkdownSpan({ node: _node, children, ...rest }) {
      const c = candidateProps(rest)
      if (!c) return <span {...rest}>{children}</span>
      return (
        <Candidate {...c} bionic={bionic}>
          {children}
        </Candidate>
      )
    }
    components.code = function MarkdownCode({ node: _node, children, ...rest }) {
      if (onDiagramSettled && mermaidFence.test(rest.className ?? "")) {
        return (
          <MermaidDiagram
            source={String(children).replace(/\n$/, "")}
            onSettled={onDiagramSettled}
          />
        )
      }
      const c = candidateProps(rest)
      if (!c) return <code {...rest}>{children}</code>
      return (
        <code>
          <Candidate {...c}>{children}</Candidate>
        </code>
      )
    }
  }
  if (card) {
    // A preview card shows a relative image as its alt text: the image is not fetched there.
    components.img = function CardImage({ node: _node, src, alt }) {
      if (typeof src === "string" && /^https?:\/\//i.test(src)) return <img src={src} alt={alt} />
      return <>{alt}</>
    }
  }
  return components
}

// Server text written in markdown, such as an epic summary or a ticket body. react-markdown builds
// React elements and ignores raw HTML, so the text cannot inject markup. `epic` is the "project:epic"
// address that sibling ticket links resolve against. `smallHeadings` shrinks its own `##` headings
// below the page's section headings. `inline` keeps only inline markup inside a span, for text that
// sits in a button or a line, such as an option label. It is memoized: parsing is slow, and a page
// that re-renders on each keystroke (a Grilling round) would re-parse every card.
export const Markdown = memo(function Markdown({
  children,
  epic,
  smallHeadings,
  inline,
  onDiagramSettled,
  card,
  plainTicketLinks,
  bionic,
  ...box
}: {
  children: string
  epic?: string
  /** Shows both ticket link forms as text, for a page whose tickets cannot be opened. */
  plainTicketLinks?: boolean
  smallHeadings?: boolean
  inline?: boolean
  /** Set by the file viewer: ```mermaid fences render as diagrams, and this runs as each one settles. */
  onDiagramSettled?: () => void
  /** A hover card body: relative images show their alt text. */
  card?: boolean
  /** Bolds the start of each word in the prose. Passed by the caller: this component never reads the preference. */
  bionic?: boolean
} & BoxProps) {
  // Not useFileLinks(): its value changes with every verdict batch and would re-parse every message.
  const files = useFileLinksOn()
  const components = useMemo(
    () => buildComponents(epic, files, !!card, onDiagramSettled, !!plainTicketLinks, !!bionic),
    [epic, files, card, onDiagramSettled, plainTicketLinks, bionic],
  )
  return (
    <Box
      as={inline ? "span" : undefined}
      {...box}
      data-small-headings={smallHeadings ? "" : undefined}
      css={{
        "&[data-small-headings] h2": { fontSize: "md", fontWeight: "600" },
        // A wide table scrolls on its own; overflowWrap resets the chat's "anywhere" so cells do not squeeze.
        "& table": {
          borderCollapse: "collapse",
          marginBlock: "2",
          display: "block",
          maxWidth: "100%",
          overflowX: "auto",
          overflowWrap: "normal",
        },
        "& th, & td": {
          border: "1px solid {colors.border}",
          paddingInline: "2",
          paddingBlock: "1",
        },
        "& > :first-child": { marginTop: 0 },
        "& > :last-child": { marginBottom: 0 },
        "& p, & ul, & ol": { marginBlock: "2" },
        "& ul, & ol": { paddingInlineStart: "6" },
        "& ul": { listStyleType: "disc" },
        "& ol": { listStyleType: "decimal" },
        "& strong": { fontWeight: "600" },
        "& a": { color: "{colors.tone.done.fg}", textDecoration: "underline" },
        "& code": {
          background: "{colors.tone.running.bg}",
          color: "{colors.tone.running.fg}",
          borderRadius: "{radii.tiny}",
          paddingInline: "1",
          fontSize: "0.9em",
        },
        "& pre": {
          background: "{colors.surface.raised}",
          borderRadius: "{radii.control}",
          paddingInline: "3",
          paddingBlock: "2",
          marginBlock: "2",
          // Leave room for macOS overlay scrollbars before the following paragraph.
          marginBottom: "4",
          overflowX: "auto",
          maxWidth: "100%",
          overflowWrap: "normal",
          lineHeight: "1.5",
        },
        "& pre code": { background: "none", color: "inherit", padding: 0, fontSize: "0.85em" },
      }}
    >
      <ReactMarkdown
        remarkPlugins={files ? remarkPluginsWithFiles : remarkPlugins}
        rehypePlugins={bionic ? rehypePlugins : noRehypePlugins}
        components={components}
        urlTransform={keepTicketAddresses}
        allowedElements={inline ? inlineElements : undefined}
        unwrapDisallowed={inline}
      >
        {children}
      </ReactMarkdown>
    </Box>
  )
})
