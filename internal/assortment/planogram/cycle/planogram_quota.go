package cycle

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PlanogramQuotaStatus where a planogram quota is in its life cycle.
type PlanogramQuotaStatus string

const (
	PlanogramQuotaStatusProposed  PlanogramQuotaStatus = "proposed"
	PlanogramQuotaStatusApproved  PlanogramQuotaStatus = "approved"
	PlanogramQuotaStatusRejected  PlanogramQuotaStatus = "rejected"
	PlanogramQuotaStatusWithdrawn PlanogramQuotaStatus = "withdrawn"
)

// PlanogramQuota is one planogram quota, with what the planners need to act on it.
type PlanogramQuota struct {
	Code       string
	Label      string
	Source     string
	CreatedAt  int
	UnitPrice  float64
	ShelfCode  string
	VendorID   string
	FloorValue float64
	Revision   int
	Priority   int
	Status     PlanogramQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PlanogramQuota) IsTerminal() bool {
	switch p.Status {
	case PlanogramQuotaStatusWithdrawn:
		return true
	}
	return false
}

func (p *PlanogramQuota) CanMoveTo(next PlanogramQuotaStatus) bool {
	switch p.Status {
	case PlanogramQuotaStatusProposed:
		return next == PlanogramQuotaStatusApproved || next == PlanogramQuotaStatusWithdrawn
	case PlanogramQuotaStatusApproved:
		switch next {
		case PlanogramQuotaStatusRejected, PlanogramQuotaStatusWithdrawn:
			return true
		}
		return false
	case PlanogramQuotaStatusRejected:
		return next == PlanogramQuotaStatusWithdrawn
	}
	return false
}

func (p *PlanogramQuota) MoveTo(next PlanogramQuotaStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("planogram quota %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.CreatedAt = int(time.Now().Unix())
	p.Revision += 1
	return nil
}

func (p *PlanogramQuota) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "planogram quota", p.Code)
}

func (p *PlanogramQuota) EffectiveValue() float64 {
	return math.Round((p.UnitPrice+float64(p.CreatedAt))*100) / 100
}

func (p *PlanogramQuota) Copy() *PlanogramQuota {
	return &PlanogramQuota{
		Code:       p.Code,
		Label:      p.Label,
		Source:     p.Source,
		CreatedAt:  p.CreatedAt,
		UnitPrice:  p.UnitPrice,
		ShelfCode:  p.ShelfCode,
		VendorID:   p.VendorID,
		FloorValue: p.FloorValue,
		Revision:   p.Revision,
		Priority:   p.Priority,
		Status:     p.Status,
	}
}

func (p *PlanogramQuota) GroupKey() string {
	return text.Normalize(p.Source)
}

// NewPlanogramQuota starts a planogram quota in status proposed.
func NewPlanogramQuota(code string, label string) *PlanogramQuota {
	return &PlanogramQuota{
		Code:       code,
		Label:      label,
		Source:     "",
		CreatedAt:  0,
		UnitPrice:  0.0,
		ShelfCode:  "",
		VendorID:   "",
		FloorValue: 0.0,
		Revision:   0,
		Priority:   0,
		Status:     PlanogramQuotaStatusProposed,
	}
}

// PlanogramQuotaRule is a rule a planogram quota must pass. Check returns its problems, or none.
type PlanogramQuotaRule interface {
	Check(item *PlanogramQuota) []string
}

type PlanogramQuotaSourceLengthRule struct {
	MaxLength int
}

var _ PlanogramQuotaRule = (*PlanogramQuotaSourceLengthRule)(nil)

