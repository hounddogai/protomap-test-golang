package agreement

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryHandoverAgreementStatus where a primary handover agreement is in its life cycle.
type PrimaryHandoverAgreementStatus string

const (
	PrimaryHandoverAgreementStatusNew     PrimaryHandoverAgreementStatus = "new"
	PrimaryHandoverAgreementStatusQueued  PrimaryHandoverAgreementStatus = "queued"
	PrimaryHandoverAgreementStatusRunning PrimaryHandoverAgreementStatus = "running"
	PrimaryHandoverAgreementStatusDone    PrimaryHandoverAgreementStatus = "done"
	PrimaryHandoverAgreementStatusFailed  PrimaryHandoverAgreementStatus = "failed"
)

// PrimaryHandoverAgreement is a primary handover agreement. Its code is unique within a tenant.
type PrimaryHandoverAgreement struct {
	Code      string
	Label     string
	Capacity  int
	PromoCode string
	Priority  int
	StartsAt  int
	Brand     string
	Amount    float64
	Retries   int
	Threshold float64
	Locale    string
	Status    PrimaryHandoverAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryHandoverAgreement) IsTerminal() bool {
	switch p.Status {
	case PrimaryHandoverAgreementStatusFailed:
		return true
	}
	return false
}

func (p *PrimaryHandoverAgreement) CanMoveTo(next PrimaryHandoverAgreementStatus) bool {
	switch p.Status {
	case PrimaryHandoverAgreementStatusNew:
		return next == PrimaryHandoverAgreementStatusFailed
	case PrimaryHandoverAgreementStatusQueued:
		switch next {
		case PrimaryHandoverAgreementStatusRunning, PrimaryHandoverAgreementStatusDone:
			return true
		}
		return false
	case PrimaryHandoverAgreementStatusRunning:
		return next == PrimaryHandoverAgreementStatusFailed
	case PrimaryHandoverAgreementStatusDone:
		return next == PrimaryHandoverAgreementStatusFailed
	}
	return false
}

func (p *PrimaryHandoverAgreement) MoveTo(next PrimaryHandoverAgreementStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary handover agreement %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.StartsAt = int(time.Now().Unix())
	return nil
}

func (p *PrimaryHandoverAgreement) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "primary handover agreement", p.Code)
}

func (p *PrimaryHandoverAgreement) AdjustedValue() float64 {
	return math.Round((p.Threshold-float64(p.StartsAt))*100) / 100
}

func (p *PrimaryHandoverAgreement) Copy() *PrimaryHandoverAgreement {
	return &PrimaryHandoverAgreement{
		Code:      p.Code,
		Label:     p.Label,
		Capacity:  p.Capacity,
		PromoCode: p.PromoCode,
		Priority:  p.Priority,
		StartsAt:  p.StartsAt,
		Brand:     p.Brand,
		Amount:    p.Amount,
		Retries:   p.Retries,
		Threshold: p.Threshold,
		Locale:    p.Locale,
		Status:    p.Status,
	}
}

func (p *PrimaryHandoverAgreement) GroupKey() string {
	return text.Normalize(p.Locale)
}

// NewPrimaryHandoverAgreement starts a primary handover agreement in status new.
func NewPrimaryHandoverAgreement(code string, label string) *PrimaryHandoverAgreement {
	return &PrimaryHandoverAgreement{
		Code:      code,
		Label:     label,
		Capacity:  0,
		PromoCode: "",
		Priority:  0,
		StartsAt:  0,
		Brand:     "",
		Amount:    0.0,
		Retries:   0,
		Threshold: 0.0,
		Locale:    "",
		Status:    PrimaryHandoverAgreementStatusNew,
	}
}

// PrimaryHandoverAgreementStore keeps primary handover agreements by code.
type PrimaryHandoverAgreementStore interface {
	Find(code string) (*PrimaryHandoverAgreement, bool)
	Save(item *PrimaryHandoverAgreement)
	Remove(code string) bool
	List() []*PrimaryHandoverAgreement
}

// MemoryPrimaryHandoverAgreementStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryHandoverAgreementStore struct {
	Items map[string]*PrimaryHandoverAgreement
	Order []string
}

var _ PrimaryHandoverAgreementStore = (*MemoryPrimaryHandoverAgreementStore)(nil)

