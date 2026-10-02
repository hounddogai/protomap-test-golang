package baseline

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

// PriceLadderGroupStatus where a price ladder group is in its life cycle.
type PriceLadderGroupStatus string

const (
	PriceLadderGroupStatusRequested PriceLadderGroupStatus = "requested"
	PriceLadderGroupStatusGranted   PriceLadderGroupStatus = "granted"
	PriceLadderGroupStatusRevoked   PriceLadderGroupStatus = "revoked"
	PriceLadderGroupStatusExpired   PriceLadderGroupStatus = "expired"
)

// PriceLadderGroup is one price ladder group, with what the planners need to act on it.
type PriceLadderGroup struct {
	Code        string
	Name        string
	Revision    int
	Capacity    int
	ExpiresAt   int
	Weight      float64
	Currency    string
	ExternalRef string
	Ratio       float64
	Active      bool
	UnitPrice   float64
	Status      PriceLadderGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceLadderGroup) IsTerminal() bool {
	switch p.Status {
	case PriceLadderGroupStatusExpired:
		return true
	}
	return false
}

func (p *PriceLadderGroup) CanMoveTo(next PriceLadderGroupStatus) bool {
	switch p.Status {
	case PriceLadderGroupStatusRequested:
		switch next {
		case PriceLadderGroupStatusGranted, PriceLadderGroupStatusExpired:
			return true
		}
		return false
	case PriceLadderGroupStatusGranted:
		switch next {
		case PriceLadderGroupStatusRevoked, PriceLadderGroupStatusExpired:
			return true
		}
		return false
	case PriceLadderGroupStatusRevoked:
		return next == PriceLadderGroupStatusExpired
	}
	return false
}

func (p *PriceLadderGroup) MoveTo(next PriceLadderGroupStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price ladder group %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.ExpiresAt = int(time.Now().Unix())
	p.Revision += 1
	return nil
}

func (p *PriceLadderGroup) Label() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Name)
}

func (p *PriceLadderGroup) ProjectedLoad() float64 {
	return math.Round((p.UnitPrice-float64(p.ExpiresAt))*100) / 100
}

func (p *PriceLadderGroup) Copy() *PriceLadderGroup {
	return &PriceLadderGroup{
		Code:        p.Code,
		Name:        p.Name,
		Revision:    p.Revision,
		Capacity:    p.Capacity,
		ExpiresAt:   p.ExpiresAt,
		Weight:      p.Weight,
		Currency:    p.Currency,
		ExternalRef: p.ExternalRef,
		Ratio:       p.Ratio,
		Active:      p.Active,
		UnitPrice:   p.UnitPrice,
		Status:      p.Status,
	}
}

func (p *PriceLadderGroup) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPriceLadderGroup starts a price ladder group in status requested.
func NewPriceLadderGroup(code string, name string) *PriceLadderGroup {
	return &PriceLadderGroup{
		Code:        code,
		Name:        name,
		Revision:    0,
		Capacity:    0,
		ExpiresAt:   0,
		Weight:      0.0,
		Currency:    "",
		ExternalRef: "",
		Ratio:       0.0,
		Active:      false,
		UnitPrice:   0.0,
		Status:      PriceLadderGroupStatusRequested,
	}
}

// PriceLadderGroupRule is a rule a price ladder group must pass. Check returns its problems, or none.
type PriceLadderGroupRule interface {
	Check(item *PriceLadderGroup) []string
}

type PriceLadderGroupWeightRangeRule struct {
	Min float64
	Max float64
}

var _ PriceLadderGroupRule = (*PriceLadderGroupWeightRangeRule)(nil)

func (p *PriceLadderGroupWeightRangeRule) Check(item *PriceLadderGroup) []string {
	value := item.Weight
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("weight %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("weight %v is above %v", value, p.Max))
	}
	return problems
}

type PriceLadderGroupExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ PriceLadderGroupRule = (*PriceLadderGroupExpiresAtRangeRule)(nil)

