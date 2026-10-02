// Package claim holds the price zone claim records of pricingops's price zone work, and the rules, stores,
// and calculations around them.
package claim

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceZoneClaimStatus where a price zone claim is in its life cycle.
type PriceZoneClaimStatus string

const (
	PriceZoneClaimStatusOpen     PriceZoneClaimStatus = "open"
	PriceZoneClaimStatusInReview PriceZoneClaimStatus = "in_review"
	PriceZoneClaimStatusResolved PriceZoneClaimStatus = "resolved"
	PriceZoneClaimStatusReopened PriceZoneClaimStatus = "reopened"
	PriceZoneClaimStatusArchived PriceZoneClaimStatus = "archived"
)

// PriceZoneClaim is a price zone claim as the price zone team keeps it.
type PriceZoneClaim struct {
	Code     string
	Label    string
	Attempts int
	Brand    string
	Maximum  float64
	VendorID string
	Status   PriceZoneClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceZoneClaim) IsTerminal() bool {
	switch p.Status {
	case PriceZoneClaimStatusArchived:
		return true
	}
	return false
}

func (p *PriceZoneClaim) CanMoveTo(next PriceZoneClaimStatus) bool {
	switch p.Status {
	case PriceZoneClaimStatusOpen:
		switch next {
		case PriceZoneClaimStatusReopened:
			return true
		}
		return false
	case PriceZoneClaimStatusInReview:
		switch next {
		case PriceZoneClaimStatusResolved, PriceZoneClaimStatusReopened:
			return true
		}
		return false
	case PriceZoneClaimStatusResolved:
		switch next {
		case PriceZoneClaimStatusArchived:
			return true
		}
		return false
	case PriceZoneClaimStatusReopened:
		switch next {
		case PriceZoneClaimStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (p *PriceZoneClaim) MoveTo(next PriceZoneClaimStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price zone claim %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceZoneClaim) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Label)
}

func (p *PriceZoneClaim) NetVolume() float64 {
	return math.Round((p.Maximum-float64(p.Attempts))*100) / 100
}

func (p *PriceZoneClaim) Copy() *PriceZoneClaim {
	return &PriceZoneClaim{
		Code:     p.Code,
		Label:    p.Label,
		Attempts: p.Attempts,
		Brand:    p.Brand,
		Maximum:  p.Maximum,
		VendorID: p.VendorID,
		Status:   p.Status,
	}
}

func (p *PriceZoneClaim) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPriceZoneClaim starts a price zone claim in status open.
func NewPriceZoneClaim(code string, label string) *PriceZoneClaim {
	return &PriceZoneClaim{
		Code:     code,
		Label:    label,
		Attempts: 0,
		Brand:    "",
		Maximum:  0.0,
		VendorID: "",
		Status:   PriceZoneClaimStatusOpen,
	}
}

// PriceZoneClaimRule is a rule a price zone claim must pass. Check returns its problems, or none.
type PriceZoneClaimRule interface {
	Check(item *PriceZoneClaim) []string
}

type PriceZoneClaimRequiredVendorIDRule struct {
	Message string
}

var _ PriceZoneClaimRule = (*PriceZoneClaimRequiredVendorIDRule)(nil)

func (p *PriceZoneClaimRequiredVendorIDRule) Check(item *PriceZoneClaim) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceZoneClaimMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ PriceZoneClaimRule = (*PriceZoneClaimMaximumRangeRule)(nil)

func (p *PriceZoneClaimMaximumRangeRule) Check(item *PriceZoneClaim) []string {
	value := item.Maximum
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("maximum %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("maximum %v is above %v", value, p.Max))
	}
	return problems
}

type PriceZoneClaimRequiredLabelRule struct {
	Message string
}

var _ PriceZoneClaimRule = (*PriceZoneClaimRequiredLabelRule)(nil)

func (p *PriceZoneClaimRequiredLabelRule) Check(item *PriceZoneClaim) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PriceZoneClaimValidator runs every rule of a price zone claim.
type PriceZoneClaimValidator struct {
	Rules []PriceZoneClaimRule
}

func (p *PriceZoneClaimValidator) Validate(item *PriceZoneClaim) []string {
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

func (p *PriceZoneClaimValidator) RequireValid(item *PriceZoneClaim) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceZoneClaimValidator) ValidateAll(items []*PriceZoneClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceZoneClaimValidator() *PriceZoneClaimValidator {
	return &PriceZoneClaimValidator{
		Rules: []PriceZoneClaimRule{
			&PriceZoneClaimRequiredVendorIDRule{Message: "price zone claim needs a value"},
			&PriceZoneClaimMaximumRangeRule{Min: 6.7, Max: 3086.6},
			&PriceZoneClaimRequiredLabelRule{Message: "price zone claim needs this field"},
		},
	}
}

// PriceZoneClaimStore keeps price zone claims by code.
type PriceZoneClaimStore interface {
	Find(code string) (*PriceZoneClaim, bool)
	Save(item *PriceZoneClaim)
	Remove(code string) bool
	List() []*PriceZoneClaim
}

// MemoryPriceZoneClaimStore keeps records in memory, in the order they were first saved.
type MemoryPriceZoneClaimStore struct {
	Items map[string]*PriceZoneClaim
	Order []string
}

var _ PriceZoneClaimStore = (*MemoryPriceZoneClaimStore)(nil)

func (m *MemoryPriceZoneClaimStore) Find(code string) (*PriceZoneClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceZoneClaimStore) Save(item *PriceZoneClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceZoneClaimStore) Remove(code string) bool {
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

func (m *MemoryPriceZoneClaimStore) List() []*PriceZoneClaim {
	out := []*PriceZoneClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceZoneClaimStore() PriceZoneClaimStore {
	return &MemoryPriceZoneClaimStore{Items: map[string]*PriceZoneClaim{}, Order: []string{}}
}

// CachedPriceZoneClaimStore serves reads from a short-lived cache in front of another store.
type CachedPriceZoneClaimStore struct {
	Inner  PriceZoneClaimStore
	Cache  *cache.TTLCache[*PriceZoneClaim]
	Hits   int
	Misses int
}

var _ PriceZoneClaimStore = (*CachedPriceZoneClaimStore)(nil)

func (c *CachedPriceZoneClaimStore) Find(code string) (*PriceZoneClaim, bool) {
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

func (c *CachedPriceZoneClaimStore) Save(item *PriceZoneClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceZoneClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceZoneClaimStore) List() []*PriceZoneClaim {
	return c.Inner.List()
}

func NewCachedPriceZoneClaimStore(inner PriceZoneClaimStore, ttl int, clockValue clock.Clock) PriceZoneClaimStore {
	return &CachedPriceZoneClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceZoneClaim](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceZoneClaimQuery selects price zone claims. Empty fields match all.
type PriceZoneClaimQuery struct {
	Label       string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (p *PriceZoneClaimQuery) Matches(item *PriceZoneClaim) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.Attempts < p.MinAttempts {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceZoneClaimQuery) Apply(items []*PriceZoneClaim) []*PriceZoneClaim {
	matched := collections.Filter(items, func(candidate *PriceZoneClaim) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceZoneClaims(store PriceZoneClaimStore, query *PriceZoneClaimQuery) []*PriceZoneClaim {
	return query.Apply(store.List())
}

// PriceZoneClaimAdjuster is one step of the price zone claim calculation.
type PriceZoneClaimAdjuster interface {
	Describe() string
	Adjust(item *PriceZoneClaim, value float64) float64
}

type CapPriceZoneClaimAdjuster struct {
	Cap float64
}

var _ PriceZoneClaimAdjuster = (*CapPriceZoneClaimAdjuster)(nil)

func (c *CapPriceZoneClaimAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPriceZoneClaimAdjuster) Adjust(item *PriceZoneClaim, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingPriceZoneClaimAdjuster struct {
	Step float64
}

var _ PriceZoneClaimAdjuster = (*RoundingPriceZoneClaimAdjuster)(nil)

func (r *RoundingPriceZoneClaimAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPriceZoneClaimAdjuster) Adjust(item *PriceZoneClaim, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PriceZoneClaimAttemptsOffsetAdjuster struct {
	Weight float64
}

var _ PriceZoneClaimAdjuster = (*PriceZoneClaimAttemptsOffsetAdjuster)(nil)

func (p *PriceZoneClaimAttemptsOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus attempts times %v", p.Weight)
}

func (p *PriceZoneClaimAttemptsOffsetAdjuster) Adjust(item *PriceZoneClaim, value float64) float64 {
	return value + float64(item.Attempts)*p.Weight
}

type FlaggedPriceZoneClaimAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PriceZoneClaimAdjuster = (*FlaggedPriceZoneClaimAdjuster)(nil)

func (f *FlaggedPriceZoneClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPriceZoneClaimAdjuster) Adjust(item *PriceZoneClaim, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// PriceZoneClaimEngine runs the price zone claim steps in order and keeps a trace of each.
type PriceZoneClaimEngine struct {
	Steps   []PriceZoneClaimAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceZoneClaimEngine) Price(item *PriceZoneClaim) float64 {
	current := item.NetVolume()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PriceZoneClaimEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceZoneClaimEngine) EvaluateAll(items []*PriceZoneClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPriceZoneClaimEngine(flagsValue *flags.Registry) *PriceZoneClaimEngine {
	return &PriceZoneClaimEngine{
		Steps: []PriceZoneClaimAdjuster{
			&CapPriceZoneClaimAdjuster{Cap: 47910.0},
			&RoundingPriceZoneClaimAdjuster{Step: 0.05},
			&PriceZoneClaimAttemptsOffsetAdjuster{Weight: 1.13},
			&FlaggedPriceZoneClaimAdjuster{Flags: flagsValue, Flag: "price-zone-claim-default", Percent: -3.0},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 80792.3,
	}
}

// PriceZoneClaimView how screens and exports show a price zone claim.
type PriceZoneClaimView struct {
	Code         string
	Label        string
	AttemptsText string
	Brand        string
	Maximum      string
	VendorID     string
	StatusLabel  string
}

func ToPriceZoneClaimView(item *PriceZoneClaim) *PriceZoneClaimView {
	return &PriceZoneClaimView{
		Code:         item.Code,
		Label:        item.Label,
		AttemptsText: strconv.Itoa(item.Attempts),
		Brand:        item.Brand,
		Maximum:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		VendorID:     item.VendorID,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPriceZoneClaimViews(items []*PriceZoneClaim) []*PriceZoneClaimView {
	views := []*PriceZoneClaimView{}
	for _, item := range items {
		views = append(views, ToPriceZoneClaimView(item))
	}
	return views
}

func SumPriceZoneClaimView(view *PriceZoneClaimView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return float64(parsedAttempts) + parsedMaximum, nil
}

// PriceZoneClaimReport totals of price zone claims by label.
type PriceZoneClaimReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PriceZoneClaimReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PriceZoneClaimReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"label", "count", "total", "share"})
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

func BuildPriceZoneClaimReport(title string, items []*PriceZoneClaim, clockValue clock.Clock) *PriceZoneClaimReport {
	groups := collections.GroupBy(items, func(entry *PriceZoneClaim) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PriceZoneClaim) float64 { return entry.NetVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &PriceZoneClaimReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyPriceZoneClaim names the band a price zone claim score falls in.
func ClassifyPriceZoneClaim(score float64) string {
	if score < 18.2 {
		return "medium"
	}
	if score < 26.3 {
		return "minimal"
	}
	if score < 58.8 {
		return "low"
	}
	return "ok"
}

func PriceZoneClaimWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.16
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// PriceZoneClaimBudgetFit counts how many amounts fit in a budget of 30088.0, in order.
func PriceZoneClaimBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 30088.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PriceZoneClaimBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
