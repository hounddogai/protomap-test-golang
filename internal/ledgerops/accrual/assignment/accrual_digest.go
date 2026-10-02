package assignment

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AccrualDigestStatus where a accrual digest is in its life cycle.
type AccrualDigestStatus string

const (
	AccrualDigestStatusProposed  AccrualDigestStatus = "proposed"
	AccrualDigestStatusApproved  AccrualDigestStatus = "approved"
	AccrualDigestStatusRejected  AccrualDigestStatus = "rejected"
	AccrualDigestStatusWithdrawn AccrualDigestStatus = "withdrawn"
)

// AccrualDigest is the record of a accrual digest and its current status.
type AccrualDigest struct {
	Code       string
	Name       string
	Approved   bool
	PromoCode  string
	Archived   bool
	OwnerID    string
	Ceiling    float64
	UnitPrice  float64
	ExpiresAt  int
	GraceDays  int
	FloorValue float64
	Status     AccrualDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualDigest) IsTerminal() bool {
	switch a.Status {
	case AccrualDigestStatusWithdrawn:
		return true
	}
	return false
}

func (a *AccrualDigest) CanMoveTo(next AccrualDigestStatus) bool {
	switch a.Status {
	case AccrualDigestStatusProposed:
		return next == AccrualDigestStatusRejected
	case AccrualDigestStatusApproved:
		switch next {
		case AccrualDigestStatusRejected:
			return true
		}
		return false
	case AccrualDigestStatusRejected:
		return next == AccrualDigestStatusWithdrawn
	}
	return false
}

