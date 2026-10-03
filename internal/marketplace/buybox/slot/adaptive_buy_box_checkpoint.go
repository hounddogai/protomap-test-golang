package slot

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AdaptiveBuyBoxCheckpointStatus where a adaptive buy box checkpoint is in its life cycle.
type AdaptiveBuyBoxCheckpointStatus string

const (
	AdaptiveBuyBoxCheckpointStatusIdle     AdaptiveBuyBoxCheckpointStatus = "idle"
	AdaptiveBuyBoxCheckpointStatusWarming  AdaptiveBuyBoxCheckpointStatus = "warming"
	AdaptiveBuyBoxCheckpointStatusReady    AdaptiveBuyBoxCheckpointStatus = "ready"
	AdaptiveBuyBoxCheckpointStatusDraining AdaptiveBuyBoxCheckpointStatus = "draining"
	AdaptiveBuyBoxCheckpointStatusStopped  AdaptiveBuyBoxCheckpointStatus = "stopped"
)

// AdaptiveBuyBoxCheckpoint is the record of a adaptive buy box checkpoint and its current status.
type AdaptiveBuyBoxCheckpoint struct {
	Code      string
	Label     string
	Pinned    bool
	Limit     int
	ShelfCode string
	Checksum  string
	PackSize  int
	Status    AdaptiveBuyBoxCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveBuyBoxCheckpoint) IsTerminal() bool {
	switch a.Status {
	case AdaptiveBuyBoxCheckpointStatusStopped:
		return true
	}
	return false
}

func (a *AdaptiveBuyBoxCheckpoint) CanMoveTo(next AdaptiveBuyBoxCheckpointStatus) bool {
	switch a.Status {
	case AdaptiveBuyBoxCheckpointStatusIdle:
		switch next {
		case AdaptiveBuyBoxCheckpointStatusReady, AdaptiveBuyBoxCheckpointStatusDraining:
			return true
		}
		return false
	case AdaptiveBuyBoxCheckpointStatusWarming:
		switch next {
		case AdaptiveBuyBoxCheckpointStatusDraining, AdaptiveBuyBoxCheckpointStatusStopped:
			return true
		}
		return false
	case AdaptiveBuyBoxCheckpointStatusReady:
		switch next {
		case AdaptiveBuyBoxCheckpointStatusDraining:
			return true
		}
		return false
	case AdaptiveBuyBoxCheckpointStatusDraining:
		return next == AdaptiveBuyBoxCheckpointStatusStopped
	}
	return false
}

func (a *AdaptiveBuyBoxCheckpoint) MoveTo(next AdaptiveBuyBoxCheckpointStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive buy box checkpoint %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveBuyBoxCheckpoint) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "adaptive buy box checkpoint", a.Code)
}

func (a *AdaptiveBuyBoxCheckpoint) WeightedValue() float64 {
	return math.Round((float64(a.Limit)+float64(a.PackSize))*100) / 100
}

func (a *AdaptiveBuyBoxCheckpoint) Copy() *AdaptiveBuyBoxCheckpoint {
	return &AdaptiveBuyBoxCheckpoint{
		Code:      a.Code,
		Label:     a.Label,
		Pinned:    a.Pinned,
		Limit:     a.Limit,
		ShelfCode: a.ShelfCode,
		Checksum:  a.Checksum,
		PackSize:  a.PackSize,
		Status:    a.Status,
	}
}

func (a *AdaptiveBuyBoxCheckpoint) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAdaptiveBuyBoxCheckpoint starts a adaptive buy box checkpoint in status idle.
func NewAdaptiveBuyBoxCheckpoint(code string, label string) *AdaptiveBuyBoxCheckpoint {
	return &AdaptiveBuyBoxCheckpoint{
		Code:      code,
		Label:     label,
		Pinned:    false,
		Limit:     0,
		ShelfCode: "",
		Checksum:  "",
		PackSize:  0,
		Status:    AdaptiveBuyBoxCheckpointStatusIdle,
	}
}

// AdaptiveBuyBoxCheckpointStore keeps adaptive buy box checkpoints by code.
type AdaptiveBuyBoxCheckpointStore interface {
	Find(code string) (*AdaptiveBuyBoxCheckpoint, bool)
	Save(item *AdaptiveBuyBoxCheckpoint)
	Remove(code string) bool
	List() []*AdaptiveBuyBoxCheckpoint
}

// MemoryAdaptiveBuyBoxCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveBuyBoxCheckpointStore struct {
	Items map[string]*AdaptiveBuyBoxCheckpoint
	Order []string
}

var _ AdaptiveBuyBoxCheckpointStore = (*MemoryAdaptiveBuyBoxCheckpointStore)(nil)

func (m *MemoryAdaptiveBuyBoxCheckpointStore) Find(code string) (*AdaptiveBuyBoxCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveBuyBoxCheckpointStore) Save(item *AdaptiveBuyBoxCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveBuyBoxCheckpointStore) Remove(code string) bool {
	if _, ok := m.Items[code]; !ok {
		return false
	}
	delete(m.Items, code)
	kept := []string{}
	for _, existing := range m.Order {
		if existing != code {
			kept = append(kept, existing)
		}
	}
	m.Order = kept
	return true
}

