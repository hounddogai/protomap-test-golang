// Package proposal holds the uplift proposal records of insights's uplift work, and the rules, stores, and
// calculations around them.
package proposal

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// UpliftProposalStatus where a uplift proposal is in its life cycle.
type UpliftProposalStatus string

const (
	UpliftProposalStatusProposed  UpliftProposalStatus = "proposed"
	UpliftProposalStatusApproved  UpliftProposalStatus = "approved"
	UpliftProposalStatusRejected  UpliftProposalStatus = "rejected"
	UpliftProposalStatusWithdrawn UpliftProposalStatus = "withdrawn"
)

// UpliftProposal is one uplift proposal, with what the planners need to act on it.
type UpliftProposal struct {
	Code     string
	Label    string
	Rate     float64
	Region   string
	Priority int
	Status   UpliftProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (u *UpliftProposal) IsTerminal() bool {
	switch u.Status {
	case UpliftProposalStatusWithdrawn:
		return true
	}
	return false
}

func (u *UpliftProposal) CanMoveTo(next UpliftProposalStatus) bool {
	switch u.Status {
	case UpliftProposalStatusProposed:
		switch next {
		case UpliftProposalStatusApproved:
			return true
		}
		return false
	case UpliftProposalStatusApproved:
		switch next {
		case UpliftProposalStatusRejected:
			return true
		}
		return false
	case UpliftProposalStatusRejected:
		return next == UpliftProposalStatusWithdrawn
	}
	return false
}

func (u *UpliftProposal) MoveTo(next UpliftProposalStatus) error {
	if !u.CanMoveTo(next) {
		return fmt.Errorf("uplift proposal %v cannot move from %v to %v", u.Code, u.Status, next)
	}
	u.Status = next
	return nil
}

func (u *UpliftProposal) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", u.Code, u.Label)
}

func (u *UpliftProposal) ProjectedExposure() float64 {
	return math.Round((u.Rate+float64(u.Priority))*100) / 100
}

func (u *UpliftProposal) Copy() *UpliftProposal {
	return &UpliftProposal{
		Code:     u.Code,
		Label:    u.Label,
		Rate:     u.Rate,
		Region:   u.Region,
		Priority: u.Priority,
		Status:   u.Status,
	}
}

func (u *UpliftProposal) GroupKey() string {
	return text.Normalize(u.Region)
}

// NewUpliftProposal starts a uplift proposal in status proposed.
func NewUpliftProposal(code string, label string) *UpliftProposal {
	return &UpliftProposal{
		Code:     code,
		Label:    label,
		Rate:     0.0,
		Region:   "",
		Priority: 0,
		Status:   UpliftProposalStatusProposed,
	}
}

// UpliftProposalStore keeps uplift proposals by code.
type UpliftProposalStore interface {
	Find(code string) (*UpliftProposal, bool)
	Save(item *UpliftProposal)
	Remove(code string) bool
	List() []*UpliftProposal
}

// MemoryUpliftProposalStore keeps records in memory, in the order they were first saved.
type MemoryUpliftProposalStore struct {
	Items map[string]*UpliftProposal
	Order []string
}

var _ UpliftProposalStore = (*MemoryUpliftProposalStore)(nil)

func (m *MemoryUpliftProposalStore) Find(code string) (*UpliftProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryUpliftProposalStore) Save(item *UpliftProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryUpliftProposalStore) Remove(code string) bool {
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

func (m *MemoryUpliftProposalStore) List() []*UpliftProposal {
	out := []*UpliftProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryUpliftProposalStore() UpliftProposalStore {
	return &MemoryUpliftProposalStore{Items: map[string]*UpliftProposal{}, Order: []string{}}
}

// CachedUpliftProposalStore serves reads from a short-lived cache in front of another store.
type CachedUpliftProposalStore struct {
	Inner  UpliftProposalStore
	Cache  *cache.TTLCache[*UpliftProposal]
	Hits   int
	Misses int
}

var _ UpliftProposalStore = (*CachedUpliftProposalStore)(nil)

func (c *CachedUpliftProposalStore) Find(code string) (*UpliftProposal, bool) {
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

func (c *CachedUpliftProposalStore) Save(item *UpliftProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedUpliftProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedUpliftProposalStore) List() []*UpliftProposal {
	return c.Inner.List()
}

func NewCachedUpliftProposalStore(inner UpliftProposalStore, ttl int, clockValue clock.Clock) UpliftProposalStore {
	return &CachedUpliftProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*UpliftProposal](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// UpliftProposalQuery selects uplift proposals. Empty fields match all.
type UpliftProposalQuery struct {
	Region      string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (u *UpliftProposalQuery) Matches(item *UpliftProposal) bool {
	if u.Region != "" && text.Normalize(item.Region) != text.Normalize(u.Region) {
		return false
	}
	if item.Priority < u.MinPriority {
		return false
	}
	if len(u.Statuses) > 0 && !slices.Contains(u.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (u *UpliftProposalQuery) Apply(items []*UpliftProposal) []*UpliftProposal {
	matched := collections.Filter(items, func(candidate *UpliftProposal) bool { return u.Matches(candidate) })
	if u.Limit > 0 && len(matched) > u.Limit {
		return collections.Take(matched, u.Limit)
	}
	return matched
}

func FindUpliftProposals(store UpliftProposalStore, query *UpliftProposalQuery) []*UpliftProposal {
	return query.Apply(store.List())
}

// UpliftProposalView how screens and exports show a uplift proposal.
type UpliftProposalView struct {
	CodeText     string
	Label        string
	RateText     string
	RegionText   string
	PriorityText string
	StatusLabel  string
}

func ToUpliftProposalView(item *UpliftProposal) *UpliftProposalView {
	return &UpliftProposalView{
		CodeText:     item.Code,
		Label:        item.Label,
		RateText:     strconv.FormatFloat(item.Rate, 'f', 2, 64),
		RegionText:   item.Region,
		PriorityText: strconv.Itoa(item.Priority),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToUpliftProposalViews(items []*UpliftProposal) []*UpliftProposalView {
	views := []*UpliftProposalView{}
	for _, item := range items {
		views = append(views, ToUpliftProposalView(item))
	}
	return views
}

func SumUpliftProposalView(view *UpliftProposalView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return parsedRate + float64(parsedPriority), nil
}

func UpliftProposalSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

// ProbeUpliftProposal runs the default retry policy against a probe that succeeds late.
func ProbeUpliftProposal() int {
	policy := retry.DefaultPolicy("uplift-proposal")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
