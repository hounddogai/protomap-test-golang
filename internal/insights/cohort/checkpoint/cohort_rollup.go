package checkpoint

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CohortRollupStatus where a cohort rollup is in its life cycle.
type CohortRollupStatus string

const (
	CohortRollupStatusRequested CohortRollupStatus = "requested"
	CohortRollupStatusGranted   CohortRollupStatus = "granted"
	CohortRollupStatusRevoked   CohortRollupStatus = "revoked"
	CohortRollupStatusExpired   CohortRollupStatus = "expired"
)

// CohortRollup is one cohort rollup, with what the planners need to act on it.
type CohortRollup struct {
	Code      string
	Title     string
	VendorID  string
	PackSize  int
	Version   int
	ExpiresAt int
	Country   string
	Pinned    bool
	Tags      []string
	Status    CohortRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CohortRollup) IsTerminal() bool {
	switch c.Status {
	case CohortRollupStatusExpired:
		return true
	}
	return false
}

func (c *CohortRollup) CanMoveTo(next CohortRollupStatus) bool {
	switch c.Status {
	case CohortRollupStatusRequested:
		return next == CohortRollupStatusGranted || next == CohortRollupStatusRevoked
	case CohortRollupStatusGranted:
		return next == CohortRollupStatusRevoked
	case CohortRollupStatusRevoked:
		switch next {
		case CohortRollupStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (c *CohortRollup) MoveTo(next CohortRollupStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cohort rollup %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.ExpiresAt = int(time.Now().Unix())
	c.Version += 1
	return nil
}

func (c *CohortRollup) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Title)
}

func (c *CohortRollup) HasTag(tag string) bool {
	for _, candidate := range c.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (c *CohortRollup) ProjectedTotal() float64 {
	return math.Round(float64(c.Version)*float64(c.PackSize)*100) / 100
}

func (c *CohortRollup) Copy() *CohortRollup {
	return &CohortRollup{
		Code:      c.Code,
		Title:     c.Title,
		VendorID:  c.VendorID,
		PackSize:  c.PackSize,
		Version:   c.Version,
		ExpiresAt: c.ExpiresAt,
		Country:   c.Country,
		Pinned:    c.Pinned,
		Tags:      c.Tags,
		Status:    c.Status,
	}
}

func (c *CohortRollup) GroupKey() string {
	return text.Normalize(c.Country)
}

// NewCohortRollup starts a cohort rollup in status requested.
func NewCohortRollup(code string, title string) *CohortRollup {
	return &CohortRollup{
		Code:      code,
		Title:     title,
		VendorID:  "",
		PackSize:  0,
		Version:   0,
		ExpiresAt: 0,
		Country:   "",
		Pinned:    false,
		Tags:      []string{},
		Status:    CohortRollupStatusRequested,
	}
}

// CohortRollupRule is a rule a cohort rollup must pass. Check returns its problems, or none.
type CohortRollupRule interface {
	Check(item *CohortRollup) []string
}

type CohortRollupTitleLengthRule struct {
	MaxLength int
}

var _ CohortRollupRule = (*CohortRollupTitleLengthRule)(nil)

func (c *CohortRollupTitleLengthRule) Check(item *CohortRollup) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CohortRollupCodePrefixRule struct {
	Prefix string
}

var _ CohortRollupRule = (*CohortRollupCodePrefixRule)(nil)

func (c *CohortRollupCodePrefixRule) Check(item *CohortRollup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CohortRollupRequiredVendorIDRule struct {
	Message string
}

var _ CohortRollupRule = (*CohortRollupRequiredVendorIDRule)(nil)

func (c *CohortRollupRequiredVendorIDRule) Check(item *CohortRollup) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CohortRollupValidator runs every rule of a cohort rollup.
type CohortRollupValidator struct {
	Rules []CohortRollupRule
}

func (c *CohortRollupValidator) Validate(item *CohortRollup) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CohortRollupValidator) RequireValid(item *CohortRollup) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CohortRollupValidator) ValidateAll(items []*CohortRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCohortRollupValidator() *CohortRollupValidator {
	return &CohortRollupValidator{
		Rules: []CohortRollupRule{
			&CohortRollupTitleLengthRule{MaxLength: 86400},
			&CohortRollupCodePrefixRule{Prefix: "OPS"},
			&CohortRollupRequiredVendorIDRule{Message: "cohort rollup needs an entry"},
		},
	}
}

// CohortRollupStore keeps cohort rollups by code.
type CohortRollupStore interface {
	Find(code string) (*CohortRollup, bool)
	Save(item *CohortRollup)
	Remove(code string) bool
	List() []*CohortRollup
}

// MemoryCohortRollupStore keeps records in memory, in the order they were first saved.
type MemoryCohortRollupStore struct {
	Items map[string]*CohortRollup
	Order []string
}

var _ CohortRollupStore = (*MemoryCohortRollupStore)(nil)

func (m *MemoryCohortRollupStore) Find(code string) (*CohortRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCohortRollupStore) Save(item *CohortRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCohortRollupStore) Remove(code string) bool {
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

func (m *MemoryCohortRollupStore) List() []*CohortRollup {
	out := []*CohortRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCohortRollupStore() CohortRollupStore {
	return &MemoryCohortRollupStore{Items: map[string]*CohortRollup{}, Order: []string{}}
}

// CachedCohortRollupStore serves reads from a short-lived cache in front of another store.
type CachedCohortRollupStore struct {
	Inner  CohortRollupStore
	Cache  *cache.TTLCache[*CohortRollup]
	Hits   int
	Misses int
}

var _ CohortRollupStore = (*CachedCohortRollupStore)(nil)

func (c *CachedCohortRollupStore) Find(code string) (*CohortRollup, bool) {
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

func (c *CachedCohortRollupStore) Save(item *CohortRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCohortRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCohortRollupStore) List() []*CohortRollup {
	return c.Inner.List()
}

func NewCachedCohortRollupStore(inner CohortRollupStore, ttl int, clockValue clock.Clock) CohortRollupStore {
	return &CachedCohortRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CohortRollup](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CohortRollupQuery selects cohort rollups. Empty fields match all.
type CohortRollupQuery struct {
	Country     string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (c *CohortRollupQuery) Matches(item *CohortRollup) bool {
	if c.Country != "" && text.Normalize(item.Country) != text.Normalize(c.Country) {
		return false
	}
	if item.PackSize < c.MinPackSize {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CohortRollupQuery) Apply(items []*CohortRollup) []*CohortRollup {
	matched := collections.Filter(items, func(candidate *CohortRollup) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCohortRollups(store CohortRollupStore, query *CohortRollupQuery) []*CohortRollup {
	return query.Apply(store.List())
}

// CohortRollupModifier is one step of the cohort rollup calculation.
type CohortRollupModifier interface {
	Describe() string
	Adjust(item *CohortRollup, value float64) float64
}

type CountryCohortRollupAdjuster struct {
	Factors map[string]float64
}

var _ CohortRollupModifier = (*CountryCohortRollupAdjuster)(nil)

func (c *CountryCohortRollupAdjuster) Describe() string {
	return "by country"
}

func (c *CountryCohortRollupAdjuster) Adjust(item *CohortRollup, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CohortRollupExpiresAtOffsetAdjuster struct {
	Weight float64
}

var _ CohortRollupModifier = (*CohortRollupExpiresAtOffsetAdjuster)(nil)

func (c *CohortRollupExpiresAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus expires at times %v", c.Weight)
}

func (c *CohortRollupExpiresAtOffsetAdjuster) Adjust(item *CohortRollup, value float64) float64 {
	return value + float64(item.ExpiresAt)*c.Weight
}

type RoundingCohortRollupAdjuster struct {
	Step float64
}

var _ CohortRollupModifier = (*RoundingCohortRollupAdjuster)(nil)

func (r *RoundingCohortRollupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCohortRollupAdjuster) Adjust(item *CohortRollup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapCohortRollupAdjuster struct {
	Cap float64
}

var _ CohortRollupModifier = (*CapCohortRollupAdjuster)(nil)

func (c *CapCohortRollupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCohortRollupAdjuster) Adjust(item *CohortRollup, value float64) float64 {
	return min(value, c.Cap)
}

// CohortRollupEngine runs the cohort rollup steps in order and keeps a trace of each.
type CohortRollupEngine struct {
	Steps   []CohortRollupModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CohortRollupEngine) Evaluate(item *CohortRollup) float64 {
	current := item.ProjectedTotal()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CohortRollupEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CohortRollupEngine) EvaluateAll(items []*CohortRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCohortRollupEngine() *CohortRollupEngine {
	return &CohortRollupEngine{
		Steps: []CohortRollupModifier{
			&CountryCohortRollupAdjuster{Factors: map[string]float64{"east": 1.05, "north": 1.36}},
			&CohortRollupExpiresAtOffsetAdjuster{Weight: 0.72},
			&RoundingCohortRollupAdjuster{Step: 0.05},
			&CapCohortRollupAdjuster{Cap: 15927.0},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 9932.6,
	}
}

func CohortRollupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

func CohortRollupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.12
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeCohortRollup runs the default retry policy against a probe that succeeds late.
func ProbeCohortRollup() int {
	policy := retry.DefaultPolicy("cohort-rollup")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyCohortRollup names the band a cohort rollup score falls in.
func ClassifyCohortRollup(score float64) string {
	if score < 41.6 {
		return "low"
	}
	if score < 91.0 {
		return "critical"
	}
	return "elevated"
}