func (p *PlanogramQuotaSourceLengthRule) Check(item *PlanogramQuota) []string {
	size := len(item.Source)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PlanogramQuotaCodePrefixRule struct {
	Prefix string
}

var _ PlanogramQuotaRule = (*PlanogramQuotaCodePrefixRule)(nil)

func (p *PlanogramQuotaCodePrefixRule) Check(item *PlanogramQuota) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PlanogramQuotaRequiredLabelRule struct {
	Message string
}

var _ PlanogramQuotaRule = (*PlanogramQuotaRequiredLabelRule)(nil)

func (p *PlanogramQuotaRequiredLabelRule) Check(item *PlanogramQuota) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PlanogramQuotaValidator runs every rule of a planogram quota.
type PlanogramQuotaValidator struct {
	Rules []PlanogramQuotaRule
}

func (p *PlanogramQuotaValidator) Validate(item *PlanogramQuota) []string {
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

func (p *PlanogramQuotaValidator) RequireValid(item *PlanogramQuota) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PlanogramQuotaValidator) ValidateAll(items []*PlanogramQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPlanogramQuotaValidator() *PlanogramQuotaValidator {
	return &PlanogramQuotaValidator{
		Rules: []PlanogramQuotaRule{
			&PlanogramQuotaSourceLengthRule{MaxLength: 64},
			&PlanogramQuotaCodePrefixRule{Prefix: "REF"},
			&PlanogramQuotaRequiredLabelRule{Message: "planogram quota needs this field"},
		},
	}
}

// PlanogramQuotaStore keeps planogram quotas by code.
type PlanogramQuotaStore interface {
	Find(code string) (*PlanogramQuota, bool)
	Save(item *PlanogramQuota)
	Remove(code string) bool
	List() []*PlanogramQuota
}

// MemoryPlanogramQuotaStore keeps records in memory, in the order they were first saved.
type MemoryPlanogramQuotaStore struct {
	Items map[string]*PlanogramQuota
	Order []string
}

var _ PlanogramQuotaStore = (*MemoryPlanogramQuotaStore)(nil)

func (m *MemoryPlanogramQuotaStore) Find(code string) (*PlanogramQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPlanogramQuotaStore) Save(item *PlanogramQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPlanogramQuotaStore) Remove(code string) bool {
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

func (m *MemoryPlanogramQuotaStore) List() []*PlanogramQuota {
	out := []*PlanogramQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPlanogramQuotaStore() PlanogramQuotaStore {
	return &MemoryPlanogramQuotaStore{Items: map[string]*PlanogramQuota{}, Order: []string{}}
}

// CachedPlanogramQuotaStore serves reads from a short-lived cache in front of another store.
type CachedPlanogramQuotaStore struct {
	Inner  PlanogramQuotaStore
	Cache  *cache.TTLCache[*PlanogramQuota]
	Hits   int
	Misses int
}

var _ PlanogramQuotaStore = (*CachedPlanogramQuotaStore)(nil)

func (c *CachedPlanogramQuotaStore) Find(code string) (*PlanogramQuota, bool) {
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

func (c *CachedPlanogramQuotaStore) Save(item *PlanogramQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPlanogramQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPlanogramQuotaStore) List() []*PlanogramQuota {
	return c.Inner.List()
}

func NewCachedPlanogramQuotaStore(inner PlanogramQuotaStore, ttl int, clockValue clock.Clock) PlanogramQuotaStore {
	return &CachedPlanogramQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PlanogramQuota](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PlanogramQuotaQuery selects planogram quotas. Empty fields match all.
type PlanogramQuotaQuery struct {
	Source        string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (p *PlanogramQuotaQuery) Matches(item *PlanogramQuota) bool {
	if p.Source != "" && text.Normalize(item.Source) != text.Normalize(p.Source) {
		return false
	}
	if item.FloorValue < p.MinFloorValue {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PlanogramQuotaQuery) Apply(items []*PlanogramQuota) []*PlanogramQuota {
	matched := collections.Filter(items, func(candidate *PlanogramQuota) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPlanogramQuotas(store PlanogramQuotaStore, query *PlanogramQuotaQuery) []*PlanogramQuota {
	return query.Apply(store.List())
}

// PlanogramQuotaAdjuster is one step of the planogram quota calculation.
type PlanogramQuotaAdjuster interface {
	Describe() string
	Adjust(item *PlanogramQuota, value float64) float64
}

type SourcePlanogramQuotaAdjuster struct {
	Factors map[string]float64
}

var _ PlanogramQuotaAdjuster = (*SourcePlanogramQuotaAdjuster)(nil)

func (s *SourcePlanogramQuotaAdjuster) Describe() string {
	return "by source"
}

func (s *SourcePlanogramQuotaAdjuster) Adjust(item *PlanogramQuota, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumPlanogramQuotaAdjuster struct {
	Minimum float64
}

var _ PlanogramQuotaAdjuster = (*MinimumPlanogramQuotaAdjuster)(nil)

func (m *MinimumPlanogramQuotaAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPlanogramQuotaAdjuster) Adjust(item *PlanogramQuota, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingPlanogramQuotaAdjuster struct {
	Step float64
}

var _ PlanogramQuotaAdjuster = (*RoundingPlanogramQuotaAdjuster)(nil)

func (r *RoundingPlanogramQuotaAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPlanogramQuotaAdjuster) Adjust(item *PlanogramQuota, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PlanogramQuotaRevisionOffsetAdjuster struct {
	Weight float64
}

var _ PlanogramQuotaAdjuster = (*PlanogramQuotaRevisionOffsetAdjuster)(nil)

func (p *PlanogramQuotaRevisionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus revision times %v", p.Weight)
}

func (p *PlanogramQuotaRevisionOffsetAdjuster) Adjust(item *PlanogramQuota, value float64) float64 {
	return value + float64(item.Revision)*p.Weight
}

// PlanogramQuotaEngine runs the planogram quota steps in order and keeps a trace of each.
type PlanogramQuotaEngine struct {
	Steps   []PlanogramQuotaAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PlanogramQuotaEngine) Compute(item *PlanogramQuota) float64 {
	current := item.EffectiveValue()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PlanogramQuotaEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PlanogramQuotaEngine) EvaluateAll(items []*PlanogramQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPlanogramQuotaEngine() *PlanogramQuotaEngine {
	return &PlanogramQuotaEngine{
		Steps: []PlanogramQuotaAdjuster{
			&SourcePlanogramQuotaAdjuster{Factors: map[string]float64{"west": 0.97}},
			&MinimumPlanogramQuotaAdjuster{Minimum: 39.0},
			&RoundingPlanogramQuotaAdjuster{Step: 0.05},
			&PlanogramQuotaRevisionOffsetAdjuster{Weight: 1.41},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 60403.8,
	}
}

// PlanogramQuotaView how screens and exports show a planogram quota.
type PlanogramQuotaView struct {
	Code         string
	Label        string
	Source       string
	CreatedAt    string
	UnitPrice    string
	ShelfCode    string
	VendorIDText string
	FloorValue   string
	RevisionText string
	Priority     string
	StatusLabel  string
}

func ToPlanogramQuotaView(item *PlanogramQuota) *PlanogramQuotaView {
	return &PlanogramQuotaView{
		Code:         item.Code,
		Label:        item.Label,
		Source:       item.Source,
		CreatedAt:    strconv.Itoa(item.CreatedAt),
		UnitPrice:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		ShelfCode:    text.Truncate(item.ShelfCode, 80),
		VendorIDText: item.VendorID,
		FloorValue:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		RevisionText: strconv.Itoa(item.Revision),
		Priority:     strconv.Itoa(item.Priority),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPlanogramQuotaViews(items []*PlanogramQuota) []*PlanogramQuotaView {
	views := []*PlanogramQuotaView{}
	for _, item := range items {
		views = append(views, ToPlanogramQuotaView(item))
	}
	return views
}

func SumPlanogramQuotaView(view *PlanogramQuotaView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return float64(parsedCreatedAt) + parsedUnitPrice + parsedFloorValue, nil
}

// PlanogramQuotaReport totals of planogram quotas by source.
type PlanogramQuotaReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PlanogramQuotaReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PlanogramQuotaReport) Render() string {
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

func BuildPlanogramQuotaReport(title string, items []*PlanogramQuota, clockValue clock.Clock) *PlanogramQuotaReport {
	groups := collections.GroupBy(items, func(entry *PlanogramQuota) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PlanogramQuota) float64 { return entry.EffectiveValue() })*100) / 100
		counts[key] = len(members)
	}
	return &PlanogramQuotaReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// PlanogramQuotaCoordinator moves planogram quotas through their life cycle and keeps a journal of what it
// did.
type PlanogramQuotaCoordinator struct {
	Store     PlanogramQuotaStore
	Validator *PlanogramQuotaValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PlanogramQuotaEngine
}

func (p *PlanogramQuotaCoordinator) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PlanogramQuotaCoordinator) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("planogram quota %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PlanogramQuotaStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (p *PlanogramQuotaCoordinator) Settle(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("planogram quota %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PlanogramQuotaStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (p *PlanogramQuotaCoordinator) Score(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("planogram quota %v not found", code)
	}
	result := p.Engine.Compute(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PlanogramQuotaCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPlanogramQuotaCoordinator(store PlanogramQuotaStore, clockValue clock.Clock) *PlanogramQuotaCoordinator {
	return &PlanogramQuotaCoordinator{
		Store:     store,
		Validator: DefaultPlanogramQuotaValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPlanogramQuotaEngine(),
	}
}

// ClassifyPlanogramQuota names the band a planogram quota score falls in.
func ClassifyPlanogramQuota(score float64) string {
	if score < 1.2 {
		return "critical"
	}
	if score < 42.4 {
		return "elevated"
	}
	if score < 63.4 {
		return "medium"
	}
	if score < 95.9 {
		return "low"
	}
	return "minimal"
}

func PlanogramQuotaSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

func PlanogramQuotaBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
