package facingbudget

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

// PendingFacingTemplateStatus where a pending facing template is in its life cycle.
type PendingFacingTemplateStatus string

const (
	PendingFacingTemplateStatusCreated   PendingFacingTemplateStatus = "created"
	PendingFacingTemplateStatusValidated PendingFacingTemplateStatus = "validated"
	PendingFacingTemplateStatusPublished PendingFacingTemplateStatus = "published"
	PendingFacingTemplateStatusRetired   PendingFacingTemplateStatus = "retired"
)

// PendingFacingTemplate is a pending facing template as the facing team keeps it.
type PendingFacingTemplate struct {
	Code        string
	Label       string
	SKU         string
	ExternalRef string
	ListPrice   float64
	Visible     bool
	Status      PendingFacingTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingFacingTemplate) IsTerminal() bool {
	switch p.Status {
	case PendingFacingTemplateStatusRetired:
		return true
	}
	return false
}

func (p *PendingFacingTemplate) CanMoveTo(next PendingFacingTemplateStatus) bool {
	switch p.Status {
	case PendingFacingTemplateStatusCreated:
		switch next {
		case PendingFacingTemplateStatusValidated, PendingFacingTemplateStatusRetired:
			return true
		}
		return false
	case PendingFacingTemplateStatusValidated:
		switch next {
		case PendingFacingTemplateStatusPublished, PendingFacingTemplateStatusRetired:
			return true
		}
		return false
	case PendingFacingTemplateStatusPublished:
		return next == PendingFacingTemplateStatusRetired
	}
	return false
}

func (p *PendingFacingTemplate) MoveTo(next PendingFacingTemplateStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending facing template %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingFacingTemplate) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Label)
}

func (p *PendingFacingTemplate) MeasuredValue() float64 {
	return p.ListPrice
}

func (p *PendingFacingTemplate) Copy() *PendingFacingTemplate {
	return &PendingFacingTemplate{
		Code:        p.Code,
		Label:       p.Label,
		SKU:         p.SKU,
		ExternalRef: p.ExternalRef,
		ListPrice:   p.ListPrice,
		Visible:     p.Visible,
		Status:      p.Status,
	}
}

func (p *PendingFacingTemplate) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPendingFacingTemplate starts a pending facing template in status created.
func NewPendingFacingTemplate(code string, label string) *PendingFacingTemplate {
	return &PendingFacingTemplate{
		Code:        code,
		Label:       label,
		SKU:         "",
		ExternalRef: "",
		ListPrice:   0.0,
		Visible:     false,
		Status:      PendingFacingTemplateStatusCreated,
	}
}

// PendingFacingTemplateRule is a rule a pending facing template must pass. Check returns its problems, or
// none.
type PendingFacingTemplateRule interface {
	Check(item *PendingFacingTemplate) []string
}

type PendingFacingTemplateCodePrefixRule struct {
	Prefix string
}

var _ PendingFacingTemplateRule = (*PendingFacingTemplateCodePrefixRule)(nil)

func (p *PendingFacingTemplateCodePrefixRule) Check(item *PendingFacingTemplate) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PendingFacingTemplateExternalRefLengthRule struct {
	MaxLength int
}

var _ PendingFacingTemplateRule = (*PendingFacingTemplateExternalRefLengthRule)(nil)

