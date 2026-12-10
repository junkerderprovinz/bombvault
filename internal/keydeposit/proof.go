package keydeposit

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"fmt"
)

// A group shares one secret, so a member can speak in any other member's
// name. An install therefore signs what only it may say with an Ed25519 key:
// its deposits to the keeper that saw the key with the first one, and its
// answers about roles, the passwords and logins those give, and requests for
// a deposit to every member, which learns the key from the install itself.
// Whoever else names the install has no such key.

// The actions a proof covers.
const (
	ProofKeep = "keep"
	ProofDrop = "drop"
	// ProofKey is a member's answer to the question which key it signs with.
	ProofKey           = "key"
	ProofMeshOffer     = "mesh-offer"
	ProofRoleAsk       = "role-ask"
	ProofRoleAnswer    = "role-answer"
	ProofRoleWithdraw  = "role-withdraw"
	ProofPairing       = "pairing"
	ProofReceiverLogin = "receiver-login"
	ProofRelease       = "release"
	ProofZFSReceive    = "zfs-receive"
	// ProofSharedJoin is a member's ask to join a shared repository, and
	// ProofSharedJoined its word that it added its own key. ProofSharedLeave
	// is a member leaving it, and ProofSharedAnswer the owner's answer.
	ProofSharedJoin   = "shared-join"
	ProofSharedJoined = "shared-joined"
	ProofSharedLeave  = "shared-leave"
	ProofSharedAnswer = "shared-answer"
	// ProofLeave is a member's word that it leaves the group, and
	// ProofNotMember a former member's word that it is in the group no more.
	ProofLeave     = "leave"
	ProofNotMember = "not-member"
	// ProofSession and ProofPage are a phone's ask for a session and for a
	// page through the relay, and ProofPageAnswer an instance's answer to
	// the second.
	ProofSession    = "session"
	ProofPage       = "page"
	ProofPageAnswer = "page-answer"
	// ProofNodeAdopt and ProofNodeRelease are home taking a node on and
	// letting it go. ProofNodePlacement says where a node sends its backups,
	// and ProofNodeAPI is a request home passes to a node's own routes.
	// ProofNodeRun is home starting the backups of a section on a node,
	// ProofNodeKeep home asking a node to keep its backups itself, and
	// ProofNodePrune home having such a node age and prune them.
	// ProofNodeRecords is home asking a node for its containers, folder sets
	// and runs, and ProofNodeRecordsBack home giving them back to the node set
	// up anew. ProofNodeJoin is home asking a member of its group to become
	// its node, which answers with the node key their link derives from, and
	// ProofNodePlan home saying whether it plans the backups of a node.
	ProofNodeJoin        = "node-join"
	ProofNodePlan        = "node-plan"
	ProofNodeAdopt       = "node-adopt"
	ProofNodeRelease     = "node-release"
	ProofNodePlacement   = "node-placement"
	ProofNodeAPI         = "node-api"
	ProofNodeRun         = "node-run"
	ProofNodeKeep        = "node-keep"
	ProofNodePrune       = "node-prune"
	ProofNodeRecords     = "node-records"
	ProofNodeRecordsBack = "node-records-back"
)

// Claim is what an install says and signs. Counter only ever grows, so a call
// the other side has seen cannot be sent to it again. Deposit and Salt are a
// deposit's; another call puts what it says into Deposit.
type Claim struct {
	Action   string
	OwnerID  string
	KeeperID string
	Counter  int64
	Deposit  []byte
	Salt     []byte
}

// NewOwnerSeed returns the seed of an install's proof key.
func NewOwnerSeed() ([]byte, error) {
	seed := make([]byte, ed25519.SeedSize)
	if _, err := rand.Read(seed); err != nil {
		return nil, fmt.Errorf("keydeposit: proof key: %w", err)
	}
	return seed, nil
}

// OwnerKey returns the public half of a proof key, which the keeper holds.
func OwnerKey(seed []byte) []byte {
	return ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
}

// message spells a claim so that no two claims give the same bytes: every
// field goes in with its length.
func (c Claim) message() []byte {
	out := []byte("bombvault key deposit proof 1\x00")
	for _, field := range [][]byte{[]byte(c.Action), []byte(c.OwnerID), []byte(c.KeeperID), c.Deposit, c.Salt} {
		out = binary.BigEndian.AppendUint64(out, uint64(len(field)))
		out = append(out, field...)
	}
	return binary.BigEndian.AppendUint64(out, uint64(c.Counter)) //nolint:gosec // G115: a counter is never negative
}

// Prove signs a claim with the install's proof key.
func Prove(seed []byte, c Claim) []byte {
	return ed25519.Sign(ed25519.NewKeyFromSeed(seed), c.message())
}

// Proven reports whether proof is the claim signed by the holder of key.
func Proven(key, proof []byte, c Claim) bool {
	return len(key) == ed25519.PublicKeySize && ed25519.Verify(key, c.message(), proof)
}
