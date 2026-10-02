// Package digest holds the demand digest records of replenishment's demand work, and the rules, stores, and
// calculations around them.
package digest

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DemandDigestStatus where a demand digest is in its life cycle.
type DemandDigestStatus string

const (
	DemandDigestStatusRequested DemandDigestStatus = "requested"
	DemandDigestStatusGranted   DemandDigestStatus = "granted"
	DemandDigestStatusRevoked   DemandDigestStatus = "revoked"
	DemandDigestStatusExpired   DemandDigestStatus = "expired"
)

// DemandDigest is a demand digest. Its code is unique within a tenant.
type DemandDigest struct {
	Code         string
	Title        string
	ListPrice    float64
	Locale       string
	Archived     bool
	Attempts     int
	Cost         float64
	VendorID     string
	FloorValue   float64
	DiscountRate float64
	Status       DemandDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DemandDigest) IsTerminal() bool {
	switch d.Status {
	case DemandDigestStatusExpired:
		return true
	}
	return false
}

func (d *DemandDigest) CanMoveTo(next DemandDigestStatus) bool {
	switch d.Status {
	case DemandDigestStatusRequested:
		return next == DemandDigestStatusExpired
	case DemandDigestStatusGranted:
		return next == DemandDigestStatusRevoked || next == DemandDigestStatusExpired
	case DemandDigestStatusRevoked:
		return next == DemandDigestStatusExpired
	}
	return false
}

func (d *DemandDigest) MoveTo(next DemandDigestStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("demand digest %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DemandDigest) Label() string {
	return fmt.Sprintf("%v %v", "demand digest", d.Code)
}

func (d *DemandDigest) WeightedValue() float64 {
	return math.Round((d.DiscountRate-d.FloorValue)*100) / 100
}

func (d *DemandDigest) Copy() *DemandDigest {
	return &DemandDigest{
		Code:         d.Code,
		Title:        d.Title,
		ListPrice:    d.ListPrice,
		Locale:       d.Locale,
		Archived:     d.Archived,
		Attempts:     d.Attempts,
		Cost:         d.Cost,
		VendorID:     d.VendorID,
		FloorValue:   d.FloorValue,
		DiscountRate: d.DiscountRate,
		Status:       d.Status,
	}
}

func (d *DemandDigest) GroupKey() string {
	return text.Normalize(d.Locale)
}

// NewDemandDigest starts a demand digest in status requested.
func NewDemandDigest(code string, title string) *DemandDigest {
	return &DemandDigest{
		Code:         code,
		Title:        title,
		ListPrice:    0.0,
		Locale:       "",
		Archived:     false,
		Attempts:     0,
		Cost:         0.0,
		VendorID:     "",
		FloorValue:   0.0,
		DiscountRate: 0.0,
		Status:       DemandDigestStatusRequested,
	}
}

// DemandDigestRule is a rule a demand digest must pass. Check returns its problems, or none.
type DemandDigestRule interface {
	Check(item *DemandDigest) []string
}

type DemandDigestCodePrefixRule struct {
	Prefix string
}

var _ DemandDigestRule = (*DemandDigestCodePrefixRule)(nil)

func (d *DemandDigestCodePrefixRule) Check(item *DemandDigest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DemandDigestArchivedGuardRule struct {
	Limit float64
}

var _ DemandDigestRule = (*DemandDigestArchivedGuardRule)(nil)

func (d *DemandDigestArchivedGuardRule) Check(item *DemandDigest) []string {
	if item.Archived && item.ListPrice > d.Limit {
		return []string{fmt.Sprintf("list price %v exceeds %v while archived", item.ListPrice, d.Limit)}
	}
	return []string{}
}

type DemandDigestRequiredTitleRule struct {
	Message string
}

var _ DemandDigestRule = (*DemandDigestRequiredTitleRule)(nil)

func (d *DemandDigestRequiredTitleRule) Check(item *DemandDigest) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandDigestAttemptsRangeRule struct {
	Min int
	Max int
}

var _ DemandDigestRule = (*DemandDigestAttemptsRangeRule)(nil)

func (d *DemandDigestAttemptsRangeRule) Check(item *DemandDigest) []string {
	value := item.Attempts
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, d.Max))
	}
	return problems
}

type DemandDigestRequiredVendorIDRule struct {
	Message string
}

var _ DemandDigestRule = (*DemandDigestRequiredVendorIDRule)(nil)

func (d *DemandDigestRequiredVendorIDRule) Check(item *DemandDigest) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DemandDigestValidator runs every rule of a demand digest.
type DemandDigestValidator struct {
	Rules []DemandDigestRule
}

