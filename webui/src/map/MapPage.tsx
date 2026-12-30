import { Box, Text } from "@chakra-ui/react"
import { useCallback, useState } from "react"
import { Navigate } from "react-router"
import { useConnectionContext } from "../connection"
import { FileChips } from "../page/design/FileChips"
import { FilePage } from "../page/design/FilePage"
import { ImageViewer } from "../page/design/ImageViewer"
import { fetchMapImages, mapImageUrl, type FetchMapImages } from "../design/mapImages"
import { useEpicDetail, type FetchEpicDetail } from "../epic/detail"
import type { FetchEpicList } from "../epics/list"
import { FileLinkProvider } from "../files/FileLinkContext"
import type { MapRef, MapSection } from "../generated/server"
import { mapHref, routePath } from "../hrefs"
import { Markdown } from "../page/markdown/Markdown"
import { DetailPage } from "../page/DetailPage"
import { StateHeader } from "../page/StateHeader"
import { slugOf } from "../slug"
import { useDetail } from "../ticket/detail"
import { EmptyState } from "../ui/empty-state/EmptyState"
import { FullScreenLoader } from "../ui/loader/FullScreenLoader"
import { useDetailReady } from "../useReady"
import { ArchivedMapHeader, LiveMapHeader } from "./MapHeader"

interface MapPageProps {
  address: string
  archived: boolean
  fetchDetail?: FetchEpicDetail
  /** Reads the side `archived` does not name. */
  fetchOtherDetail?: FetchEpicDetail
  fetchImages?: FetchMapImages
  fetchList?: FetchEpicList
}

/** One map, live or archived: its sections and the idea's images. */
export function MapPage(props: MapPageProps) {
  return (
    <DetailPage title={{ kind: "Map", name: slugOf(props.address) }}>
      <MapContent {...props} />
    </DetailPage>
  )
}

function MapContent({
  address,
  archived,
  fetchDetail,
  fetchOtherDetail,
  fetchImages,
  fetchList,
}: MapPageProps) {
  const conn = useConnectionContext()
  const { detail, notFound, source, refetch } = useEpicDetail(address, conn, fetchDetail, {
    archived,
  })
  useDetailReady({ detail, notFound, source })
  const isMap = detail?.kind === "map"
  const paired = detail && !isMap ? detail.map : undefined
  if (paired) return <GoToMap map={paired} />
  if (notFound)
    return <OtherSide address={address} archived={!archived} fetchDetail={fetchOtherDetail} />
  return (
    <FileLinkProvider base={{ project: address.split(":")[0] }}>
      {detail && !isMap ? (
        <MapNotFound address={address} />
      ) : detail ? (
        <>
          {archived ? (
            <ArchivedMapHeader address={address} detail={detail} refetch={refetch} />
          ) : (
            <LiveMapHeader
              address={address}
              detail={detail}
              refetch={refetch}
              fetchList={fetchList}
            />
          )}
          <MapBody
            address={address}
            archived={archived}
            sections={detail.sections ?? []}
            fetchImages={fetchImages}
          />
        </>
      ) : (
        <MapLoading address={address} />
      )}
    </FileLinkProvider>
  )
}

/** The side the address names has no epic, so the map may be on the other one. */
function OtherSide({
  address,
  archived,
  fetchDetail,
}: {
  address: string
  archived: boolean
  fetchDetail?: FetchEpicDetail
}) {
  const conn = useConnectionContext()
  const { detail, notFound, source } = useEpicDetail(address, conn, fetchDetail, { archived })
  // A cached answer may name a map that has since moved, which would bounce between the two sides.
  const fresh = source === "network"
  // A map on the side that just answered "not found" would send the page back to itself.
  const map = fresh ? detail?.map : undefined
  const circular = map?.address === address && map.archived !== archived
  if (map && !circular) return <GoToMap map={map} />
  if (notFound || (fresh && detail)) return <MapNotFound address={address} />
  return <MapLoading address={address} />
}

function GoToMap({ map }: { map: MapRef }) {
  return <Navigate to={routePath(mapHref(map.address, map.archived))} replace />
}

function MapNotFound({ address }: { address: string }) {
  return (
    <>
      <StateHeader title={slugOf(address)} />
      <EmptyState title="Map not found">{address} has no map.</EmptyState>
    </>
  )
}

function MapLoading({ address }: { address: string }) {
  return (
    <>
      <StateHeader title={slugOf(address)} />
      <FullScreenLoader label="Loading map" />
    </>
  )
}

// The `Images:` and `Files:` lines with the absolute paths under them, as the server writes them into
// a new map. The attachments take the place of the images block, which the files block follows.
// The files block matches attached-file paths only, so a person's own `Files:` list stays.
const imageList = /^Images:[ \t]*\r?\n(?:\/.*(?:\r?\n|$))+/m
const fileList = /^Files:[ \t]*\r?\n(?:\/.*\/\.attached-files\/[^/\r\n]+\/[^/\r\n]+(?:\r?\n|$))+/m

