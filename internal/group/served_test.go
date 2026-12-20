package group

import (
	"testing"
)

// servingPair is two instances on the relay at url, where a serves another
// relay at served and b was told of it.
func servingPair(t *testing.T, url, served string) (a, b *node) {
	t.Helper()
	a = newNode(t, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", 1)
	b = newNode(t, "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", 2)
	a.dir.keys[b.id] = b.key()
	b.dir.keys[a.id] = a.key()
	a.serves = served
	a.apply(url, formerOf(b))
	b.apply(url, formerOf(a))
	eventually(t, "both list each other", func() bool { return listed(a.m, b.id) && listed(b.m, a.id) })
	return a, b
}

func TestAMemberNamesTheInstanceWhoseRelayItFollows(t *testing.T) {
	a, b := servingPair(t, startRelay(t), startRelay(t))
	eventually(t, "b follows the relay a serves", func() bool { return b.m.RelayFollowed() == a.id })
	if s := whoCalls(t, b, a.id); s.ID != b.id {
		t.Fatalf("a saw the call come from %+v, want b", s)
	}
}

func TestMembersGoBackToTheirRelayWhenTheServedOneIsWithdrawn(t *testing.T) {
	url := startRelay(t)
	a, b := servingPair(t, url, startRelay(t))
	eventually(t, "b follows the relay a serves", func() bool { return b.m.RelayFollowed() == a.id })

	a.serves = ""
	a.apply(url, nil)
	eventually(t, "b is back on its own relay", func() bool { return b.m.RelayFollowed() == "" })
	eventually(t, "both still list each other", func() bool { return listed(a.m, b.id) && listed(b.m, a.id) })
	if s := whoCalls(t, b, a.id); s.ID != b.id {
		t.Fatalf("a saw the call come from %+v, want b", s)
	}
}

func TestAServedRelayNobodyReachesLeavesTheGroupOnItsOwn(t *testing.T) {
	a, b := servingPair(t, startRelay(t), "http://127.0.0.1:1/relay/connect")
	eventually(t, "b hears of the relay a serves", func() bool {
		url, _ := b.m.Own().Following()
		return url != ""
	})
	if got := b.m.RelayFollowed(); got != "" {
		t.Fatalf("b follows %q, want nobody while it is not connected there", got)
	}
	if s := whoCalls(t, b, a.id); s.ID != b.id {
		t.Fatalf("a saw the call come from %+v, want b", s)
	}
}
