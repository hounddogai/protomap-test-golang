package holdplan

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

// ManualPayoutHoldAssignmentStatus where a manual payout hold assignment is in its life cycle.
type ManualPayoutHoldAssignmentStatus string

const (
	ManualPayoutHoldAssignmentStatusOpen     ManualPayoutHoldAssignmentStatus = "open"
	ManualPayoutHoldAssignmentStatusInReview ManualPayoutHoldAssignmentStatus = "in_review"
	ManualPayoutHoldAssignmentStatusResolved ManualPayoutHoldAssignmentStatus = "resolved"
	ManualPayoutHoldAssignmentStatusReopened ManualPayoutHoldAssignmentStatus = "reopened"
	ManualPayoutHoldAssignmentStatusArchived ManualPayoutHoldAssignmentStatus = "archived"
)

// ManualPayoutHoldAssignment is a manual payout hold assignment as the payout hold team keeps it.
type ManualPayoutHoldAssignment struct {
	Code         string
	Title        string
	Attempts     int
	Timezone     string
	LeadTimeDays int
	Phone        string
	Approved     bool
	Country      string
	Unit         string
	Status       ManualPayoutHoldAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualPayoutHoldAssignment) IsTerminal() bool {
	switch m.Status {
	case ManualPayoutHoldAssignmentStatusArchived:
		return true
	}
	return false
}

