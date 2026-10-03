package ledger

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

// PriceLadderProposalStatus where a price ladder proposal is in its life cycle.
type PriceLadderProposalStatus string

const (
	PriceLadderProposalStatusOpen     PriceLadderProposalStatus = "open"
	PriceLadderProposalStatusInReview PriceLadderProposalStatus = "in_review"
	PriceLadderProposalStatusResolved PriceLadderProposalStatus = "resolved"
	PriceLadderProposalStatusReopened PriceLadderProposalStatus = "reopened"
	PriceLadderProposalStatusArchived PriceLadderProposalStatus = "archived"
)

// PriceLadderProposal is a price ladder proposal. Its code is unique within a tenant.
type PriceLadderProposal struct {
	Code      string
	Title     string
	Minimum   float64
	Source    string
	Revision  int
	Label     string
	Ratio     float64
	Locale    string
	ExpiresAt int
	PromoCode string
	Status    PriceLadderProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceLadderProposal) IsTerminal() bool {
	switch p.Status {
	case PriceLadderProposalStatusArchived:
		return true
	}
	return false
}

func (p *PriceLadderProposal) CanMoveTo(next PriceLadderProposalStatus) bool {
	switch p.Status {
	case PriceLadderProposalStatusOpen:
		switch next {
		case PriceLadderProposalStatusReopened, PriceLadderProposalStatusArchived:
			return true
		}
		return false
	case PriceLadderProposalStatusInReview:
		switch next {
		case PriceLadderProposalStatusResolved:
			return true
		}
		return false
	case PriceLadderProposalStatusResolved:
		return next == PriceLadderProposalStatusReopened || next == PriceLadderProposalStatusArchived
	case PriceLadderProposalStatusReopened:
		return next == PriceLadderProposalStatusArchived
	}
	return false
}

func (p *PriceLadderProposal) MoveTo(next PriceLadderProposalStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price ladder proposal %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.ExpiresAt = int(time.Now().Unix())
	p.Revision += 1
	return nil
}

func (p *PriceLadderProposal) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Title)
}

func (p *PriceLadderProposal) EffectiveVolume() float64 {
	return math.Round((p.Ratio-p.Minimum)*100) / 100
}

func (p *PriceLadderProposal) Copy() *PriceLadderProposal {
	return &PriceLadderProposal{
		Code:      p.Code,
		Title:     p.Title,
		Minimum:   p.Minimum,
		Source:    p.Source,
		Revision:  p.Revision,
		Label:     p.Label,
		Ratio:     p.Ratio,
		Locale:    p.Locale,
		ExpiresAt: p.ExpiresAt,
		PromoCode: p.PromoCode,
		Status:    p.Status,
	}
}

func (p *PriceLadderProposal) GroupKey() string {
	return text.Normalize(p.Source)
}

// NewPriceLadderProposal starts a price ladder proposal in status open.
func NewPriceLadderProposal(code string, title string) *PriceLadderProposal {
	return &PriceLadderProposal{
		Code:      code,
		Title:     title,
		Minimum:   0.0,
		Source:    "",
		Revision:  0,
		Label:     "",
		Ratio:     0.0,
		Locale:    "",
		ExpiresAt: 0,
		PromoCode: "",
		Status:    PriceLadderProposalStatusOpen,
	}
}

// PriceLadderProposalRule is a rule a price ladder proposal must pass. Check returns its problems, or none.
type PriceLadderProposalRule interface {
	Check(item *PriceLadderProposal) []string
}

type PriceLadderProposalRequiredLabelRule struct {
	Message string
}

var _ PriceLadderProposalRule = (*PriceLadderProposalRequiredLabelRule)(nil)

func (p *PriceLadderProposalRequiredLabelRule) Check(item *PriceLadderProposal) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceLadderProposalRequiredTitleRule struct {
	Message string
}

var _ PriceLadderProposalRule = (*PriceLadderProposalRequiredTitleRule)(nil)

func (p *PriceLadderProposalRequiredTitleRule) Check(item *PriceLadderProposal) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceLadderProposalAllowedLabelRule struct {
	Allowed []string
}

var _ PriceLadderProposalRule = (*PriceLadderProposalAllowedLabelRule)(nil)

func (p *PriceLadderProposalAllowedLabelRule) Check(item *PriceLadderProposal) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is out of range", item.Label)}
	}
	return []string{}
}

type PriceLadderProposalTitleLengthRule struct {
	MaxLength int
}

var _ PriceLadderProposalRule = (*PriceLadderProposalTitleLengthRule)(nil)

func (p *PriceLadderProposalTitleLengthRule) Check(item *PriceLadderProposal) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceLadderProposalRequiredCodeRule struct {
	Message string
}

