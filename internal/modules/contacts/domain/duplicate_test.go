package domain_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
)

func TestPair_OrdersTheTwoIDs(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	l1, h1 := domain.Pair(a, b)
	l2, h2 := domain.Pair(b, a)
	require.Equal(t, l1, l2)
	require.Equal(t, h1, h2)
	require.Equal(t, h1, domain.Duplicate{Low: l1, High: h1}.Other(l1))
}

func TestProvedOnBoth_NeedsTheHolderAndThePairProved(t *testing.T) {
	phone := domain.Duplicate{Reason: domain.DuplicateByPhone, Value: "+5491122334455", ValueProvedBy: domain.ProvedByWhatsApp}
	proved := domain.Contact{Phone: s("+5491122334455"), ProvedPhone: s("+5491122334455")}
	written := domain.Contact{Phone: s("+5491122334455")}
	stale := domain.Contact{Phone: s("+5491199999999"), ProvedPhone: s("+5491122334455")}

	require.True(t, phone.ProvedOnBoth(proved))
	require.False(t, phone.ProvedOnBoth(written), "the holder only wrote the phone")
	require.False(t, phone.ProvedOnBoth(stale), "a mark counts only while it is the current value")
	unproved := phone
	unproved.ValueProvedBy = ""
	require.False(t, unproved.ProvedOnBoth(proved), "the other contact only wrote the phone")

	email := domain.Duplicate{Reason: domain.DuplicateByEmail, Value: "ana@example.com", ValueProvedBy: domain.ProvedBySite}
	require.True(t, email.ProvedOnBoth(domain.Contact{Email: s("ana@example.com"), ProvedEmail: s("ana@example.com")}))
	require.False(t, email.ProvedOnBoth(domain.Contact{Email: s("otra@example.com"), ProvedEmail: s("otra@example.com")}))
}

func TestAutoMergePicks_RefusesAClashOutsideTheSharedValue(t *testing.T) {
	kept := domain.Contact{Name: s("Ana"), Phone: s("+5491122334455")}
	other := domain.Contact{Email: s("ana@example.com"), Phone: s("+54 9 11 2233-4455")}
	picks, ok := domain.AutoMergePicks(kept, other, domain.DuplicateByPhone)
	require.True(t, ok)
	require.Equal(t, domain.MergePicks{Name: domain.PickKept, Email: domain.PickOther, Phone: domain.PickKept}, picks)

	_, ok = domain.AutoMergePicks(kept, domain.Contact{Name: s("Ana María")}, domain.DuplicateByPhone)
	require.False(t, ok, "two names: a person chooses")
	_, ok = domain.AutoMergePicks(domain.Contact{Email: s("a@example.com")}, domain.Contact{Email: s("b@example.com")}, domain.DuplicateByPhone)
	require.False(t, ok, "two emails on a phone pair")
}

func TestProvedBy_JoinsWithoutRepeats(t *testing.T) {
	require.Equal(t, []string{"site", "whatsapp"}, domain.ProvedBy([]string{"whatsapp"}, []string{"site", "whatsapp"}))
}