func (p *PendingFacingTemplateExternalRefLengthRule) Check(item *PendingFacingTemplate) []string {
	size := len(item.ExternalRef)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingFacingTemplateVisibleGuardRule struct {
	Limit float64
}

var _ PendingFacingTemplateRule = (*PendingFacingTemplateVisibleGuardRule)(nil)

func (p *PendingFacingTemplateVisibleGuardRule) Check(item *PendingFacingTemplate) []string {
	if item.Visible && item.ListPrice > p.Limit {
		return []string{fmt.Sprintf("list price %v exceeds %v while visible", item.ListPrice, p.Limit)}
	}
	return []string{}
}

type PendingFacingTemplateLabelLengthRule struct {
	MaxLength int
}

var _ PendingFacingTemplateRule = (*PendingFacingTemplateLabelLengthRule)(nil)

func (p *PendingFacingTemplateLabelLengthRule) Check(item *PendingFacingTemplate) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingFacingTemplateRequiredLabelRule struct {
	Message string
}

var _ PendingFacingTemplateRule = (*PendingFacingTemplateRequiredLabelRule)(nil)

func (p *PendingFacingTemplateRequiredLabelRule) Check(item *PendingFacingTemplate) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingFacingTemplateRequiredCodeRule struct {
	Message string
}

var _ PendingFacingTemplateRule = (*PendingFacingTemplateRequiredCodeRule)(nil)

func (p *PendingFacingTemplateRequiredCodeRule) Check(item *PendingFacingTemplate) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PendingFacingTemplateValidator runs every rule of a pending facing template.
type PendingFacingTemplateValidator struct {
	Rules []PendingFacingTemplateRule
}

func (p *PendingFacingTemplateValidator) Validate(item *PendingFacingTemplate) []string {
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

func (p *PendingFacingTemplateValidator) RequireValid(item *PendingFacingTemplate) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingFacingTemplateValidator) ValidateAll(items []*PendingFacingTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingFacingTemplateValidator() *PendingFacingTemplateValidator {
	return &PendingFacingTemplateValidator{
		Rules: []PendingFacingTemplateRule{
			&PendingFacingTemplateCodePrefixRule{Prefix: "Q"},
			&PendingFacingTemplateExternalRefLengthRule{MaxLength: 64},
			&PendingFacingTemplateVisibleGuardRule{Limit: 5.5},
			&PendingFacingTemplateLabelLengthRule{MaxLength: 80},
			&PendingFacingTemplateRequiredLabelRule{Message: "pending facing template needs an entry"},
			&PendingFacingTemplateRequiredCodeRule{Message: "pending facing template needs an entry"},
		},
	}
}

// PendingFacingTemplateStore keeps pending facing templates by code.
type PendingFacingTemplateStore interface {
	Find(code string) (*PendingFacingTemplate, bool)
	Save(item *PendingFacingTemplate)
	Remove(code string) bool
	List() []*PendingFacingTemplate
}

// MemoryPendingFacingTemplateStore keeps records in memory, in the order they were first saved.
type MemoryPendingFacingTemplateStore struct {
	Items map[string]*PendingFacingTemplate
	Order []string
}

var _ PendingFacingTemplateStore = (*MemoryPendingFacingTemplateStore)(nil)

func (m *MemoryPendingFacingTemplateStore) Find(code string) (*PendingFacingTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingFacingTemplateStore) Save(item *PendingFacingTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingFacingTemplateStore) Remove(code string) bool {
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

func (m *MemoryPendingFacingTemplateStore) List() []*PendingFacingTemplate {
	out := []*PendingFacingTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingFacingTemplateStore() PendingFacingTemplateStore {
	return &MemoryPendingFacingTemplateStore{Items: map[string]*PendingFacingTemplate{}, Order: []string{}}
}

// CachedPendingFacingTemplateStore serves reads from a short-lived cache in front of another store.
type CachedPendingFacingTemplateStore struct {
	Inner  PendingFacingTemplateStore
	Cache  *cache.TTLCache[*PendingFacingTemplate]
	Hits   int
	Misses int
}

var _ PendingFacingTemplateStore = (*CachedPendingFacingTemplateStore)(nil)

func (c *CachedPendingFacingTemplateStore) Find(code string) (*PendingFacingTemplate, bool) {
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

func (c *CachedPendingFacingTemplateStore) Save(item *PendingFacingTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingFacingTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingFacingTemplateStore) List() []*PendingFacingTemplate {
	return c.Inner.List()
}

func NewCachedPendingFacingTemplateStore(inner PendingFacingTemplateStore, ttl int, clockValue clock.Clock) PendingFacingTemplateStore {
	return &CachedPendingFacingTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingFacingTemplate](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingFacingTemplateQuery selects pending facing templates. Empty fields match all.
type PendingFacingTemplateQuery struct {
	Label        string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (p *PendingFacingTemplateQuery) Matches(item *PendingFacingTemplate) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.ListPrice < p.MinListPrice {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingFacingTemplateQuery) Apply(items []*PendingFacingTemplate) []*PendingFacingTemplate {
	matched := collections.Filter(items, func(candidate *PendingFacingTemplate) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingFacingTemplates(store PendingFacingTemplateStore, query *PendingFacingTemplateQuery) []*PendingFacingTemplate {
	return query.Apply(store.List())
}

// PendingFacingTemplateAdjuster is one step of the pending facing template calculation.
type PendingFacingTemplateAdjuster interface {
	Describe() string
	Adjust(item *PendingFacingTemplate, value float64) float64
}

type MinimumPendingFacingTemplateAdjuster struct {
	Minimum float64
}

var _ PendingFacingTemplateAdjuster = (*MinimumPendingFacingTemplateAdjuster)(nil)

func (m *MinimumPendingFacingTemplateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPendingFacingTemplateAdjuster) Adjust(item *PendingFacingTemplate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredPendingFacingTemplateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PendingFacingTemplateAdjuster = (*TieredPendingFacingTemplateAdjuster)(nil)

func (tpfta *TieredPendingFacingTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpfta.Bounds))
}

func (tpfta *TieredPendingFacingTemplateAdjuster) Adjust(item *PendingFacingTemplate, value float64) float64 {
	for index := range len(tpfta.Bounds) {
		if value <= tpfta.Bounds[index] && index < len(tpfta.Rates) {
			return value * tpfta.Rates[index]
		}
	}
	return value
}

type PercentPendingFacingTemplateAdjuster struct {
	Percent float64
}

var _ PendingFacingTemplateAdjuster = (*PercentPendingFacingTemplateAdjuster)(nil)

func (p *PercentPendingFacingTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPendingFacingTemplateAdjuster) Adjust(item *PendingFacingTemplate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type PendingFacingTemplateListPriceOffsetAdjuster struct {
	Weight float64
}

var _ PendingFacingTemplateAdjuster = (*PendingFacingTemplateListPriceOffsetAdjuster)(nil)

func (p *PendingFacingTemplateListPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus list price times %v", p.Weight)
}

func (p *PendingFacingTemplateListPriceOffsetAdjuster) Adjust(item *PendingFacingTemplate, value float64) float64 {
	return value + item.ListPrice*p.Weight
}

// PendingFacingTemplateEngine runs the pending facing template steps in order and keeps a trace of each.
type PendingFacingTemplateEngine struct {
	Steps   []PendingFacingTemplateAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingFacingTemplateEngine) Evaluate(item *PendingFacingTemplate) float64 {
	current := item.MeasuredValue()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PendingFacingTemplateEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingFacingTemplateEngine) EvaluateAll(items []*PendingFacingTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPendingFacingTemplateEngine() *PendingFacingTemplateEngine {
	return &PendingFacingTemplateEngine{
		Steps: []PendingFacingTemplateAdjuster{
			&MinimumPendingFacingTemplateAdjuster{Minimum: 21.3},
			&TieredPendingFacingTemplateAdjuster{
				Bounds: []float64{3131.0, 4341.0},
				Rates:  []float64{1.16, 1.16},
			},
			&PercentPendingFacingTemplateAdjuster{Percent: 24.8},
			&PendingFacingTemplateListPriceOffsetAdjuster{Weight: 0.36},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 60889.0,
	}
}

// PendingFacingTemplateView how screens and exports show a pending facing template.
type PendingFacingTemplateView struct {
	CodeText    string
	Label       string
	SKU         string
	ExternalRef string
	ListPrice   string
	Visible     string
	StatusLabel string
}

func ToPendingFacingTemplateView(item *PendingFacingTemplate) *PendingFacingTemplateView {
	return &PendingFacingTemplateView{
		CodeText:    item.Code,
		Label:       text.Truncate(item.Label, 64),
		SKU:         item.SKU,
		ExternalRef: item.ExternalRef,
		ListPrice:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Visible:     fmt.Sprintf("%v", item.Visible),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPendingFacingTemplateViews(items []*PendingFacingTemplate) []*PendingFacingTemplateView {
	views := []*PendingFacingTemplateView{}
	for _, item := range items {
		views = append(views, ToPendingFacingTemplateView(item))
	}
	return views
}

func SumPendingFacingTemplateView(view *PendingFacingTemplateView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return parsedListPrice, nil
}

// PendingFacingTemplateReport totals of pending facing templates by label.
type PendingFacingTemplateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PendingFacingTemplateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PendingFacingTemplateReport) Render() string {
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

func BuildPendingFacingTemplateReport(title string, items []*PendingFacingTemplate, clockValue clock.Clock) *PendingFacingTemplateReport {
	groups := collections.GroupBy(items, func(entry *PendingFacingTemplate) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PendingFacingTemplate) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &PendingFacingTemplateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizePendingFacingTemplateCode puts a pending facing template code in its canonical PFT- form.
func NormalizePendingFacingTemplateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PFT-") {
		return clean
	}
	return fmt.Sprintf("PFT-%v", strings.ReplaceAll(clean, " ", "-"))
}

// PendingFacingTemplateBudgetFit counts how many amounts fit in a budget of 23025.0, in order.
func PendingFacingTemplateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 23025.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbePendingFacingTemplate runs the default retry policy against a probe that succeeds late.
func ProbePendingFacingTemplate() int {
	policy := retry.DefaultPolicy("pending-facing-template")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
