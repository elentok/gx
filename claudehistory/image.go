package claudehistory

import (
	"encoding/base64"
	"fmt"
)

// ImageSource is the "source" field of a transcript's image content block.
type ImageSource struct {
	MediaType string `json:"media_type"`
	Data      string `json:"data"`
}

// Placeholder stands in for the image in rendered text. Without it a result
// holding only an image prints as empty, and reads as an agent that saw nothing.
func (s ImageSource) Placeholder() string {
	mediaType := s.MediaType
	if mediaType == "" {
		mediaType = "unknown media type"
	}
	decoded, err := base64.StdEncoding.DecodeString(s.Data)
	if err != nil {
		return fmt.Sprintf("[image: %s, undecodable data]", mediaType)
	}
	return fmt.Sprintf("[image: %s, %d bytes]", mediaType, len(decoded))
}