func (a *AccrualDigest) MoveTo(next AccrualDigestStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual digest %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (a *AccrualDigest) Label() string {
	return fmt.Sprintf("%v %v", "accrual digest", a.Code)
}

func (a *AccrualDigest) WeightedVolume() float64 {
	return math.Round((a.FloorValue+a.UnitPrice)*100) / 100
}

func (a *AccrualDigest) Copy() *AccrualDigest {
	return &AccrualDigest{
		Code:       a.Code,
		Name:       a.Name,
		Approved:   a.Approved,
		PromoCode:  a.PromoCode,
		Archived:   a.Archived,
		OwnerID:    a.OwnerID,
		Ceiling:    a.Ceiling,
		UnitPrice:  a.UnitPrice,
		ExpiresAt:  a.ExpiresAt,
		GraceDays:  a.GraceDays,
		FloorValue: a.FloorValue,
		Status:     a.Status,
	}
}

func (a *AccrualDigest) GroupKey() string {
	return text.Normalize(a.Name)
}

// NewAccrualDigest starts a accrual digest in status proposed.
func NewAccrualDigest(code string, name string) *AccrualDigest {
	return &AccrualDigest{
		Code:       code,
		Name:       name,
		Approved:   false,
		PromoCode:  "",
		Archived:   false,
		OwnerID:    "",
		Ceiling:    0.0,
		UnitPrice:  0.0,
		ExpiresAt:  0,
		GraceDays:  0,
		FloorValue: 0.0,
		Status:     AccrualDigestStatusProposed,
	}
}

// AccrualDigestRule is a rule a accrual digest must pass. Check returns its problems, or none.
type AccrualDigestRule interface {
	Check(item *AccrualDigest) []string
}

type AccrualDigestOwnerIDLengthRule struct {
	MaxLength int
}

var _ AccrualDigestRule = (*AccrualDigestOwnerIDLengthRule)(nil)

func (a *AccrualDigestOwnerIDLengthRule) Check(item *AccrualDigest) []string {
	size := len(item.OwnerID)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AccrualDigestNameLengthRule struct {
	MaxLength int
}

var _ AccrualDigestRule = (*AccrualDigestNameLengthRule)(nil)

func (a *AccrualDigestNameLengthRule) Check(item *AccrualDigest) []string {
	size := len(item.Name)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AccrualDigestGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ AccrualDigestRule = (*AccrualDigestGraceDaysRangeRule)(nil)

func (a *AccrualDigestGraceDaysRangeRule) Check(item *AccrualDigest) []string {
	value := item.GraceDays
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("grace days %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

// AccrualDigestValidator runs every rule of a accrual digest.
type AccrualDigestValidator struct {
	Rules []AccrualDigestRule
}

func (a *AccrualDigestValidator) Validate(item *AccrualDigest) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AccrualDigestValidator) RequireValid(item *AccrualDigest) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AccrualDigestValidator) ValidateAll(items []*AccrualDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAccrualDigestValidator() *AccrualDigestValidator {
	return &AccrualDigestValidator{
		Rules: []AccrualDigestRule{
			&AccrualDigestOwnerIDLengthRule{MaxLength: 86400},
			&AccrualDigestNameLengthRule{MaxLength: 80},
			&AccrualDigestGraceDaysRangeRule{Min: 16, Max: 86400},
		},
	}
}

// AccrualDigestStore keeps accrual digests by code.
type AccrualDigestStore interface {
	Find(code string) (*AccrualDigest, bool)
	Save(item *AccrualDigest)
	Remove(code string) bool
	List() []*AccrualDigest
}

// MemoryAccrualDigestStore keeps records in memory, in the order they were first saved.
type MemoryAccrualDigestStore struct {
	Items map[string]*AccrualDigest
	Order []string
}

var _ AccrualDigestStore = (*MemoryAccrualDigestStore)(nil)

func (m *MemoryAccrualDigestStore) Find(code string) (*AccrualDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAccrualDigestStore) Save(item *AccrualDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAccrualDigestStore) Remove(code string) bool {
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

func (m *MemoryAccrualDigestStore) List() []*AccrualDigest {
	out := []*AccrualDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAccrualDigestStore() AccrualDigestStore {
	return &MemoryAccrualDigestStore{Items: map[string]*AccrualDigest{}, Order: []string{}}
}

// CachedAccrualDigestStore serves reads from a short-lived cache in front of another store.
type CachedAccrualDigestStore struct {
	Inner  AccrualDigestStore
	Cache  *cache.TTLCache[*AccrualDigest]
	Hits   int
	Misses int
}

var _ AccrualDigestStore = (*CachedAccrualDigestStore)(nil)

func (c *CachedAccrualDigestStore) Find(code string) (*AccrualDigest, bool) {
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

func (c *CachedAccrualDigestStore) Save(item *AccrualDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAccrualDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAccrualDigestStore) List() []*AccrualDigest {
	return c.Inner.List()
}

func NewCachedAccrualDigestStore(inner AccrualDigestStore, ttl int, clockValue clock.Clock) AccrualDigestStore {
	return &CachedAccrualDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AccrualDigest](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AccrualDigestQuery selects accrual digests. Empty fields match all.
type AccrualDigestQuery struct {
	Name          string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (a *AccrualDigestQuery) Matches(item *AccrualDigest) bool {
	if a.Name != "" && text.Normalize(item.Name) != text.Normalize(a.Name) {
		return false
	}
	if item.FloorValue < a.MinFloorValue {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AccrualDigestQuery) Apply(items []*AccrualDigest) []*AccrualDigest {
	matched := collections.Filter(items, func(candidate *AccrualDigest) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAccrualDigests(store AccrualDigestStore, query *AccrualDigestQuery) []*AccrualDigest {
	return query.Apply(store.List())
}

// AccrualDigestModifier is one step of the accrual digest calculation.
type AccrualDigestModifier interface {
	Describe() string
	Adjust(item *AccrualDigest, value float64) float64
}

type FlaggedAccrualDigestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AccrualDigestModifier = (*FlaggedAccrualDigestAdjuster)(nil)

func (f *FlaggedAccrualDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAccrualDigestAdjuster) Adjust(item *AccrualDigest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type NameAccrualDigestAdjuster struct {
	Factors map[string]float64
}

var _ AccrualDigestModifier = (*NameAccrualDigestAdjuster)(nil)

func (n *NameAccrualDigestAdjuster) Describe() string {
	return "by name"
}

func (n *NameAccrualDigestAdjuster) Adjust(item *AccrualDigest, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentAccrualDigestAdjuster struct {
	Percent float64
}

var _ AccrualDigestModifier = (*PercentAccrualDigestAdjuster)(nil)

func (p *PercentAccrualDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAccrualDigestAdjuster) Adjust(item *AccrualDigest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// AccrualDigestEngine runs the accrual digest steps in order and keeps a trace of each.
type AccrualDigestEngine struct {
	Steps   []AccrualDigestModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AccrualDigestEngine) Compute(item *AccrualDigest) float64 {
	current := item.WeightedVolume()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AccrualDigestEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AccrualDigestEngine) EvaluateAll(items []*AccrualDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Compute(item)
	}
	return results
}

func DefaultAccrualDigestEngine(flagsValue *flags.Registry) *AccrualDigestEngine {
	return &AccrualDigestEngine{
		Steps: []AccrualDigestModifier{
			&FlaggedAccrualDigestAdjuster{Flags: flagsValue, Flag: "accrual-digest-scheduled", Percent: 1.1},
			&NameAccrualDigestAdjuster{Factors: map[string]float64{"south": 1.34, "retail": 0.72}},
			&PercentAccrualDigestAdjuster{Percent: 22.1},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 31312.6,
	}
}

// ClassifyAccrualDigest names the band a accrual digest score falls in.
func ClassifyAccrualDigest(score float64) string {
	if score < 40.5 {
		return "critical"
	}
	if score < 82.7 {
		return "high"
	}
	if score < 90.5 {
		return "minimal"
	}
	if score < 92.9 {
		return "low"
	}
	return "ok"
}

func AccrualDigestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}
