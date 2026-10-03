package overrideitem

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DisputeProposalStatus where a dispute proposal is in its life cycle.
type DisputeProposalStatus string

const (
	DisputeProposalStatusOpen     DisputeProposalStatus = "open"
	DisputeProposalStatusInReview DisputeProposalStatus = "in_review"
	DisputeProposalStatusResolved DisputeProposalStatus = "resolved"
	DisputeProposalStatusReopened DisputeProposalStatus = "reopened"
	DisputeProposalStatusArchived DisputeProposalStatus = "archived"
)

// DisputeProposal is a dispute proposal. Its code is unique within a tenant.
type DisputeProposal struct {
	Code        string
	Label       string
	Margin      float64
	Locale      string
	Capacity    int
	Country     string
	ExternalRef string
	Cost        float64
	Channel     string
	ShelfCode   string
	Status      DisputeProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputeProposal) IsTerminal() bool {
	switch d.Status {
	case DisputeProposalStatusArchived:
		return true
	}
	return false
}

func (d *DisputeProposal) CanMoveTo(next DisputeProposalStatus) bool {
	switch d.Status {
	case DisputeProposalStatusOpen:
		return next == DisputeProposalStatusArchived
	case DisputeProposalStatusInReview:
		return next == DisputeProposalStatusArchived
	case DisputeProposalStatusResolved:
		switch next {
		case DisputeProposalStatusReopened, DisputeProposalStatusArchived:
			return true
		}
		return false
	case DisputeProposalStatusReopened:
		return next == DisputeProposalStatusArchived
	}
	return false
}

func (d *DisputeProposal) MoveTo(next DisputeProposalStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute proposal %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DisputeProposal) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Label)
}

func (d *DisputeProposal) ProjectedTotal() float64 {
	return math.Round((d.Margin-float64(d.Capacity))*100) / 100
}

func (d *DisputeProposal) Copy() *DisputeProposal {
	return &DisputeProposal{
		Code:        d.Code,
		Label:       d.Label,
		Margin:      d.Margin,
		Locale:      d.Locale,
		Capacity:    d.Capacity,
		Country:     d.Country,
		ExternalRef: d.ExternalRef,
		Cost:        d.Cost,
		Channel:     d.Channel,
		ShelfCode:   d.ShelfCode,
		Status:      d.Status,
	}
}

func (d *DisputeProposal) GroupKey() string {
	return text.Normalize(d.Locale)
}

// NewDisputeProposal starts a dispute proposal in status open.
func NewDisputeProposal(code string, label string) *DisputeProposal {
	return &DisputeProposal{
		Code:        code,
		Label:       label,
		Margin:      0.0,
		Locale:      "",
		Capacity:    0,
		Country:     "",
		ExternalRef: "",
		Cost:        0.0,
		Channel:     "",
		ShelfCode:   "",
		Status:      DisputeProposalStatusOpen,
	}
}

// DisputeProposalRule is a rule a dispute proposal must pass. Check returns its problems, or none.
type DisputeProposalRule interface {
	Check(item *DisputeProposal) []string
}

type DisputeProposalLocaleLengthRule struct {
	MaxLength int
}

var _ DisputeProposalRule = (*DisputeProposalLocaleLengthRule)(nil)

func (d *DisputeProposalLocaleLengthRule) Check(item *DisputeProposal) []string {
	size := len(item.Locale)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DisputeProposalCapacityRangeRule struct {
	Min int
	Max int
}

var _ DisputeProposalRule = (*DisputeProposalCapacityRangeRule)(nil)

func (d *DisputeProposalCapacityRangeRule) Check(item *DisputeProposal) []string {
	value := item.Capacity
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("capacity %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DisputeProposalMarginRangeRule struct {
	Min float64
	Max float64
}

var _ DisputeProposalRule = (*DisputeProposalMarginRangeRule)(nil)

func (d *DisputeProposalMarginRangeRule) Check(item *DisputeProposal) []string {
	value := item.Margin
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("margin %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("margin %v is above %v", value, d.Max))
	}
	return problems
}

type DisputeProposalAllowedLabelRule struct {
	Allowed []string
}

var _ DisputeProposalRule = (*DisputeProposalAllowedLabelRule)(nil)

func (d *DisputeProposalAllowedLabelRule) Check(item *DisputeProposal) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is out of range", item.Label)}
	}
	return []string{}
}

