package cycle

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

// PendingCompetitorQuoteTierStatus where a pending competitor quote tier is in its life cycle.
type PendingCompetitorQuoteTierStatus string

const (
	PendingCompetitorQuoteTierStatusRequested PendingCompetitorQuoteTierStatus = "requested"
	PendingCompetitorQuoteTierStatusGranted   PendingCompetitorQuoteTierStatus = "granted"
	PendingCompetitorQuoteTierStatusRevoked   PendingCompetitorQuoteTierStatus = "revoked"
	PendingCompetitorQuoteTierStatusExpired   PendingCompetitorQuoteTierStatus = "expired"
)

// PendingCompetitorQuoteTier is one pending competitor quote tier, with what the planners need to act on it.
type PendingCompetitorQuoteTier struct {
	Code       string
	Title      string
	Quantity   int
	UnitPrice  float64
	Attributes map[string]string
	OwnerID    string
	Status     PendingCompetitorQuoteTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingCompetitorQuoteTier) IsTerminal() bool {
	switch p.Status {
	case PendingCompetitorQuoteTierStatusExpired:
		return true
	}
	return false
}

func (p *PendingCompetitorQuoteTier) CanMoveTo(next PendingCompetitorQuoteTierStatus) bool {
	switch p.Status {
	case PendingCompetitorQuoteTierStatusRequested:
		return next == PendingCompetitorQuoteTierStatusGranted || next == PendingCompetitorQuoteTierStatusRevoked
	case PendingCompetitorQuoteTierStatusGranted:
		switch next {
		case PendingCompetitorQuoteTierStatusRevoked:
			return true
		}
		return false
	case PendingCompetitorQuoteTierStatusRevoked:
		switch next {
		case PendingCompetitorQuoteTierStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (p *PendingCompetitorQuoteTier) MoveTo(next PendingCompetitorQuoteTierStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending competitor quote tier %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingCompetitorQuoteTier) Label() string {
	return fmt.Sprintf("%v %v", "pending competitor quote tier", p.Code)
}

func (p *PendingCompetitorQuoteTier) Attribute(key string, fallback string) string {
	found, ok := p.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (p *PendingCompetitorQuoteTier) AdjustedTotal() float64 {
	return math.Round((float64(p.Quantity)-p.UnitPrice)*100) / 100
}

func (p *PendingCompetitorQuoteTier) Copy() *PendingCompetitorQuoteTier {
	return &PendingCompetitorQuoteTier{
		Code:       p.Code,
		Title:      p.Title,
		Quantity:   p.Quantity,
		UnitPrice:  p.UnitPrice,
		Attributes: p.Attributes,
		OwnerID:    p.OwnerID,
		Status:     p.Status,
	}
}

func (p *PendingCompetitorQuoteTier) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPendingCompetitorQuoteTier starts a pending competitor quote tier in status requested.
func NewPendingCompetitorQuoteTier(code string, title string) *PendingCompetitorQuoteTier {
	return &PendingCompetitorQuoteTier{
		Code:       code,
		Title:      title,
		Quantity:   0,
		UnitPrice:  0.0,
		Attributes: map[string]string{},
		OwnerID:    "",
		Status:     PendingCompetitorQuoteTierStatusRequested,
	}
}

// PendingCompetitorQuoteTierRule is a rule a pending competitor quote tier must pass. Check returns its
// problems, or none.
type PendingCompetitorQuoteTierRule interface {
	Check(item *PendingCompetitorQuoteTier) []string
}

type PendingCompetitorQuoteTierTitleLengthRule struct {
	MaxLength int
}

var _ PendingCompetitorQuoteTierRule = (*PendingCompetitorQuoteTierTitleLengthRule)(nil)

func (p *PendingCompetitorQuoteTierTitleLengthRule) Check(item *PendingCompetitorQuoteTier) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingCompetitorQuoteTierRequiredOwnerIDRule struct {
	Message string
}

var _ PendingCompetitorQuoteTierRule = (*PendingCompetitorQuoteTierRequiredOwnerIDRule)(nil)

func (p *PendingCompetitorQuoteTierRequiredOwnerIDRule) Check(item *PendingCompetitorQuoteTier) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingCompetitorQuoteTierRequiredTitleRule struct {
	Message string
}

var _ PendingCompetitorQuoteTierRule = (*PendingCompetitorQuoteTierRequiredTitleRule)(nil)

func (p *PendingCompetitorQuoteTierRequiredTitleRule) Check(item *PendingCompetitorQuoteTier) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingCompetitorQuoteTierCodeLengthRule struct {
	MaxLength int
}

var _ PendingCompetitorQuoteTierRule = (*PendingCompetitorQuoteTierCodeLengthRule)(nil)

func (p *PendingCompetitorQuoteTierCodeLengthRule) Check(item *PendingCompetitorQuoteTier) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingCompetitorQuoteTierOwnerIDLengthRule struct {
	MaxLength int
}

var _ PendingCompetitorQuoteTierRule = (*PendingCompetitorQuoteTierOwnerIDLengthRule)(nil)

func (p *PendingCompetitorQuoteTierOwnerIDLengthRule) Check(item *PendingCompetitorQuoteTier) []string {
	size := len(item.OwnerID)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PendingCompetitorQuoteTierValidator runs every rule of a pending competitor quote tier.
type PendingCompetitorQuoteTierValidator struct {
	Rules []PendingCompetitorQuoteTierRule
}

func (p *PendingCompetitorQuoteTierValidator) Validate(item *PendingCompetitorQuoteTier) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PendingCompetitorQuoteTierValidator) RequireValid(item *PendingCompetitorQuoteTier) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingCompetitorQuoteTierValidator) ValidateAll(items []*PendingCompetitorQuoteTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingCompetitorQuoteTierValidator() *PendingCompetitorQuoteTierValidator {
	return &PendingCompetitorQuoteTierValidator{
		Rules: []PendingCompetitorQuoteTierRule{
			&PendingCompetitorQuoteTierTitleLengthRule{MaxLength: 86400},
			&PendingCompetitorQuoteTierRequiredOwnerIDRule{
				Message: "pending competitor quote tier needs this field",
			},
			&PendingCompetitorQuoteTierRequiredTitleRule{
				Message: "pending competitor quote tier needs an entry",
			},
			&PendingCompetitorQuoteTierCodeLengthRule{MaxLength: 80},
			&PendingCompetitorQuoteTierOwnerIDLengthRule{MaxLength: 255},
		},
	}
}

// PendingCompetitorQuoteTierStore keeps pending competitor quote tiers by code.
type PendingCompetitorQuoteTierStore interface {
	Find(code string) (*PendingCompetitorQuoteTier, bool)
	Save(item *PendingCompetitorQuoteTier)
	Remove(code string) bool
	List() []*PendingCompetitorQuoteTier
}

// MemoryPendingCompetitorQuoteTierStore keeps records in memory, in the order they were first saved.
type MemoryPendingCompetitorQuoteTierStore struct {
	Items map[string]*PendingCompetitorQuoteTier
	Order []string
}

var _ PendingCompetitorQuoteTierStore = (*MemoryPendingCompetitorQuoteTierStore)(nil)

func (m *MemoryPendingCompetitorQuoteTierStore) Find(code string) (*PendingCompetitorQuoteTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingCompetitorQuoteTierStore) Save(item *PendingCompetitorQuoteTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingCompetitorQuoteTierStore) Remove(code string) bool {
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

func (m *MemoryPendingCompetitorQuoteTierStore) List() []*PendingCompetitorQuoteTier {
	out := []*PendingCompetitorQuoteTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingCompetitorQuoteTierStore() PendingCompetitorQuoteTierStore {
	return &MemoryPendingCompetitorQuoteTierStore{
		Items: map[string]*PendingCompetitorQuoteTier{},
		Order: []string{},
	}
}

// CachedPendingCompetitorQuoteTierStore serves reads from a short-lived cache in front of another store.
type CachedPendingCompetitorQuoteTierStore struct {
	Inner  PendingCompetitorQuoteTierStore
	Cache  *cache.TTLCache[*PendingCompetitorQuoteTier]
	Hits   int
	Misses int
}

var _ PendingCompetitorQuoteTierStore = (*CachedPendingCompetitorQuoteTierStore)(nil)

func (c *CachedPendingCompetitorQuoteTierStore) Find(code string) (*PendingCompetitorQuoteTier, bool) {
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

func (c *CachedPendingCompetitorQuoteTierStore) Save(item *PendingCompetitorQuoteTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingCompetitorQuoteTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingCompetitorQuoteTierStore) List() []*PendingCompetitorQuoteTier {
	return c.Inner.List()
}

func NewCachedPendingCompetitorQuoteTierStore(inner PendingCompetitorQuoteTierStore, ttl int, clockValue clock.Clock) PendingCompetitorQuoteTierStore {
	return &CachedPendingCompetitorQuoteTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingCompetitorQuoteTier](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingCompetitorQuoteTierQuery selects pending competitor quote tiers. Empty fields match all.
type PendingCompetitorQuoteTierQuery struct {
	Title       string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (p *PendingCompetitorQuoteTierQuery) Matches(item *PendingCompetitorQuoteTier) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.Quantity < p.MinQuantity {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingCompetitorQuoteTierQuery) Apply(items []*PendingCompetitorQuoteTier) []*PendingCompetitorQuoteTier {
	matched := collections.Filter(items, func(candidate *PendingCompetitorQuoteTier) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingCompetitorQuoteTiers(store PendingCompetitorQuoteTierStore, query *PendingCompetitorQuoteTierQuery) []*PendingCompetitorQuoteTier {
	return query.Apply(store.List())
}

// PendingCompetitorQuoteTierReport totals of pending competitor quote tiers by title.
type PendingCompetitorQuoteTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PendingCompetitorQuoteTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PendingCompetitorQuoteTierReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"title", "count", "total", "share"})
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

func BuildPendingCompetitorQuoteTierReport(title string, items []*PendingCompetitorQuoteTier, clockValue clock.Clock) *PendingCompetitorQuoteTierReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedTotal()
		counts[key] += 1
	}
	return &PendingCompetitorQuoteTierReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergePendingCompetitorQuoteTierLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbePendingCompetitorQuoteTier runs the default retry policy against a probe that succeeds late.
func ProbePendingCompetitorQuoteTier() int {
	policy := retry.DefaultPolicy("pending-competitor-quote-tier")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PendingCompetitorQuoteTierBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
