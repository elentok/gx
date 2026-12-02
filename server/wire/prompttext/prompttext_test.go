package prompttext

import (
	"testing"

	"github.com/elentok/gx/server/wire"
)

func TestValidatePromptText_BangBehindAHiddenCharacterIsRefused(t *testing.T) {
	zwsp := "\xe2\x80\x8b"
	bom := "\xef\xbb\xbf"
	for _, text := range []string{"!x", zwsp + "!x", bom + zwsp + "!x"} {
		if _, res := ValidatePromptText(text, "text"); res == nil || res.Reason != wire.ReasonPromptPrefixNotAllowed {
			t.Errorf("ValidatePromptText(%q) = %v, want the ! refusal", text, res)
		}
	}
}