func (p *PriceLadderGroupExpiresAtRangeRule) Check(item *PriceLadderGroup) []string {
	value := item.ExpiresAt
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("expires at %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("expires at %v is above %v", value, p.Max))
	}
	return problems
}

type PriceLadderGroupRequiredExternalRefRule struct {
	Message string
}

var _ PriceLadderGroupRule = (*PriceLadderGroupRequiredExternalRefRule)(nil)

func (p *PriceLadderGroupRequiredExternalRefRule) Check(item *PriceLadderGroup) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceLadderGroupNameLengthRule struct {
	MaxLength int
}

var _ PriceLadderGroupRule = (*PriceLadderGroupNameLengthRule)(nil)

func (p *PriceLadderGroupNameLengthRule) Check(item *PriceLadderGroup) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceLadderGroupExternalRefLengthRule struct {
	MaxLength int
}

var _ PriceLadderGroupRule = (*PriceLadderGroupExternalRefLengthRule)(nil)

func (p *PriceLadderGroupExternalRefLengthRule) Check(item *PriceLadderGroup) []string {
	size := len(item.ExternalRef)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PriceLadderGroupValidator runs every rule of a price ladder group.
type PriceLadderGroupValidator struct {
	Rules []PriceLadderGroupRule
}

func (p *PriceLadderGroupValidator) Validate(item *PriceLadderGroup) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PriceLadderGroupValidator) RequireValid(item *PriceLadderGroup) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceLadderGroupValidator) ValidateAll(items []*PriceLadderGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceLadderGroupValidator() *PriceLadderGroupValidator {
	return &PriceLadderGroupValidator{
		Rules: []PriceLadderGroupRule{
			&PriceLadderGroupWeightRangeRule{Min: 7.8, Max: 2578.2},
			&PriceLadderGroupExpiresAtRangeRule{Min: 16, Max: 3600},
			&PriceLadderGroupRequiredExternalRefRule{Message: "price ladder group needs an entry"},
			&PriceLadderGroupNameLengthRule{MaxLength: 16},
			&PriceLadderGroupExternalRefLengthRule{MaxLength: 80},
		},
	}
}

// PriceLadderGroupStore keeps price ladder groups by code.
type PriceLadderGroupStore interface {
	Find(code string) (*PriceLadderGroup, bool)
	Save(item *PriceLadderGroup)
	Remove(code string) bool
	List() []*PriceLadderGroup
}

// MemoryPriceLadderGroupStore keeps records in memory, in the order they were first saved.
type MemoryPriceLadderGroupStore struct {
	Items map[string]*PriceLadderGroup
	Order []string
}

var _ PriceLadderGroupStore = (*MemoryPriceLadderGroupStore)(nil)

func (m *MemoryPriceLadderGroupStore) Find(code string) (*PriceLadderGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceLadderGroupStore) Save(item *PriceLadderGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceLadderGroupStore) Remove(code string) bool {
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

func (m *MemoryPriceLadderGroupStore) List() []*PriceLadderGroup {
	out := []*PriceLadderGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceLadderGroupStore() PriceLadderGroupStore {
	return &MemoryPriceLadderGroupStore{Items: map[string]*PriceLadderGroup{}, Order: []string{}}
}

// CachedPriceLadderGroupStore serves reads from a short-lived cache in front of another store.
type CachedPriceLadderGroupStore struct {
	Inner  PriceLadderGroupStore
	Cache  *cache.TTLCache[*PriceLadderGroup]
	Hits   int
	Misses int
}

var _ PriceLadderGroupStore = (*CachedPriceLadderGroupStore)(nil)

func (c *CachedPriceLadderGroupStore) Find(code string) (*PriceLadderGroup, bool) {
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

func (c *CachedPriceLadderGroupStore) Save(item *PriceLadderGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceLadderGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceLadderGroupStore) List() []*PriceLadderGroup {
	return c.Inner.List()
}

func NewCachedPriceLadderGroupStore(inner PriceLadderGroupStore, ttl int, clockValue clock.Clock) PriceLadderGroupStore {
	return &CachedPriceLadderGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceLadderGroup](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceLadderGroupQuery selects price ladder groups. Empty fields match all.
type PriceLadderGroupQuery struct {
	Name      string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (p *PriceLadderGroupQuery) Matches(item *PriceLadderGroup) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.Weight < p.MinWeight {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceLadderGroupQuery) Apply(items []*PriceLadderGroup) []*PriceLadderGroup {
	matched := collections.Filter(items, func(candidate *PriceLadderGroup) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceLadderGroups(store PriceLadderGroupStore, query *PriceLadderGroupQuery) []*PriceLadderGroup {
	return query.Apply(store.List())
}

// PriceLadderGroupModifier is one step of the price ladder group calculation.
type PriceLadderGroupModifier interface {
	Describe() string
	Adjust(item *PriceLadderGroup, value float64) float64
}

type PriceLadderGroupCapacityOffsetAdjuster struct {
	Weight float64
}

var _ PriceLadderGroupModifier = (*PriceLadderGroupCapacityOffsetAdjuster)(nil)

func (p *PriceLadderGroupCapacityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus capacity times %v", p.Weight)
}

func (p *PriceLadderGroupCapacityOffsetAdjuster) Adjust(item *PriceLadderGroup, value float64) float64 {
	return value + float64(item.Capacity)*p.Weight
}

type CapPriceLadderGroupAdjuster struct {
	Cap float64
}

var _ PriceLadderGroupModifier = (*CapPriceLadderGroupAdjuster)(nil)

func (c *CapPriceLadderGroupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPriceLadderGroupAdjuster) Adjust(item *PriceLadderGroup, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingPriceLadderGroupAdjuster struct {
	Step float64
}

var _ PriceLadderGroupModifier = (*RoundingPriceLadderGroupAdjuster)(nil)

func (r *RoundingPriceLadderGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPriceLadderGroupAdjuster) Adjust(item *PriceLadderGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// PriceLadderGroupEngine runs the price ladder group steps in order and keeps a trace of each.
type PriceLadderGroupEngine struct {
	Steps   []PriceLadderGroupModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceLadderGroupEngine) Compute(item *PriceLadderGroup) float64 {
	current := item.ProjectedLoad()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PriceLadderGroupEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceLadderGroupEngine) EvaluateAll(items []*PriceLadderGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPriceLadderGroupEngine() *PriceLadderGroupEngine {
	return &PriceLadderGroupEngine{
		Steps: []PriceLadderGroupModifier{
			&PriceLadderGroupCapacityOffsetAdjuster{Weight: 1.33},
			&CapPriceLadderGroupAdjuster{Cap: 31215.0},
			&RoundingPriceLadderGroupAdjuster{Step: 1.0},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 7041.1,
	}
}

// PriceLadderGroupReport totals of price ladder groups by name.
type PriceLadderGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PriceLadderGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PriceLadderGroupReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"name", "count", "total", "share"})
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

func BuildPriceLadderGroupReport(title string, items []*PriceLadderGroup, clockValue clock.Clock) *PriceLadderGroupReport {
	groups := collections.GroupBy(items, func(entry *PriceLadderGroup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PriceLadderGroup) float64 { return entry.ProjectedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &PriceLadderGroupReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizePriceLadderGroupCode puts a price ladder group code in its canonical PLG- form.
func NormalizePriceLadderGroupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PLG-") {
		return clean
	}
	return fmt.Sprintf("PLG-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbePriceLadderGroup runs the default retry policy against a probe that succeeds late.
func ProbePriceLadderGroup() int {
	policy := retry.DefaultPolicy("price-ladder-group")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergePriceLadderGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
