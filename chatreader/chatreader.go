// Package chatreader reads a conversation file of any harness into one message
// list. It sits above transcript and codexsession because the Codex reader
// returns transcript.ChatMessage.
package chatreader

import (
	"io"
	"os"
	"strings"

	"github.com/klauspost/compress/zstd"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/transcript"
)

// Result is one read of a conversation file. Unreadable is set for a Codex
// rollout that has turns but no readable message; CodexVersion is then the
// version that wrote it.
type Result struct {
	Messages     []transcript.ChatMessage
	Unreadable   bool
	CodexVersion string
}

// Read reads a conversation of harness kind from r. Every kind but Codex
// writes the Claude format.
func Read(kind agentrunner.Kind, r io.Reader, images transcript.Images) (Result, error) {
	if kind == harness.Codex {
		chat, err := codexsession.ReadChatImages(r, images)
		if err != nil {
			return Result{}, err
		}
		return Result{Messages: chat.Messages, Unreadable: chat.Unreadable(), CodexVersion: chat.Version}, nil
	}
	msgs, err := transcript.ReadChatImages(r, images)
	return Result{Messages: msgs}, err
}

// maxArchiveBytes caps how far a decoded archive may expand.
const maxArchiveBytes = 256 << 20

// ReadZstdFile decodes the zstd file at path in memory and reads it as Read
// does. A corrupt file is an error; a decode stops at maxArchiveBytes.
func ReadZstdFile(kind agentrunner.Kind, path string, images transcript.Images) (Result, error) {
	r, closeFile, err := openZstd(path)
	if err != nil {
		return Result{}, err
	}
	defer closeFile()
	return Read(kind, r, images)
}

func openZstd(path string) (io.Reader, func(), error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	dec, err := zstd.NewReader(f, zstd.WithDecoderMaxMemory(maxArchiveBytes))
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return io.LimitReader(dec, maxArchiveBytes), func() { dec.Close(); f.Close() }, nil
}

// ConversationImage reads image pos of the message messageID out of the
// conversation file at path, which may be a zstd archive. ok is false when there
// is no such image.
func ConversationImage(kind agentrunner.Kind, path, messageID string, pos int) (data []byte, ok bool, err error) {
	var r io.Reader
	if strings.HasSuffix(path, ".zst") {
		zr, closeFile, err := openZstd(path)
		if err != nil {
			return nil, false, err
		}
		defer closeFile()
		r = zr
	} else {
		f, err := os.Open(path)
		if err != nil {
			return nil, false, err
		}
		defer f.Close()
		r = f
	}
	if kind == harness.Codex {
		return codexsession.ConversationImage(r, messageID, pos)
	}
	return transcript.ConversationImage(r, messageID, pos)
}

// ReadFile is Read over the file at path. ok is false if the file doesn't
// exist yet.
func ReadFile(kind agentrunner.Kind, path string, images transcript.Images) (res Result, ok bool, err error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Result{}, false, nil
		}
		return Result{}, false, err
	}
	defer f.Close()
	res, err = Read(kind, f, images)
	return res, err == nil, err
}
