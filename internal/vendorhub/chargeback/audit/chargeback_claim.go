package audit

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChargebackClaimStatus where a chargeback claim is in its life cycle.
type ChargebackClaimStatus string

const (
	ChargebackClaimStatusNew     ChargebackClaimStatus = "new"
	ChargebackClaimStatusQueued  ChargebackClaimStatus = "queued"
	ChargebackClaimStatusRunning ChargebackClaimStatus = "running"
	ChargebackClaimStatusDone    ChargebackClaimStatus = "done"
	ChargebackClaimStatusFailed  ChargebackClaimStatus = "failed"
)

// ChargebackClaim is a chargeback claim. Its code is unique within a tenant.
type ChargebackClaim struct {
	Code         string
	Label        string
	Category     string
	ContactEmail string
	Ratio        float64
	Limit        int
	Checksum     string
	Score        float64
	Attempts     int
	Visible      bool
	Status       ChargebackClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackClaim) IsTerminal() bool {
	switch c.Status {
	case ChargebackClaimStatusFailed:
		return true
	}
	return false
}

func (c *ChargebackClaim) CanMoveTo(next ChargebackClaimStatus) bool {
	switch c.Status {
	case ChargebackClaimStatusNew:
		switch next {
		case ChargebackClaimStatusFailed:
			return true
		}
		return false
	case ChargebackClaimStatusQueued:
		return next == ChargebackClaimStatusRunning
	case ChargebackClaimStatusRunning:
		return next == ChargebackClaimStatusDone
	case ChargebackClaimStatusDone:
		switch next {
		case ChargebackClaimStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (c *ChargebackClaim) MoveTo(next ChargebackClaimStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback claim %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChargebackClaim) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Label)
}

func (c *ChargebackClaim) NetVolume() float64 {
	return math.Round(c.Score*float64(c.Attempts)*100) / 100
}

func (c *ChargebackClaim) Copy() *ChargebackClaim {
	return &ChargebackClaim{
		Code:         c.Code,
		Label:        c.Label,
		Category:     c.Category,
		ContactEmail: c.ContactEmail,
		Ratio:        c.Ratio,
		Limit:        c.Limit,
		Checksum:     c.Checksum,
		Score:        c.Score,
		Attempts:     c.Attempts,
		Visible:      c.Visible,
		Status:       c.Status,
	}
}

func (c *ChargebackClaim) GroupKey() string {
	return text.Normalize(c.Category)
}

// NewChargebackClaim starts a chargeback claim in status new.
func NewChargebackClaim(code string, label string) *ChargebackClaim {
	return &ChargebackClaim{
		Code:         code,
		Label:        label,
		Category:     "",
		ContactEmail: "",
		Ratio:        0.0,
		Limit:        0,
		Checksum:     "",
		Score:        0.0,
		Attempts:     0,
		Visible:      false,
		Status:       ChargebackClaimStatusNew,
	}
}

// ChargebackClaimRule is a rule a chargeback claim must pass. Check returns its problems, or none.
type ChargebackClaimRule interface {
	Check(item *ChargebackClaim) []string
}

type ChargebackClaimVisibleGuardRule struct {
	Limit float64
}

var _ ChargebackClaimRule = (*ChargebackClaimVisibleGuardRule)(nil)

func (c *ChargebackClaimVisibleGuardRule) Check(item *ChargebackClaim) []string {
	if item.Visible && item.Ratio > c.Limit {
		return []string{fmt.Sprintf("ratio %v exceeds %v while visible", item.Ratio, c.Limit)}
	}
	return []string{}
}

type ChargebackClaimContactEmailLengthRule struct {
	MaxLength int
}

var _ ChargebackClaimRule = (*ChargebackClaimContactEmailLengthRule)(nil)

func (c *ChargebackClaimContactEmailLengthRule) Check(item *ChargebackClaim) []string {
	size := len(item.ContactEmail)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChargebackClaimCategoryLengthRule struct {
	MaxLength int
}

var _ ChargebackClaimRule = (*ChargebackClaimCategoryLengthRule)(nil)

func (c *ChargebackClaimCategoryLengthRule) Check(item *ChargebackClaim) []string {
	size := len(item.Category)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChargebackClaimRequiredCategoryRule struct {
	Message string
}

var _ ChargebackClaimRule = (*ChargebackClaimRequiredCategoryRule)(nil)

func (c *ChargebackClaimRequiredCategoryRule) Check(item *ChargebackClaim) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChargebackClaimAttemptsRangeRule struct {
	Min int
	Max int
}

var _ ChargebackClaimRule = (*ChargebackClaimAttemptsRangeRule)(nil)

func (c *ChargebackClaimAttemptsRangeRule) Check(item *ChargebackClaim) []string {
	value := item.Attempts
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, c.Max))
	}
	return problems
}

