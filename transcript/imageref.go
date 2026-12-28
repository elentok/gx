package transcript

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"strconv"
	"strings"
)

// Images says where a read finds a conversation's pasted images.
type Images struct {
	// Dir is the folder of gx's saved copies; "" means none.
	Dir string
	// Conversation is the id of the conversation being read, and turns the
	// fallback on: an image with no saved copy is then served from the
	// conversation file. "" leaves it a placeholder. Only a closed chat and a
	// chat restored after Remove set it.
	Conversation string
}

// conversationImagePrefix opens the id of an image served from a conversation
// file, which no saved image's id does.
const conversationImagePrefix = "conv~"

// Resolve is saved, or, when saved is a placeholder and the message's line holds
// the bytes, the image named by its place in the conversation.
func (im Images) Resolve(messageID string, pos int, saved ChatImage, hasData bool) ChatImage {
	if !saved.Placeholder || im.Conversation == "" || !hasData {
		return saved
	}
	return ChatImage{ID: conversationImagePrefix + strings.Join([]string{im.Conversation, messageID, strconv.Itoa(pos)}, "~")}
}

// ParseConversationImageID splits the id of an image served from a conversation
// file.
func ParseConversationImageID(id string) (conversation, messageID string, pos int, ok bool) {
	rest, ok := strings.CutPrefix(id, conversationImagePrefix)
	parts := strings.Split(rest, "~")
	if !ok || len(parts) != 3 {
		return "", "", 0, false
	}
	pos, err := strconv.Atoi(parts[2])
	if err != nil || pos < 0 {
		return "", "", 0, false
	}
	return parts[0], parts[1], pos, true
}

type imageSource struct {
	Type string `json:"type"`
	Data string `json:"data"`
}

// inlineData is an image block's base64 text, "" when it holds no bytes.
func (b contentBlock) inlineData() string {
	var src imageSource
	if json.Unmarshal(b.Source, &src) != nil || src.Type != "base64" {
		return ""
	}
	return src.Data
}

// ConversationImage reads image pos of the person message messageID out of a
// Claude transcript. ok is false when there is no such image.
func ConversationImage(r io.Reader, messageID string, pos int) (data []byte, ok bool, err error) {
	err = forEachLineUntil(r, func(raw []byte) bool {
		var line chatLine
		if json.Unmarshal(bytes.TrimSpace(raw), &line) != nil || line.Type != "user" || line.UUID != messageID {
			return true
		}
		n := 0
		for _, b := range decodeContentBlocks(line.Message.Content) {
			if b.Type != "image" {
				continue
			}
			if n == pos {
				data, err = base64.StdEncoding.DecodeString(b.inlineData())
				ok = err == nil && len(data) > 0
			}
			n++
		}
		return false
	})
	return data, ok, err
}