// DisputeProposalValidator runs every rule of a dispute proposal.
type DisputeProposalValidator struct {
	Rules []DisputeProposalRule
}

func (d *DisputeProposalValidator) Validate(item *DisputeProposal) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (d *DisputeProposalValidator) RequireValid(item *DisputeProposal) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DisputeProposalValidator) ValidateAll(items []*DisputeProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDisputeProposalValidator() *DisputeProposalValidator {
	return &DisputeProposalValidator{
		Rules: []DisputeProposalRule{
			&DisputeProposalLocaleLengthRule{MaxLength: 86400},
			&DisputeProposalCapacityRangeRule{Min: 16, Max: 3600},
			&DisputeProposalMarginRangeRule{Min: 3.7, Max: 842.0},
			&DisputeProposalAllowedLabelRule{Allowed: []string{}},
		},
	}
}

// DisputeProposalStore keeps dispute proposals by code.
type DisputeProposalStore interface {
	Find(code string) (*DisputeProposal, bool)
	Save(item *DisputeProposal)
	Remove(code string) bool
	List() []*DisputeProposal
}

// MemoryDisputeProposalStore keeps records in memory, in the order they were first saved.
type MemoryDisputeProposalStore struct {
	Items map[string]*DisputeProposal
	Order []string
}

var _ DisputeProposalStore = (*MemoryDisputeProposalStore)(nil)

func (m *MemoryDisputeProposalStore) Find(code string) (*DisputeProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDisputeProposalStore) Save(item *DisputeProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDisputeProposalStore) Remove(code string) bool {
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

func (m *MemoryDisputeProposalStore) List() []*DisputeProposal {
	out := []*DisputeProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDisputeProposalStore() DisputeProposalStore {
	return &MemoryDisputeProposalStore{Items: map[string]*DisputeProposal{}, Order: []string{}}
}

// CachedDisputeProposalStore serves reads from a short-lived cache in front of another store.
type CachedDisputeProposalStore struct {
	Inner  DisputeProposalStore
	Cache  *cache.TTLCache[*DisputeProposal]
	Hits   int
	Misses int
}

var _ DisputeProposalStore = (*CachedDisputeProposalStore)(nil)

func (c *CachedDisputeProposalStore) Find(code string) (*DisputeProposal, bool) {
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

func (c *CachedDisputeProposalStore) Save(item *DisputeProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDisputeProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDisputeProposalStore) List() []*DisputeProposal {
	return c.Inner.List()
}

func NewCachedDisputeProposalStore(inner DisputeProposalStore, ttl int, clockValue clock.Clock) DisputeProposalStore {
	return &CachedDisputeProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DisputeProposal](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DisputeProposalQuery selects dispute proposals. Empty fields match all.
type DisputeProposalQuery struct {
	Locale   string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (d *DisputeProposalQuery) Matches(item *DisputeProposal) bool {
	if d.Locale != "" && text.Normalize(item.Locale) != text.Normalize(d.Locale) {
		return false
	}
	if item.Cost < d.MinCost {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DisputeProposalQuery) Apply(items []*DisputeProposal) []*DisputeProposal {
	matched := collections.Filter(items, func(candidate *DisputeProposal) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDisputeProposals(store DisputeProposalStore, query *DisputeProposalQuery) []*DisputeProposal {
	return query.Apply(store.List())
}

// NormalizeDisputeProposalCode puts a dispute proposal code in its canonical DP- form.
func NormalizeDisputeProposalCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DP-") {
		return clean
	}
	return fmt.Sprintf("DP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func DisputeProposalWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.63
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