func (m *ManualPayoutHoldAssignment) CanMoveTo(next ManualPayoutHoldAssignmentStatus) bool {
	switch m.Status {
	case ManualPayoutHoldAssignmentStatusOpen:
		switch next {
		case ManualPayoutHoldAssignmentStatusReopened:
			return true
		}
		return false
	case ManualPayoutHoldAssignmentStatusInReview:
		return next == ManualPayoutHoldAssignmentStatusReopened
	case ManualPayoutHoldAssignmentStatusResolved:
		switch next {
		case ManualPayoutHoldAssignmentStatusReopened, ManualPayoutHoldAssignmentStatusArchived:
			return true
		}
		return false
	case ManualPayoutHoldAssignmentStatusReopened:
		switch next {
		case ManualPayoutHoldAssignmentStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (m *ManualPayoutHoldAssignment) MoveTo(next ManualPayoutHoldAssignmentStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual payout hold assignment %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *ManualPayoutHoldAssignment) Label() string {
	return fmt.Sprintf("%v [%v]", m.Code, m.Title)
}

func (m *ManualPayoutHoldAssignment) NetVolume() float64 {
	return math.Round(float64(m.LeadTimeDays)*float64(m.Attempts)*100) / 100
}

func (m *ManualPayoutHoldAssignment) Copy() *ManualPayoutHoldAssignment {
	return &ManualPayoutHoldAssignment{
		Code:         m.Code,
		Title:        m.Title,
		Attempts:     m.Attempts,
		Timezone:     m.Timezone,
		LeadTimeDays: m.LeadTimeDays,
		Phone:        m.Phone,
		Approved:     m.Approved,
		Country:      m.Country,
		Unit:         m.Unit,
		Status:       m.Status,
	}
}

func (m *ManualPayoutHoldAssignment) GroupKey() string {
	return text.Normalize(m.Country)
}

// NewManualPayoutHoldAssignment starts a manual payout hold assignment in status open.
func NewManualPayoutHoldAssignment(code string, title string) *ManualPayoutHoldAssignment {
	return &ManualPayoutHoldAssignment{
		Code:         code,
		Title:        title,
		Attempts:     0,
		Timezone:     "",
		LeadTimeDays: 0,
		Phone:        "",
		Approved:     false,
		Country:      "",
		Unit:         "",
		Status:       ManualPayoutHoldAssignmentStatusOpen,
	}
}

// ManualPayoutHoldAssignmentStore keeps manual payout hold assignments by code.
type ManualPayoutHoldAssignmentStore interface {
	Find(code string) (*ManualPayoutHoldAssignment, bool)
	Save(item *ManualPayoutHoldAssignment)
	Remove(code string) bool
	List() []*ManualPayoutHoldAssignment
}

// MemoryManualPayoutHoldAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryManualPayoutHoldAssignmentStore struct {
	Items map[string]*ManualPayoutHoldAssignment
	Order []string
}

var _ ManualPayoutHoldAssignmentStore = (*MemoryManualPayoutHoldAssignmentStore)(nil)

func (m *MemoryManualPayoutHoldAssignmentStore) Find(code string) (*ManualPayoutHoldAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualPayoutHoldAssignmentStore) Save(item *ManualPayoutHoldAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualPayoutHoldAssignmentStore) Remove(code string) bool {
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

func (m *MemoryManualPayoutHoldAssignmentStore) List() []*ManualPayoutHoldAssignment {
	out := []*ManualPayoutHoldAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualPayoutHoldAssignmentStore() ManualPayoutHoldAssignmentStore {
	return &MemoryManualPayoutHoldAssignmentStore{
		Items: map[string]*ManualPayoutHoldAssignment{},
		Order: []string{},
	}
}

// CachedManualPayoutHoldAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedManualPayoutHoldAssignmentStore struct {
	Inner  ManualPayoutHoldAssignmentStore
	Cache  *cache.TTLCache[*ManualPayoutHoldAssignment]
	Hits   int
	Misses int
}

var _ ManualPayoutHoldAssignmentStore = (*CachedManualPayoutHoldAssignmentStore)(nil)

func (c *CachedManualPayoutHoldAssignmentStore) Find(code string) (*ManualPayoutHoldAssignment, bool) {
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

func (c *CachedManualPayoutHoldAssignmentStore) Save(item *ManualPayoutHoldAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualPayoutHoldAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualPayoutHoldAssignmentStore) List() []*ManualPayoutHoldAssignment {
	return c.Inner.List()
}

func NewCachedManualPayoutHoldAssignmentStore(inner ManualPayoutHoldAssignmentStore, ttl int, clockValue clock.Clock) ManualPayoutHoldAssignmentStore {
	return &CachedManualPayoutHoldAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualPayoutHoldAssignment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualPayoutHoldAssignmentQuery selects manual payout hold assignments. Empty fields match all.
type ManualPayoutHoldAssignmentQuery struct {
	Country         string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (m *ManualPayoutHoldAssignmentQuery) Matches(item *ManualPayoutHoldAssignment) bool {
	if m.Country != "" && text.Normalize(item.Country) != text.Normalize(m.Country) {
		return false
	}
	if item.LeadTimeDays < m.MinLeadTimeDays {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualPayoutHoldAssignmentQuery) Apply(items []*ManualPayoutHoldAssignment) []*ManualPayoutHoldAssignment {
	matched := collections.Filter(items, func(candidate *ManualPayoutHoldAssignment) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualPayoutHoldAssignments(store ManualPayoutHoldAssignmentStore, query *ManualPayoutHoldAssignmentQuery) []*ManualPayoutHoldAssignment {
	return query.Apply(store.List())
}

// ManualPayoutHoldAssignmentView how screens and exports show a manual payout hold assignment.
type ManualPayoutHoldAssignmentView struct {
	Code         string
	Title        string
	Attempts     string
	TimezoneText string
	LeadTimeDays string
	Phone        string
	Approved     string
	Country      string
	Unit         string
	StatusLabel  string
}

func ToManualPayoutHoldAssignmentView(item *ManualPayoutHoldAssignment) *ManualPayoutHoldAssignmentView {
	return &ManualPayoutHoldAssignmentView{
		Code:         item.Code,
		Title:        item.Title,
		Attempts:     strconv.Itoa(item.Attempts),
		TimezoneText: item.Timezone,
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		Phone:        item.Phone,
		Approved:     fmt.Sprintf("%v", item.Approved),
		Country:      item.Country,
		Unit:         text.Truncate(item.Unit, 80),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToManualPayoutHoldAssignmentViews(items []*ManualPayoutHoldAssignment) []*ManualPayoutHoldAssignmentView {
	views := []*ManualPayoutHoldAssignmentView{}
	for _, item := range items {
		views = append(views, ToManualPayoutHoldAssignmentView(item))
	}
	return views
}

func SumManualPayoutHoldAssignmentView(view *ManualPayoutHoldAssignmentView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedAttempts) + float64(parsedLeadTimeDays), nil
}

// ManualPayoutHoldAssignmentReport totals of manual payout hold assignments by country.
type ManualPayoutHoldAssignmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *ManualPayoutHoldAssignmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *ManualPayoutHoldAssignmentReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(m.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildManualPayoutHoldAssignmentReport(title string, items []*ManualPayoutHoldAssignment, clockValue clock.Clock) *ManualPayoutHoldAssignmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetVolume()
		counts[key] += 1
	}
	return &ManualPayoutHoldAssignmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyManualPayoutHoldAssignment names the band a manual payout hold assignment score falls in.
func ClassifyManualPayoutHoldAssignment(score float64) string {
	if score < 16.8 {
		return "elevated"
	}
	if score < 89.8 {
		return "low"
	}
	return "minimal"
}

// NormalizeManualPayoutHoldAssignmentCode puts a manual payout hold assignment code in its canonical MPHA-
// form.
func NormalizeManualPayoutHoldAssignmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "MPHA-") {
		return clean
	}
	return fmt.Sprintf("MPHA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeManualPayoutHoldAssignment runs the default retry policy against a probe that succeeds late.
func ProbeManualPayoutHoldAssignment() int {
	policy := retry.DefaultPolicy("manual-payout-hold-assignment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