var _ PriceLadderProposalRule = (*PriceLadderProposalRequiredCodeRule)(nil)

func (p *PriceLadderProposalRequiredCodeRule) Check(item *PriceLadderProposal) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PriceLadderProposalValidator runs every rule of a price ladder proposal.
type PriceLadderProposalValidator struct {
	Rules []PriceLadderProposalRule
}

func (p *PriceLadderProposalValidator) Validate(item *PriceLadderProposal) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PriceLadderProposalValidator) RequireValid(item *PriceLadderProposal) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceLadderProposalValidator) ValidateAll(items []*PriceLadderProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceLadderProposalValidator() *PriceLadderProposalValidator {
	return &PriceLadderProposalValidator{
		Rules: []PriceLadderProposalRule{
			&PriceLadderProposalRequiredLabelRule{Message: "price ladder proposal needs this field"},
			&PriceLadderProposalRequiredTitleRule{Message: "price ladder proposal needs this field"},
			&PriceLadderProposalAllowedLabelRule{Allowed: []string{"seasonal", "lenient", "legacy"}},
			&PriceLadderProposalTitleLengthRule{MaxLength: 64},
			&PriceLadderProposalRequiredCodeRule{Message: "price ladder proposal needs a value"},
		},
	}
}

// PriceLadderProposalStore keeps price ladder proposals by code.
type PriceLadderProposalStore interface {
	Find(code string) (*PriceLadderProposal, bool)
	Save(item *PriceLadderProposal)
	Remove(code string) bool
	List() []*PriceLadderProposal
}

// MemoryPriceLadderProposalStore keeps records in memory, in the order they were first saved.
type MemoryPriceLadderProposalStore struct {
	Items map[string]*PriceLadderProposal
	Order []string
}

var _ PriceLadderProposalStore = (*MemoryPriceLadderProposalStore)(nil)

func (m *MemoryPriceLadderProposalStore) Find(code string) (*PriceLadderProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceLadderProposalStore) Save(item *PriceLadderProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceLadderProposalStore) Remove(code string) bool {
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

func (m *MemoryPriceLadderProposalStore) List() []*PriceLadderProposal {
	out := []*PriceLadderProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceLadderProposalStore() PriceLadderProposalStore {
	return &MemoryPriceLadderProposalStore{Items: map[string]*PriceLadderProposal{}, Order: []string{}}
}

// CachedPriceLadderProposalStore serves reads from a short-lived cache in front of another store.
type CachedPriceLadderProposalStore struct {
	Inner  PriceLadderProposalStore
	Cache  *cache.TTLCache[*PriceLadderProposal]
	Hits   int
	Misses int
}

var _ PriceLadderProposalStore = (*CachedPriceLadderProposalStore)(nil)

func (c *CachedPriceLadderProposalStore) Find(code string) (*PriceLadderProposal, bool) {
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

func (c *CachedPriceLadderProposalStore) Save(item *PriceLadderProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceLadderProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceLadderProposalStore) List() []*PriceLadderProposal {
	return c.Inner.List()
}

func NewCachedPriceLadderProposalStore(inner PriceLadderProposalStore, ttl int, clockValue clock.Clock) PriceLadderProposalStore {
	return &CachedPriceLadderProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceLadderProposal](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceLadderProposalQuery selects price ladder proposals. Empty fields match all.
type PriceLadderProposalQuery struct {
	Source     string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (p *PriceLadderProposalQuery) Matches(item *PriceLadderProposal) bool {
	if p.Source != "" && text.Normalize(item.Source) != text.Normalize(p.Source) {
		return false
	}
	if item.Minimum < p.MinMinimum {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceLadderProposalQuery) Apply(items []*PriceLadderProposal) []*PriceLadderProposal {
	matched := collections.Filter(items, func(candidate *PriceLadderProposal) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceLadderProposals(store PriceLadderProposalStore, query *PriceLadderProposalQuery) []*PriceLadderProposal {
	return query.Apply(store.List())
}

// PriceLadderProposalStep is one step of the price ladder proposal calculation.
type PriceLadderProposalStep interface {
	Describe() string
	Adjust(item *PriceLadderProposal, value float64) float64
}

type TieredPriceLadderProposalAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PriceLadderProposalStep = (*TieredPriceLadderProposalAdjuster)(nil)

func (tplpa *TieredPriceLadderProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tplpa.Bounds))
}

func (tplpa *TieredPriceLadderProposalAdjuster) Adjust(item *PriceLadderProposal, value float64) float64 {
	for index := range len(tplpa.Bounds) {
		if value <= tplpa.Bounds[index] && index < len(tplpa.Rates) {
			return value * tplpa.Rates[index]
		}
	}
	return value
}

type PercentPriceLadderProposalAdjuster struct {
	Percent float64
}

var _ PriceLadderProposalStep = (*PercentPriceLadderProposalAdjuster)(nil)

func (p *PercentPriceLadderProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPriceLadderProposalAdjuster) Adjust(item *PriceLadderProposal, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapPriceLadderProposalAdjuster struct {
	Cap float64
}

var _ PriceLadderProposalStep = (*CapPriceLadderProposalAdjuster)(nil)

func (c *CapPriceLadderProposalAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPriceLadderProposalAdjuster) Adjust(item *PriceLadderProposal, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumPriceLadderProposalAdjuster struct {
	Minimum float64
}

var _ PriceLadderProposalStep = (*MinimumPriceLadderProposalAdjuster)(nil)

func (m *MinimumPriceLadderProposalAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPriceLadderProposalAdjuster) Adjust(item *PriceLadderProposal, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingPriceLadderProposalAdjuster struct {
	Step float64
}

var _ PriceLadderProposalStep = (*RoundingPriceLadderProposalAdjuster)(nil)

func (r *RoundingPriceLadderProposalAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPriceLadderProposalAdjuster) Adjust(item *PriceLadderProposal, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// PriceLadderProposalEngine runs the price ladder proposal steps in order and keeps a trace of each.
type PriceLadderProposalEngine struct {
	Steps   []PriceLadderProposalStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceLadderProposalEngine) Evaluate(item *PriceLadderProposal) float64 {
	current := item.EffectiveVolume()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PriceLadderProposalEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceLadderProposalEngine) EvaluateAll(items []*PriceLadderProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPriceLadderProposalEngine() *PriceLadderProposalEngine {
	return &PriceLadderProposalEngine{
		Steps: []PriceLadderProposalStep{
			&TieredPriceLadderProposalAdjuster{
				Bounds: []float64{1600.0, 4379.0, 7358.0, 8271.0},
				Rates:  []float64{1.13, 1.01, 1.05, 1.0},
			},
			&PercentPriceLadderProposalAdjuster{Percent: 2.3},
			&CapPriceLadderProposalAdjuster{Cap: 26667.0},
			&MinimumPriceLadderProposalAdjuster{Minimum: 23.7},
			&RoundingPriceLadderProposalAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 92023.1,
	}
}

// PriceLadderProposalView how screens and exports show a price ladder proposal.
type PriceLadderProposalView struct {
	Code         string
	Title        string
	Minimum      string
	Source       string
	RevisionText string
	Label        string
	Ratio        string
	Locale       string
	ExpiresAt    string
	PromoCode    string
	StatusLabel  string
}

func ToPriceLadderProposalView(item *PriceLadderProposal) *PriceLadderProposalView {
	return &PriceLadderProposalView{
		Code:         item.Code,
		Title:        item.Title,
		Minimum:      strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Source:       item.Source,
		RevisionText: strconv.Itoa(item.Revision),
		Label:        text.Truncate(item.Label, 120),
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Locale:       item.Locale,
		ExpiresAt:    strconv.Itoa(item.ExpiresAt),
		PromoCode:    text.Truncate(item.PromoCode, 40),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPriceLadderProposalViews(items []*PriceLadderProposal) []*PriceLadderProposalView {
	views := []*PriceLadderProposalView{}
	for _, item := range items {
		views = append(views, ToPriceLadderProposalView(item))
	}
	return views
}

func SumPriceLadderProposalView(view *PriceLadderProposalView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.RevisionText)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return parsedMinimum + float64(parsedRevision) + parsedRatio, nil
}

// PriceLadderProposalReport totals of price ladder proposals by source.
type PriceLadderProposalReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PriceLadderProposalReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PriceLadderProposalReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"source", "count", "total", "share"})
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

func BuildPriceLadderProposalReport(title string, items []*PriceLadderProposal, clockValue clock.Clock) *PriceLadderProposalReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveVolume()
		counts[key] += 1
	}
	return &PriceLadderProposalReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbePriceLadderProposal runs the default retry policy against a probe that succeeds late.
func ProbePriceLadderProposal() int {
	policy := retry.DefaultPolicy("price-ladder-proposal")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PriceLadderProposalSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

// ClassifyPriceLadderProposal names the band a price ladder proposal score falls in.
func ClassifyPriceLadderProposal(score float64) string {
	if score < 61.6 {
		return "high"
	}
	if score < 63.7 {
		return "critical"
	}
	if score < 76.1 {
		return "ok"
	}
	return "minimal"
}
