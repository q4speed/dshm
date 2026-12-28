package service

import "sync"

// Only active streams are counted. No device identifiers or history.
type Presence struct {
	mu   sync.Mutex
	live map[string]map[chan struct{}]bool
}

func (p *Presence) Subscribe(id string) (<-chan struct{}, func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.live == nil {
		p.live = make(map[string]map[chan struct{}]bool)
	}
	if p.live[id] == nil {
		p.live[id] = make(map[chan struct{}]bool)
	}
	ch := make(chan struct{})
	p.live[id][ch] = true
	return ch, func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		delete(p.live[id], ch)
		if len(p.live[id]) == 0 {
			delete(p.live, id)
		}
	}
}
func (p *Presence) Revoke(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for c := range p.live[id] {
		close(c)
	}
	delete(p.live, id)
}
func (p *Presence) IDs() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	ids := make([]string, 0, len(p.live))
	for id := range p.live {
		ids = append(ids, id)
	}
	return ids
}