// ChargebackClaimValidator runs every rule of a chargeback claim.
type ChargebackClaimValidator struct {
	Rules []ChargebackClaimRule
}

func (c *ChargebackClaimValidator) Validate(item *ChargebackClaim) []string {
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

func (c *ChargebackClaimValidator) RequireValid(item *ChargebackClaim) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChargebackClaimValidator) ValidateAll(items []*ChargebackClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChargebackClaimValidator() *ChargebackClaimValidator {
	return &ChargebackClaimValidator{
		Rules: []ChargebackClaimRule{
			&ChargebackClaimVisibleGuardRule{Limit: 6.3},
			&ChargebackClaimContactEmailLengthRule{MaxLength: 86400},
			&ChargebackClaimCategoryLengthRule{MaxLength: 32},
			&ChargebackClaimRequiredCategoryRule{Message: "chargeback claim needs this field"},
			&ChargebackClaimAttemptsRangeRule{Min: 16, Max: 86400},
		},
	}
}

// ChargebackClaimStore keeps chargeback claims by code.
type ChargebackClaimStore interface {
	Find(code string) (*ChargebackClaim, bool)
	Save(item *ChargebackClaim)
	Remove(code string) bool
	List() []*ChargebackClaim
}

// MemoryChargebackClaimStore keeps records in memory, in the order they were first saved.
type MemoryChargebackClaimStore struct {
	Items map[string]*ChargebackClaim
	Order []string
}

var _ ChargebackClaimStore = (*MemoryChargebackClaimStore)(nil)

func (m *MemoryChargebackClaimStore) Find(code string) (*ChargebackClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChargebackClaimStore) Save(item *ChargebackClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChargebackClaimStore) Remove(code string) bool {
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

func (m *MemoryChargebackClaimStore) List() []*ChargebackClaim {
	out := []*ChargebackClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChargebackClaimStore() ChargebackClaimStore {
	return &MemoryChargebackClaimStore{Items: map[string]*ChargebackClaim{}, Order: []string{}}
}

// CachedChargebackClaimStore serves reads from a short-lived cache in front of another store.
type CachedChargebackClaimStore struct {
	Inner  ChargebackClaimStore
	Cache  *cache.TTLCache[*ChargebackClaim]
	Hits   int
	Misses int
}

var _ ChargebackClaimStore = (*CachedChargebackClaimStore)(nil)

func (c *CachedChargebackClaimStore) Find(code string) (*ChargebackClaim, bool) {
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

func (c *CachedChargebackClaimStore) Save(item *ChargebackClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChargebackClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChargebackClaimStore) List() []*ChargebackClaim {
	return c.Inner.List()
}

func NewCachedChargebackClaimStore(inner ChargebackClaimStore, ttl int, clockValue clock.Clock) ChargebackClaimStore {
	return &CachedChargebackClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChargebackClaim](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChargebackClaimQuery selects chargeback claims. Empty fields match all.
type ChargebackClaimQuery struct {
	Category string
	MinScore float64
	Statuses []string
	Limit    int
}

func (c *ChargebackClaimQuery) Matches(item *ChargebackClaim) bool {
	if c.Category != "" && text.Normalize(item.Category) != text.Normalize(c.Category) {
		return false
	}
	if item.Score < c.MinScore {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChargebackClaimQuery) Apply(items []*ChargebackClaim) []*ChargebackClaim {
	matched := collections.Filter(items, func(candidate *ChargebackClaim) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChargebackClaims(store ChargebackClaimStore, query *ChargebackClaimQuery) []*ChargebackClaim {
	return query.Apply(store.List())
}

// ChargebackClaimFactor is one step of the chargeback claim calculation.
type ChargebackClaimFactor interface {
	Describe() string
	Adjust(item *ChargebackClaim, value float64) float64
}

type TieredChargebackClaimAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ChargebackClaimFactor = (*TieredChargebackClaimAdjuster)(nil)

func (tcca *TieredChargebackClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcca.Bounds))
}

func (tcca *TieredChargebackClaimAdjuster) Adjust(item *ChargebackClaim, value float64) float64 {
	for index := range len(tcca.Bounds) {
		if value <= tcca.Bounds[index] && index < len(tcca.Rates) {
			return value * tcca.Rates[index]
		}
	}
	return value
}

type CapChargebackClaimAdjuster struct {
	Cap float64
}

var _ ChargebackClaimFactor = (*CapChargebackClaimAdjuster)(nil)

func (c *CapChargebackClaimAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapChargebackClaimAdjuster) Adjust(item *ChargebackClaim, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingChargebackClaimAdjuster struct {
	Step float64
}

var _ ChargebackClaimFactor = (*RoundingChargebackClaimAdjuster)(nil)

func (r *RoundingChargebackClaimAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChargebackClaimAdjuster) Adjust(item *ChargebackClaim, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumChargebackClaimAdjuster struct {
	Minimum float64
}

var _ ChargebackClaimFactor = (*MinimumChargebackClaimAdjuster)(nil)

func (m *MinimumChargebackClaimAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumChargebackClaimAdjuster) Adjust(item *ChargebackClaim, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ChargebackClaimEngine runs the chargeback claim steps in order and keeps a trace of each.
type ChargebackClaimEngine struct {
	Steps   []ChargebackClaimFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChargebackClaimEngine) Evaluate(item *ChargebackClaim) float64 {
	current := item.NetVolume()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ChargebackClaimEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChargebackClaimEngine) EvaluateAll(items []*ChargebackClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultChargebackClaimEngine() *ChargebackClaimEngine {
	return &ChargebackClaimEngine{
		Steps: []ChargebackClaimFactor{
			&TieredChargebackClaimAdjuster{Bounds: []float64{518.0, 6232.0}, Rates: []float64{0.91, 1.1}},
			&CapChargebackClaimAdjuster{Cap: 7856.0},
			&RoundingChargebackClaimAdjuster{Step: 0.05},
			&MinimumChargebackClaimAdjuster{Minimum: 8.4},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 25409.1,
	}
}

// ChargebackClaimView how screens and exports show a chargeback claim.
type ChargebackClaimView struct {
	Code         string
	Label        string
	Category     string
	ContactEmail string
	Ratio        string
	Limit        string
	Checksum     string
	Score        string
	Attempts     string
	Visible      string
	StatusLabel  string
}

func ToChargebackClaimView(item *ChargebackClaim) *ChargebackClaimView {
	return &ChargebackClaimView{
		Code:         text.Truncate(item.Code, 64),
		Label:        item.Label,
		Category:     item.Category,
		ContactEmail: item.ContactEmail,
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Limit:        strconv.Itoa(item.Limit),
		Checksum:     text.Truncate(item.Checksum, 120),
		Score:        strconv.FormatFloat(item.Score, 'f', 2, 64),
		Attempts:     strconv.Itoa(item.Attempts),
		Visible:      fmt.Sprintf("%v", item.Visible),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToChargebackClaimViews(items []*ChargebackClaim) []*ChargebackClaimView {
	views := []*ChargebackClaimView{}
	for _, item := range items {
		views = append(views, ToChargebackClaimView(item))
	}
	return views
}

func SumChargebackClaimView(view *ChargebackClaimView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedRatio + float64(parsedLimit) + parsedScore, nil
}

func ChargebackClaimWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.58
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeChargebackClaimLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