func (m *MemoryAdaptiveBuyBoxCheckpointStore) List() []*AdaptiveBuyBoxCheckpoint {
	out := []*AdaptiveBuyBoxCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveBuyBoxCheckpointStore() AdaptiveBuyBoxCheckpointStore {
	return &MemoryAdaptiveBuyBoxCheckpointStore{
		Items: map[string]*AdaptiveBuyBoxCheckpoint{},
		Order: []string{},
	}
}

// CachedAdaptiveBuyBoxCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveBuyBoxCheckpointStore struct {
	Inner  AdaptiveBuyBoxCheckpointStore
	Cache  *cache.TTLCache[*AdaptiveBuyBoxCheckpoint]
	Hits   int
	Misses int
}

var _ AdaptiveBuyBoxCheckpointStore = (*CachedAdaptiveBuyBoxCheckpointStore)(nil)

func (c *CachedAdaptiveBuyBoxCheckpointStore) Find(code string) (*AdaptiveBuyBoxCheckpoint, bool) {
	hit, ok := c.Cache.Get(code)
	if !ok {
		c.Misses += 1
		found, ok := c.Inner.Find(code)
		if !ok {
			return nil, false
		}
		c.Cache.Put(code, found)
		return found, true
	}
	c.Hits += 1
	return hit, true
}

func (c *CachedAdaptiveBuyBoxCheckpointStore) Save(item *AdaptiveBuyBoxCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveBuyBoxCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveBuyBoxCheckpointStore) List() []*AdaptiveBuyBoxCheckpoint {
	return c.Inner.List()
}

func NewCachedAdaptiveBuyBoxCheckpointStore(inner AdaptiveBuyBoxCheckpointStore, ttl int, clockValue clock.Clock) AdaptiveBuyBoxCheckpointStore {
	return &CachedAdaptiveBuyBoxCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveBuyBoxCheckpoint](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveBuyBoxCheckpointQuery selects adaptive buy box checkpoints. Empty fields match all.
type AdaptiveBuyBoxCheckpointQuery struct {
	Label    string
	MinLimit int
	Statuses []string
	Limit    int
}

func (a *AdaptiveBuyBoxCheckpointQuery) Matches(item *AdaptiveBuyBoxCheckpoint) bool {
	if a.Label != "" && text.Normalize(item.Label) != text.Normalize(a.Label) {
		return false
	}
	if item.Limit < a.MinLimit {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveBuyBoxCheckpointQuery) Apply(items []*AdaptiveBuyBoxCheckpoint) []*AdaptiveBuyBoxCheckpoint {
	matched := collections.Filter(items, func(candidate *AdaptiveBuyBoxCheckpoint) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveBuyBoxCheckpoints(store AdaptiveBuyBoxCheckpointStore, query *AdaptiveBuyBoxCheckpointQuery) []*AdaptiveBuyBoxCheckpoint {
	return query.Apply(store.List())
}

// AdaptiveBuyBoxCheckpointView how screens and exports show a adaptive buy box checkpoint.
type AdaptiveBuyBoxCheckpointView struct {
	Code        string
	LabelText   string
	PinnedText  string
	Limit       string
	ShelfCode   string
	Checksum    string
	PackSize    string
	StatusLabel string
}

func ToAdaptiveBuyBoxCheckpointView(item *AdaptiveBuyBoxCheckpoint) *AdaptiveBuyBoxCheckpointView {
	return &AdaptiveBuyBoxCheckpointView{
		Code:        text.Truncate(item.Code, 40),
		LabelText:   item.Label,
		PinnedText:  fmt.Sprintf("%v", item.Pinned),
		Limit:       strconv.Itoa(item.Limit),
		ShelfCode:   item.ShelfCode,
		Checksum:    item.Checksum,
		PackSize:    strconv.Itoa(item.PackSize),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptiveBuyBoxCheckpointViews(items []*AdaptiveBuyBoxCheckpoint) []*AdaptiveBuyBoxCheckpointView {
	views := []*AdaptiveBuyBoxCheckpointView{}
	for _, item := range items {
		views = append(views, ToAdaptiveBuyBoxCheckpointView(item))
	}
	return views
}

func SumAdaptiveBuyBoxCheckpointView(view *AdaptiveBuyBoxCheckpointView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return float64(parsedLimit) + float64(parsedPackSize), nil
}

func AdaptiveBuyBoxCheckpointWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 3.0
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeAdaptiveBuyBoxCheckpointCode puts a adaptive buy box checkpoint code in its canonical ABBC- form.
func NormalizeAdaptiveBuyBoxCheckpointCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "ABBC-") {
		return clean
	}
	return fmt.Sprintf("ABBC-%v", strings.ReplaceAll(clean, " ", "-"))
}