func (m *MemoryPrimaryHandoverAgreementStore) Find(code string) (*PrimaryHandoverAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryHandoverAgreementStore) Save(item *PrimaryHandoverAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryHandoverAgreementStore) Remove(code string) bool {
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

func (m *MemoryPrimaryHandoverAgreementStore) List() []*PrimaryHandoverAgreement {
	out := []*PrimaryHandoverAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryHandoverAgreementStore() PrimaryHandoverAgreementStore {
	return &MemoryPrimaryHandoverAgreementStore{
		Items: map[string]*PrimaryHandoverAgreement{},
		Order: []string{},
	}
}

// CachedPrimaryHandoverAgreementStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryHandoverAgreementStore struct {
	Inner  PrimaryHandoverAgreementStore
	Cache  *cache.TTLCache[*PrimaryHandoverAgreement]
	Hits   int
	Misses int
}

var _ PrimaryHandoverAgreementStore = (*CachedPrimaryHandoverAgreementStore)(nil)

func (c *CachedPrimaryHandoverAgreementStore) Find(code string) (*PrimaryHandoverAgreement, bool) {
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

func (c *CachedPrimaryHandoverAgreementStore) Save(item *PrimaryHandoverAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryHandoverAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryHandoverAgreementStore) List() []*PrimaryHandoverAgreement {
	return c.Inner.List()
}

func NewCachedPrimaryHandoverAgreementStore(inner PrimaryHandoverAgreementStore, ttl int, clockValue clock.Clock) PrimaryHandoverAgreementStore {
	return &CachedPrimaryHandoverAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryHandoverAgreement](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryHandoverAgreementQuery selects primary handover agreements. Empty fields match all.
type PrimaryHandoverAgreementQuery struct {
	Locale     string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (p *PrimaryHandoverAgreementQuery) Matches(item *PrimaryHandoverAgreement) bool {
	if p.Locale != "" && text.Normalize(item.Locale) != text.Normalize(p.Locale) {
		return false
	}
	if item.Retries < p.MinRetries {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryHandoverAgreementQuery) Apply(items []*PrimaryHandoverAgreement) []*PrimaryHandoverAgreement {
	matched := collections.Filter(items, func(candidate *PrimaryHandoverAgreement) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryHandoverAgreements(store PrimaryHandoverAgreementStore, query *PrimaryHandoverAgreementQuery) []*PrimaryHandoverAgreement {
	return query.Apply(store.List())
}

// PrimaryHandoverAgreementView how screens and exports show a primary handover agreement.
type PrimaryHandoverAgreementView struct {
	Code        string
	LabelText   string
	Capacity    string
	PromoCode   string
	Priority    string
	StartsAt    string
	BrandText   string
	AmountText  string
	Retries     string
	Threshold   string
	LocaleText  string
	StatusLabel string
}

func ToPrimaryHandoverAgreementView(item *PrimaryHandoverAgreement) *PrimaryHandoverAgreementView {
	return &PrimaryHandoverAgreementView{
		Code:        item.Code,
		LabelText:   item.Label,
		Capacity:    strconv.Itoa(item.Capacity),
		PromoCode:   text.Truncate(item.PromoCode, 40),
		Priority:    strconv.Itoa(item.Priority),
		StartsAt:    strconv.Itoa(item.StartsAt),
		BrandText:   text.Truncate(item.Brand, 40),
		AmountText:  strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Retries:     strconv.Itoa(item.Retries),
		Threshold:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		LocaleText:  text.Truncate(item.Locale, 80),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPrimaryHandoverAgreementViews(items []*PrimaryHandoverAgreement) []*PrimaryHandoverAgreementView {
	views := []*PrimaryHandoverAgreementView{}
	for _, item := range items {
		views = append(views, ToPrimaryHandoverAgreementView(item))
	}
	return views
}

func SumPrimaryHandoverAgreementView(view *PrimaryHandoverAgreementView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return float64(parsedCapacity) + float64(parsedPriority) + float64(parsedStartsAt), nil
}

// PrimaryHandoverAgreementReport totals of primary handover agreements by locale.
type PrimaryHandoverAgreementReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PrimaryHandoverAgreementReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PrimaryHandoverAgreementReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPrimaryHandoverAgreementReport(title string, items []*PrimaryHandoverAgreement, clockValue clock.Clock) *PrimaryHandoverAgreementReport {
	groups := collections.GroupBy(items, func(entry *PrimaryHandoverAgreement) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PrimaryHandoverAgreement) float64 { return entry.AdjustedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &PrimaryHandoverAgreementReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbePrimaryHandoverAgreement runs the default retry policy against a probe that succeeds late.
func ProbePrimaryHandoverAgreement() int {
	policy := retry.DefaultPolicy("primary-handover-agreement")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergePrimaryHandoverAgreementLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