// The `div` in each selector outranks the rules Markdown sets on its own box.
const bodyStyles = {
  "& div a": { color: "{colors.tone.running.fg}", textDecoration: "none" },
  "& div code": {
    fontFamily: "mono",
    fontSize: "13px",
    background: "none",
    color: "inherit",
    padding: 0,
  },
  "& div p": { margin: "0 0 8px" },
  // Markdown drops its last margin, which would put the thumbnails against the text.
  "& div > p:last-child": { marginBottom: "8px" },
  "& div strong": { fontWeight: "700" },
  "& div ul": { margin: 0, paddingInlineStart: "18px" },
}

function MapBody({
  address,
  archived,
  sections,
  fetchImages,
}: {
  address: string
  archived: boolean
  sections: MapSection[]
  fetchImages?: FetchMapImages
}) {
  const text = (markdown: string) => (
    <Markdown epic={address} plainTicketLinks={archived}>
      {markdown}
    </Markdown>
  )
  return (
    <Box
      data-mock-part="map-body"
      maxW="860px"
      w="100%"
      pb="80px"
      fontFamily="text"
      fontSize="15px"
      lineHeight="23px"
      color="text.muted"
      overflowWrap="anywhere"
      css={bodyStyles}
    >
      {sections.map((s, i) => {
        const isPrompt = s.heading === "Initial prompt"
        const [before, after] = isPrompt
          ? s.markdown.replace(fileList, "").split(imageList)
          : [s.markdown]
        return (
          // Two sections of one file may carry the same heading, and a section holds no state.
          // biome-ignore lint/suspicious/noArrayIndexKey: the heading alone is not unique
          <Box as="section" key={`${i}-${s.heading}`}>
            <Text
              as="h2"
              fontSize="16px"
              fontWeight="600"
              color="text"
              mt="22px"
              mb="6px"
              lineHeight="23px"
            >
              {s.heading}
            </Text>
            {text(before)}
            {isPrompt && (
              <Attachments address={address} archived={archived} fetchImages={fetchImages} />
            )}
            {after?.trim() ? text(after) : null}
          </Box>
        )
      })}
    </Box>
  )
}

function Attachments({
  address,
  archived,
  fetchImages = fetchMapImages,
}: {
  address: string
  archived: boolean
  fetchImages?: FetchMapImages
}) {
  const fetcher = useCallback((a: string) => fetchImages(a, archived), [fetchImages, archived])
  const { detail } = useDetail(address, useConnectionContext(), fetcher)
  const [viewing, setViewing] = useState<number>()
  const [viewingFile, setViewingFile] = useState<number>()
  // The list holds the map's images and its files, which are the entries with a size.
  const entries = Array.isArray(detail) ? detail : []
  const images = entries.filter((i) => i.id && i.size === undefined)
  const files = entries
    .flatMap(({ id, name = "", size }) => (id && size !== undefined ? [{ id, name, size }] : []))
    .sort((a, b) => a.name.localeCompare(b.name))
  const url = (id = "") => mapImageUrl(address, id, archived)
  return (
    <>
      {images.length > 0 && (
        <Box
          role="group"
          aria-label="Images"
          data-mock-part="thumbnails"
          display="flex"
          flexWrap="wrap"
          gap="10px"
        >
          {images.map((img, i) => (
            <Box
              as="button"
              key={img.id}
              aria-label={`Open image ${i + 1}`}
              onClick={() => setViewing(i)}
              boxSize="72px"
              flexShrink={0}
              borderRadius="control"
              borderWidth="1px"
              borderColor="border"
              overflow="hidden"
              cursor="pointer"
            >
              <img
                src={url(img.id)}
                alt=""
                style={{ width: "100%", height: "100%", objectFit: "cover", display: "block" }}
              />
            </Box>
          ))}
        </Box>
      )}
      {files.length > 0 && (
        <Box color="text" mt={images.length > 0 ? "8px" : undefined}>
          <FileChips
            part="map-files"
            files={files.map((f) => ({ key: f.id, name: f.name, size: f.size }))}
            onOpen={(id) => setViewingFile(files.findIndex((f) => f.id === id))}
          />
        </Box>
      )}
      {viewingFile !== undefined && (
        <FilePage files={files} start={viewingFile} onClose={() => setViewingFile(undefined)} />
      )}
      {viewing !== undefined && (
        <ImageViewer
          images={images.map((i) => ({ id: i.id }))}
          source={(img) => url(img.id)}
          start={viewing}
          mode="readOnly"
          onClose={() => setViewing(undefined)}
        />
      )}
    </>
  )
}
