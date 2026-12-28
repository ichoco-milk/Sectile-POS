package network

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"

	"pos/internal/products"
)

// photos asks the other PC of a session for those that this one lacks, one at a time and once the events are here. They
// are much heavier, and nobody needs them to sell.
type photos struct {
	// isStale tells that some may be missing since the last time that it looked. Other sessions change it too.
	isStale atomic.Bool
	// missing are those that are left to ask for, and wanted the one that was asked for.
	missing []string
	wanted  string
	// unavailable are those that the other PC does not have either.
	unavailable map[string]bool
}

func (p *photos) ask(ctx context.Context, s *session, out chan<- message) error {
	if p.wanted != "" {
		return nil
	}
	if p.isStale.Swap(false) {
		var err error
		if p.missing, err = products.ListMissingImages(ctx, s.db); err != nil {
			return err
		}
	}
	for len(p.missing) > 0 {
		hash := p.missing[0]
		p.missing = p.missing[1:]
		if !p.unavailable[hash] && s.node.claimImage(hash) {
			p.wanted = hash
			return put(ctx, out, message{WantedImage: hash})
		}
	}
	return nil
}

func (p *photos) receive(ctx context.Context, s *session, image imageMessage) error {
	if image.Hash != p.wanted {
		return fmt.Errorf("the other PC sent the photo %s, which was not asked for", image.Hash)
	}
	err := products.SaveMissingImage(ctx, s.db, image.Hash, image.Content)
	if errors.Is(err, products.ErrInvalid) {
		// It is empty if the other PC does not have it either.
		if len(image.Content) > 0 {
			s.node.logger.Warn("a photo of another PC cannot be used", "device", s.peerID, "hash", image.Hash, "error", err)
		}
		if p.unavailable == nil {
			p.unavailable = make(map[string]bool)
		}
		p.unavailable[image.Hash] = true
		p.release(s, false)
		return nil
	}
	if err != nil {
		return err
	}
	p.release(s, true)
	s.node.arrived()
	return nil
}

// release ends what was asked. If the photo did not come, the other sessions try, which had left it to this one.
func (p *photos) release(s *session, hasArrived bool) {
	s.node.mu.Lock()
	defer s.node.mu.Unlock()
	delete(s.node.images, p.wanted)
	p.wanted = ""
	if hasArrived {
		return
	}
	for _, link := range s.node.links {
		if other := link.session; other != nil && other != s {
			other.photos.isStale.Store(true)
			other.wake()
		}
	}
}

// claimImage returns false if another session is already asking for that photo.
func (n *Node) claimImage(hash string) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.images[hash] {
		return false
	}
	n.images[hash] = true
	return true
}
