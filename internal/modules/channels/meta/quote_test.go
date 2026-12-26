package meta_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels/meta"
)

// Spec 0055: a Messenger or Instagram reply carries the mid it answers; a story reply does not.
func TestParse_ReplyToMID(t *testing.T) {
	raw := `{"object":"page","entry":[{"id":"100200300400","messaging":[
	 {"sender":{"id":"555000111"},"recipient":{"id":"100200300400"},"timestamp":1766700000001,"message":{"mid":"m_r","text":"esa","reply_to":{"mid":"m_orig"}}},
	 {"sender":{"id":"555000111"},"recipient":{"id":"100200300400"},"timestamp":1766700000002,"message":{"mid":"m_s","text":"lindo","reply_to":{"story":{"url":"https://lookaside.fbsbx.com/st","id":"9"}}}}
	]}]}`
	evs, err := meta.Parse(meta.Messenger, []byte(raw))
	require.NoError(t, err)
	require.Len(t, evs, 2)
	require.Equal(t, "m_orig", evs[0].ReplyTo)
	require.Empty(t, evs[1].ReplyTo)
}