func (d *DemandDigestValidator) Validate(item *DemandDigest) []string {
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

func (d *DemandDigestValidator) RequireValid(item *DemandDigest) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DemandDigestValidator) ValidateAll(items []*DemandDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDemandDigestValidator() *DemandDigestValidator {
	return &DemandDigestValidator{
		Rules: []DemandDigestRule{
			&DemandDigestCodePrefixRule{Prefix: "Q"},
			&DemandDigestArchivedGuardRule{Limit: 0.6},
			&DemandDigestRequiredTitleRule{Message: "demand digest needs this field"},
			&DemandDigestAttemptsRangeRule{Min: 64, Max: 255},
			&DemandDigestRequiredVendorIDRule{Message: "demand digest needs this field"},
		},
	}
}

// DemandDigestStore keeps demand digests by code.
type DemandDigestStore interface {
	Find(code string) (*DemandDigest, bool)
	Save(item *DemandDigest)
	Remove(code string) bool
	List() []*DemandDigest
}

// MemoryDemandDigestStore keeps records in memory, in the order they were first saved.
type MemoryDemandDigestStore struct {
	Items map[string]*DemandDigest
	Order []string
}

var _ DemandDigestStore = (*MemoryDemandDigestStore)(nil)

func (m *MemoryDemandDigestStore) Find(code string) (*DemandDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDemandDigestStore) Save(item *DemandDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDemandDigestStore) Remove(code string) bool {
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

func (m *MemoryDemandDigestStore) List() []*DemandDigest {
	out := []*DemandDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDemandDigestStore() DemandDigestStore {
	return &MemoryDemandDigestStore{Items: map[string]*DemandDigest{}, Order: []string{}}
}

// CachedDemandDigestStore serves reads from a short-lived cache in front of another store.
type CachedDemandDigestStore struct {
	Inner  DemandDigestStore
	Cache  *cache.TTLCache[*DemandDigest]
	Hits   int
	Misses int
}

var _ DemandDigestStore = (*CachedDemandDigestStore)(nil)

func (c *CachedDemandDigestStore) Find(code string) (*DemandDigest, bool) {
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

func (c *CachedDemandDigestStore) Save(item *DemandDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDemandDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDemandDigestStore) List() []*DemandDigest {
	return c.Inner.List()
}

func NewCachedDemandDigestStore(inner DemandDigestStore, ttl int, clockValue clock.Clock) DemandDigestStore {
	return &CachedDemandDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DemandDigest](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DemandDigestQuery selects demand digests. Empty fields match all.
type DemandDigestQuery struct {
	Locale       string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (d *DemandDigestQuery) Matches(item *DemandDigest) bool {
	if d.Locale != "" && text.Normalize(item.Locale) != text.Normalize(d.Locale) {
		return false
	}
	if item.ListPrice < d.MinListPrice {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DemandDigestQuery) Apply(items []*DemandDigest) []*DemandDigest {
	matched := collections.Filter(items, func(candidate *DemandDigest) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDemandDigests(store DemandDigestStore, query *DemandDigestQuery) []*DemandDigest {
	return query.Apply(store.List())
}

// DemandDigestModifier is one step of the demand digest calculation.
type DemandDigestModifier interface {
	Describe() string
	Adjust(item *DemandDigest, value float64) float64
}

type RoundingDemandDigestAdjuster struct {
	Step float64
}

var _ DemandDigestModifier = (*RoundingDemandDigestAdjuster)(nil)

func (r *RoundingDemandDigestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDemandDigestAdjuster) Adjust(item *DemandDigest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LocaleDemandDigestAdjuster struct {
	Factors map[string]float64
}

var _ DemandDigestModifier = (*LocaleDemandDigestAdjuster)(nil)

func (l *LocaleDemandDigestAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleDemandDigestAdjuster) Adjust(item *DemandDigest, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapDemandDigestAdjuster struct {
	Cap float64
}

var _ DemandDigestModifier = (*CapDemandDigestAdjuster)(nil)

func (c *CapDemandDigestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDemandDigestAdjuster) Adjust(item *DemandDigest, value float64) float64 {
	return min(value, c.Cap)
}

type PercentDemandDigestAdjuster struct {
	Percent float64
}

var _ DemandDigestModifier = (*PercentDemandDigestAdjuster)(nil)

func (p *PercentDemandDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDemandDigestAdjuster) Adjust(item *DemandDigest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredDemandDigestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DemandDigestModifier = (*TieredDemandDigestAdjuster)(nil)

func (tdda *TieredDemandDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdda.Bounds))
}

func (tdda *TieredDemandDigestAdjuster) Adjust(item *DemandDigest, value float64) float64 {
	for index := range len(tdda.Bounds) {
		if value <= tdda.Bounds[index] && index < len(tdda.Rates) {
			return value * tdda.Rates[index]
		}
	}
	return value
}

// DemandDigestEngine runs the demand digest steps in order and keeps a trace of each.
type DemandDigestEngine struct {
	Steps   []DemandDigestModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DemandDigestEngine) Compute(item *DemandDigest) float64 {
	current := item.WeightedValue()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DemandDigestEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DemandDigestEngine) EvaluateAll(items []*DemandDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Compute(item)
	}
	return results
}

func DefaultDemandDigestEngine() *DemandDigestEngine {
	return &DemandDigestEngine{
		Steps: []DemandDigestModifier{
			&RoundingDemandDigestAdjuster{Step: 0.25},
			&LocaleDemandDigestAdjuster{
				Factors: map[string]float64{"retail": 1.01, "north": 0.79, "west": 1.08},
			},
			&CapDemandDigestAdjuster{Cap: 24928.0},
			&PercentDemandDigestAdjuster{Percent: 19.3},
			&TieredDemandDigestAdjuster{Bounds: []float64{2068.0, 4688.0}, Rates: []float64{1.18, 1.11}},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 97429.3,
	}
}

// ProbeDemandDigest runs the default retry policy against a probe that succeeds late.
func ProbeDemandDigest() int {
	policy := retry.DefaultPolicy("demand-digest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyDemandDigest names the band a demand digest score falls in.
func ClassifyDemandDigest(score float64) string {
	if score < 32.6 {
		return "medium"
	}
	if score < 60.6 {
		return "minimal"
	}
	if score < 97.2 {
		return "watch"
	}
	if score < 98.2 {
		return "critical"
	}
	return "high"
}

func DemandDigestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}
