package kite

import (
	"context"
	"fmt"
)

// RefRecovery reports the outcome of recovering a stale ref after a DOM
// re-render. OldRef is the ref the caller held, NewRef is the ref of the
// uniquely matched element in the fresh snapshot, and SnapshotGeneration is
// the new snapshot generation.
type RefRecovery struct {
	OldRef             string `json:"old_ref"`
	NewRef             string `json:"new_ref"`
	SnapshotGeneration uint64 `json:"snapshot_generation"`
}

// refDescriptor returns the snapshot node identity (role + accessible name)
// recorded for ref, along with the page URL of the snapshot it came from.
// The newest generation that knows ref wins.
func (p *Page) refDescriptor(ref string) (Node, string, bool) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	var bestGen uint64
	var best Node
	var bestURL string
	found := false
	for gen, nodes := range p.refIdentities {
		n, ok := nodes[ref]
		if !ok {
			continue
		}
		if !found || gen > bestGen {
			bestGen = gen
			best = n
			bestURL = p.refSnapURL[gen]
			found = true
		}
	}
	return best, bestURL, found
}

// RecoverRef re-snapshots the page once and re-resolves oldRef by its recorded
// role and accessible name. It succeeds only when exactly one node in the
// fresh snapshot matches and the page URL did not change; otherwise it fails
// closed with ErrStaleRef.
func (p *Page) RecoverRef(ctx context.Context, oldRef string) (RefRecovery, error) {
	if oldRef == "" {
		return RefRecovery{}, fmt.Errorf("%w: empty ref", ErrStaleRef)
	}
	old, oldURL, ok := p.refDescriptor(oldRef)
	if !ok || (old.Role == "" && old.Name == "") {
		return RefRecovery{}, fmt.Errorf("%w: no snapshot identity for %s", ErrStaleRef, oldRef)
	}
	snap, err := p.Snapshot(ctx, SnapshotOptions{forceFresh: true})
	if err != nil {
		return RefRecovery{}, fmt.Errorf("recover ref %s: snapshot: %w", oldRef, err)
	}
	if oldURL != "" && snap.URL != "" && oldURL != snap.URL {
		return RefRecovery{}, fmt.Errorf("%w: page URL changed (%s -> %s)", ErrStaleRef, oldURL, snap.URL)
	}
	var matches []Node
	for _, n := range snap.Nodes {
		if n.Ref != "" && n.Role == old.Role && n.Name == old.Name {
			matches = append(matches, n)
		}
	}
	switch len(matches) {
	case 0:
		return RefRecovery{}, fmt.Errorf("%w: target %s %q not found after re-snapshot", ErrStaleRef, old.Role, old.Name)
	case 1:
		return RefRecovery{
			OldRef:             oldRef,
			NewRef:             matches[0].Ref,
			SnapshotGeneration: snap.Generation,
		}, nil
	default:
		return RefRecovery{}, fmt.Errorf("%w: %d elements match %s %q, ambiguous", ErrStaleRef, len(matches), old.Role, old.Name)
	}
}
