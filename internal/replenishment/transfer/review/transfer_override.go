package review

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TransferOverrideStatus where a transfer override is in its life cycle.
type TransferOverrideStatus string

const (
	TransferOverrideStatusPlanned    TransferOverrideStatus = "planned"
	TransferOverrideStatusScheduled  TransferOverrideStatus = "scheduled"
	TransferOverrideStatusInProgress TransferOverrideStatus = "in_progress"
	TransferOverrideStatusCompleted  TransferOverrideStatus = "completed"
	TransferOverrideStatusCancelled  TransferOverrideStatus = "cancelled"
)

// TransferOverride is one transfer override, with what the planners need to act on it.
type TransferOverride struct {
	Code     string
	Label    string
	Budget   float64
	Weight   float64
	Archived bool
	Status   TransferOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (to *TransferOverride) IsTerminal() bool {
	switch to.Status {
	case TransferOverrideStatusCancelled:
		return true
	}
	return false
}

func (to *TransferOverride) CanMoveTo(next TransferOverrideStatus) bool {
	switch to.Status {
	case TransferOverrideStatusPlanned:
		return next == TransferOverrideStatusInProgress
	case TransferOverrideStatusScheduled:
		switch next {
		case TransferOverrideStatusInProgress:
			return true
		}
		return false
	case TransferOverrideStatusInProgress:
		switch next {
		case TransferOverrideStatusCancelled:
			return true
		}
		return false
	case TransferOverrideStatusCompleted:
		return next == TransferOverrideStatusCancelled
	}
	return false
}

func (to *TransferOverride) MoveTo(next TransferOverrideStatus) error {
	if !to.CanMoveTo(next) {
		return fmt.Errorf("transfer override %v cannot move from %v to %v", to.Code, to.Status, next)
	}
	to.Status = next
	return nil
}

func (to *TransferOverride) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", to.Code, to.Label)
}

func (to *TransferOverride) NetLoad() float64 {
	return math.Round(to.Budget*to.Weight*100) / 100
}

func (to *TransferOverride) Copy() *TransferOverride {
	return &TransferOverride{
		Code:     to.Code,
		Label:    to.Label,
		Budget:   to.Budget,
		Weight:   to.Weight,
		Archived: to.Archived,
		Status:   to.Status,
	}
}

func (to *TransferOverride) GroupKey() string {
	return text.Normalize(to.Label)
}

// NewTransferOverride starts a transfer override in status planned.
func NewTransferOverride(code string, label string) *TransferOverride {
	return &TransferOverride{
		Code:     code,
		Label:    label,
		Budget:   0.0,
		Weight:   0.0,
		Archived: false,
		Status:   TransferOverrideStatusPlanned,
	}
}

// TransferOverrideStore keeps transfer overrides by code.
type TransferOverrideStore interface {
	Find(code string) (*TransferOverride, bool)
	Save(item *TransferOverride)
	Remove(code string) bool
	List() []*TransferOverride
}

// MemoryTransferOverrideStore keeps records in memory, in the order they were first saved.
type MemoryTransferOverrideStore struct {
	Items map[string]*TransferOverride
	Order []string
}

var _ TransferOverrideStore = (*MemoryTransferOverrideStore)(nil)

func (m *MemoryTransferOverrideStore) Find(code string) (*TransferOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTransferOverrideStore) Save(item *TransferOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTransferOverrideStore) Remove(code string) bool {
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

func (m *MemoryTransferOverrideStore) List() []*TransferOverride {
	out := []*TransferOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTransferOverrideStore() TransferOverrideStore {
	return &MemoryTransferOverrideStore{Items: map[string]*TransferOverride{}, Order: []string{}}
}

// CachedTransferOverrideStore serves reads from a short-lived cache in front of another store.
type CachedTransferOverrideStore struct {
	Inner  TransferOverrideStore
	Cache  *cache.TTLCache[*TransferOverride]
	Hits   int
	Misses int
}

var _ TransferOverrideStore = (*CachedTransferOverrideStore)(nil)

func (c *CachedTransferOverrideStore) Find(code string) (*TransferOverride, bool) {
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

func (c *CachedTransferOverrideStore) Save(item *TransferOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTransferOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTransferOverrideStore) List() []*TransferOverride {
	return c.Inner.List()
}

func NewCachedTransferOverrideStore(inner TransferOverrideStore, ttl int, clockValue clock.Clock) TransferOverrideStore {
	return &CachedTransferOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TransferOverride](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TransferOverrideQuery selects transfer overrides. Empty fields match all.
type TransferOverrideQuery struct {
	Label     string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (toq *TransferOverrideQuery) Matches(item *TransferOverride) bool {
	if toq.Label != "" && text.Normalize(item.Label) != text.Normalize(toq.Label) {
		return false
	}
	if item.Weight < toq.MinWeight {
		return false
	}
	if len(toq.Statuses) > 0 && !slices.Contains(toq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (toq *TransferOverrideQuery) Apply(items []*TransferOverride) []*TransferOverride {
	matched := collections.Filter(items, func(candidate *TransferOverride) bool { return toq.Matches(candidate) })
	if toq.Limit > 0 && len(matched) > toq.Limit {
		return collections.Take(matched, toq.Limit)
	}
	return matched
}

func FindTransferOverrides(store TransferOverrideStore, query *TransferOverrideQuery) []*TransferOverride {
	return query.Apply(store.List())
}

// TransferOverrideView how screens and exports show a transfer override.
type TransferOverrideView struct {
	Code        string
	Label       string
	Budget      string
	Weight      string
	Archived    string
	StatusLabel string
}

func ToTransferOverrideView(item *TransferOverride) *TransferOverrideView {
	return &TransferOverrideView{
		Code:        text.Truncate(item.Code, 80),
		Label:       item.Label,
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Weight:      strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Archived:    fmt.Sprintf("%v", item.Archived),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToTransferOverrideViews(items []*TransferOverride) []*TransferOverrideView {
	views := []*TransferOverrideView{}
	for _, item := range items {
		views = append(views, ToTransferOverrideView(item))
	}
	return views
}

func SumTransferOverrideView(view *TransferOverrideView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return parsedBudget + parsedWeight, nil
}

// TransferOverrideReport totals of transfer overrides by label.
type TransferOverrideReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tor *TransferOverrideReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tor.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tor.Totals[key] })
	return collections.Take(ranked, count)
}

func (tor *TransferOverrideReport) Render() string {
	tableValue := table.NewTable(tor.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tor.Totals)) {
		total := tor.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tor.Totals)) {
		total := tor.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tor.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTransferOverrideReport(title string, items []*TransferOverride, clockValue clock.Clock) *TransferOverrideReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetLoad()
		counts[key] += 1
	}
	return &TransferOverrideReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeTransferOverride runs the default retry policy against a probe that succeeds late.
func ProbeTransferOverride() int {
	policy := retry.DefaultPolicy("transfer-override")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeTransferOverrideCode puts a transfer override code in its canonical TO- form.
func NormalizeTransferOverrideCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TO-") {
		return clean
	}
	return fmt.Sprintf("TO-%v", strings.ReplaceAll(clean, " ", "-"))
}

func TransferOverrideBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
