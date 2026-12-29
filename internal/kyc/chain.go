package kyc

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
)

// The register is tamper-evident, and the word is used because the thing is
// built. Each entry stores the hash of the entry before it together with a hash
// of its own content; changing any saved field, or cutting an entry out of the
// middle, leaves a hash that no longer matches, and VerifyChain re-walks the
// whole chain and names the first entry where it breaks.
//
// This does not stop someone with the file from rewriting the whole chain from a
// chosen point — nothing on one machine can. It makes a quiet edit to one past
// KYC record show up, which is the property a statutory record of client due
// diligence actually needs.

// EntryVersion tags the canonical form an entry's hash is taken over. It is part
// of the hashed content, so a later version that adds a field hashes under its
// own tag and every entry already written still verifies under the tag it was
// written with. Never change what v1 means.
const EntryVersion = "kyc-entry-v1"

const (
	fieldSep  = "\x1f"
	recordSep = "\x1e"
	itemSep   = "\x1d"
	pairSep   = "\x1c"
)

func boolField(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

// ownersField renders the owner list into the canonical string. Order is
// preserved as stored; the entry is sealed exactly as written.
func ownersField(owners []Owner) string {
	parts := make([]string, 0, len(owners))
	for _, o := range owners {
		parts = append(parts, o.Name+pairSep+strconv.Itoa(o.OwnershipBps)+pairSep+o.Note)
	}
	return strings.Join(parts, itemSep)
}

// canonical is the exact byte string an entry's hash is taken over. The field
// order is fixed for a given version and must never be reordered or have a field
// removed: doing so would make every entry already on disk verify as broken.
func (e Entry) canonical() string {
	fields := []string{
		strconv.Itoa(e.Seq),
		e.RecordedAt,
		e.ClientID,
		e.ClientName,
		e.ClientType,
		strings.Join(e.Activities, itemSep),
		e.ScopeNote,
		e.IDType,
		e.IDRef,
		e.IDNote,
		ownersField(e.Owners),
		boolField(e.PEPDeclared),
		e.PEPNote,
		strings.Join(e.RiskFactors, itemSep),
		string(e.RelationshipStart.String()),
		string(e.TransactionDate.String()),
		string(e.RelationshipEnd.String()),
		string(e.AccountClosed.String()),
		strconv.Itoa(e.Supersedes),
		e.Reason,
		strconv.Itoa(e.Snap.BOThresholdBps),
		strconv.Itoa(e.Snap.TxnRetentionYears),
		strconv.Itoa(e.Snap.IdentityRetentionYears),
	}
	version := e.Version
	if version == "" {
		version = EntryVersion
	}
	return version + recordSep + strings.Join(fields, fieldSep)
}

// hashOf is the stored hash of an entry: the hash of the previous entry's hash
// followed by this entry's canonical content.
func hashOf(prevHash string, e Entry) string {
	sum := sha256.Sum256([]byte(prevHash + recordSep + e.canonical()))
	return hex.EncodeToString(sum[:])
}

// ChainVerdict is the result of re-walking the whole chain.
type ChainVerdict struct {
	OK       bool   `json:"ok"`
	Count    int    `json:"count"`
	BrokenAt int    `json:"brokenAt"` // the seq of the first bad entry, 0 if none
	Detail   string `json:"detail"`
}

// VerifyChain re-walks entries in order and reports the first entry whose stored
// hash does not match its content, or whose link to the entry before it is
// wrong. Entries must be in the order they were appended (by Seq).
func VerifyChain(entries []Entry) ChainVerdict {
	prev := ""
	for i, e := range entries {
		if e.PrevHash != prev {
			return ChainVerdict{
				Count:    len(entries),
				BrokenAt: e.Seq,
				Detail:   "the link into record #" + strconv.Itoa(e.Seq) + " does not match the record before it: a record may have been inserted, removed or reordered",
			}
		}
		if e.Hash != hashOf(prev, e) {
			return ChainVerdict{
				Count:    len(entries),
				BrokenAt: e.Seq,
				Detail:   "record #" + strconv.Itoa(e.Seq) + " (position " + strconv.Itoa(i+1) + ") has been changed since it was recorded: its contents no longer match its seal",
			}
		}
		prev = e.Hash
	}
	return ChainVerdict{OK: true, Count: len(entries), Detail: "every record's seal matches its contents and the chain is unbroken"}
}
