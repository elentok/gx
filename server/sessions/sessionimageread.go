package sessions

import (
	"os"
	"path/filepath"
	"slices"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/server/imagestore"
	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/sessions/closedchats"
	"github.com/elentok/gx/transcript"
)

// ChatImage is the bytes of image id of owner, a session id or a closed chat
// id. ok is false for any miss. A path never comes from the request: a saved id
// names a file of a session's images folder, and a conversation image id is
// served only from a conversation the owner is allowed to read this way.
func ChatImage(mg *Manager, owner, id string) (data []byte, ok bool) {
	conversation, message, pos, inConversation := transcript.ParseConversationImageID(id)
	dir, meta, res, err := mg.SessionDir(owner)
	if err != nil {
		return nil, false
	}
	if !res.Refused {
		if !inConversation {
			return savedImage(filepath.Join(dir, chat.ImagesDir), id)
		}
		if !meta.RestoredAfterRemove || meta.ConversationID != conversation {
			return nil, false
		}
		return conversationImage(mg, meta.ChatMeta(), message, pos)
	}

	metas, err := mg.ListSessionMetas()
	if err != nil {
		return nil, false
	}
	held, session, ok := closedchats.Find(metas, mg.Conv, owner, mg.log)
	if !ok {
		return nil, false
	}
	if !inConversation {
		// A removed chat has no session, so no saved copies.
		if session == "" {
			return nil, false
		}
		return savedImage(filepath.Join(mg.cfg.SessionsDir, session, chat.ImagesDir), id)
	}
	i := slices.IndexFunc(held, func(r conversations.Record) bool { return r.ID == conversation })
	if i < 0 {
		return nil, false
	}
	return conversationImage(mg, chat.Meta{ConversationID: conversation, Harness: held[i].Harness, Dir: held[i].Dir}, message, pos)
}

func savedImage(folder, id string) ([]byte, bool) {
	path, ok := imagestore.Find(folder, id)
	if !ok {
		return nil, false
	}
	data, err := os.ReadFile(path)
	return data, err == nil
}

// conversationImage checks the bytes, as the conversation file is not gx's own
// upload.
func conversationImage(mg *Manager, meta chat.Meta, message string, pos int) ([]byte, bool) {
	data, ok, err := chat.ConversationImage(mg.chat, meta, message, pos)
	if err != nil {
		mg.log.Warn("read a conversation image", "conversation", meta.ConversationID, "err", err)
		return nil, false
	}
	if !ok {
		return nil, false
	}
	_, refused := imagestore.Check(data)
	return data, !refused.Refused
}
