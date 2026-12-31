import { Box, type BoxProps } from "@chakra-ui/react"
import { createContext, memo, type ReactNode, useContext, useMemo } from "react"
import ReactMarkdown, { type Components, defaultUrlTransform } from "react-markdown"
import remarkGfm from "remark-gfm"
import { BionicText } from "../bionic/BionicText"
import { rehypeBionic } from "../../bionic/rehypeBionic"
import { ticketHref } from "../../hrefs"
import { FileLink } from "../files/FileLink"
import { useFileLinks, useFileLinksOn, useFoundFile } from "../../files/FileLinkContext"
import { MermaidDiagram } from "../files/MermaidDiagram"
import {
  decode,
  fileTarget,
  isRawAddress,
  linkCandidate,
  viewerRoute,
  webAddress,
  withScheme,
} from "../../files/linkTarget"
import { rawUrl } from "../../files/rawUrl"
import { FILE_CANDIDATE, remarkFileCandidates } from "../../files/remarkCandidates"
import { InlinePictures, PictureReply } from "../../pictures/InlinePictures"
import { type PictureMarker, PICTURES, rehypePictures } from "../../pictures/rehypePictures"

const inlineElements = ["strong", "em", "del", "code", "a", "span"]

const remarkPlugins = [remarkGfm]
const remarkPluginsWithFiles = [remarkGfm, remarkFileCandidates]
const rehypePlugins = [rehypeBionic]
const rehypePluginsWithPictures = [rehypeBionic, rehypePictures]
const picturePlugins = [rehypePictures]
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

// A link target that is neither http(s) nor a sibling ticket: a file path, maybe with a `#heading`.
function FileTarget({ href, children }: { href: string; children?: ReactNode }) {
  const ctx = useFileLinks()
  const { pathPart, heading, hit } = fileTarget(href)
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

/** Set inside a link: an image there is its text, so no link nests in a link. */
const InLink = createContext(false)

// An image in a reply with pictures. Only this server's raw address is loaded where it is
// written: a local file is drawn under its block, and another website gets no request.
function ReplyImage({ src, alt, files }: { src: string; alt?: string; files: boolean }) {
  const inLink = useContext(InLink)
  const candidate = linkCandidate(src)
  const found = useFoundFile(candidate)
  const web = webAddress.test(src)
  // Without file links nothing looks a path up, so a path keeps the plain image.
  if (isRawAddress(src) || (!files && !web && !hasScheme.test(src))) {
    return <img src={src} alt={alt} />
  }
  const fileName = found?.path?.split("/").pop()
  const text = alt || fileName || decode(src)
  if (inLink) return <>{text}</>
  if (web) {
    return files && candidate ? (
      <ViewerLinkTarget href={candidate}>{text}</ViewerLinkTarget>
    ) : (
      <ExternalLink href={src}>{text}</ExternalLink>
    )
  }
  if (!found?.path) return <>{text}</>
  const { heading, hit } = fileTarget(src)
  return (
    <FileLink path={found.path} line={hit?.line} heading={heading}>
      {text}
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
  pictures: boolean,
): Components {
  const components: Components = {
    a: function MarkdownLink({ href, children: label }) {
      const children = pictures ? <InLink value>{label}</InLink> : label
      // With pictures, a `//host` address is another website too, and names no file.
      if (href && (pictures ? webAddress : /^https?:\/\//i).test(href)) {
        const url = withScheme(href)
        if (files && viewerRoute.test(url)) {
          return <ViewerLinkTarget href={url}>{children}</ViewerLinkTarget>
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
  if (pictures) {
    components.img = function MarkdownReplyImage({ node: _node, src, alt }) {
      const ctx = useFileLinks()
      const path = typeof src === "string" ? src : ""
      const abs = ctx?.file ? resolveRelative(ctx.file, path) : undefined
      if (abs) return <img src={rawUrl(abs)} alt={alt} />
      return <ReplyImage src={path} alt={alt} files={files} />
    }
    components.div = function MarkdownDiv({ node: _node, ...rest }) {
      const marker = (rest as { [PICTURES.attr]?: string })[PICTURES.attr]
      if (!marker) return <div {...rest} />
      return <InlinePictures {...(JSON.parse(marker) as PictureMarker)} />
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
  pictures,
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
  /** Shows the image files the text names under their blocks. No effect without file links. */
  pictures?: boolean
} & BoxProps) {
  // Not useFileLinks(): its value changes with every verdict batch and would re-parse every message.
  const files = useFileLinksOn()
  const withPictures = files && !!pictures
  // Images follow the prop alone, so no setting lets a reply request another website.
  const components = useMemo(
    () =>
      buildComponents(
        epic,
        files,
        !!card,
        onDiagramSettled,
        !!plainTicketLinks,
        !!bionic,
        !!pictures,
      ),
    [epic, files, card, onDiagramSettled, plainTicketLinks, bionic, pictures],
  )
  let rehype = bionic ? rehypePlugins : noRehypePlugins
  if (withPictures) rehype = bionic ? rehypePluginsWithPictures : picturePlugins
  const body = (
    <ReactMarkdown
      remarkPlugins={files ? remarkPluginsWithFiles : remarkPlugins}
      rehypePlugins={rehype}
      components={components}
      urlTransform={keepTicketAddresses}
      allowedElements={inline ? inlineElements : undefined}
      unwrapDisallowed={inline}
    >
      {children}
    </ReactMarkdown>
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
        // The rule above stops at the pictures' wrapper, which has no margin of its own.
        "& > [data-picture-place]:last-child > [data-picture-group]": { marginBottom: 0 },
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
      {/* By the prop, not `withPictures`: the tree must not change when file links turn on. */}
      {pictures ? <PictureReply>{body}</PictureReply> : body}
    </Box>
  )
})
