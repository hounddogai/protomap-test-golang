package allocation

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

// PrimaryCurbsideAllocationStatus where a primary curbside allocation is in its life cycle.
type PrimaryCurbsideAllocationStatus string

const (
	PrimaryCurbsideAllocationStatusPlanned    PrimaryCurbsideAllocationStatus = "planned"
	PrimaryCurbsideAllocationStatusScheduled  PrimaryCurbsideAllocationStatus = "scheduled"
	PrimaryCurbsideAllocationStatusInProgress PrimaryCurbsideAllocationStatus = "in_progress"
	PrimaryCurbsideAllocationStatusCompleted  PrimaryCurbsideAllocationStatus = "completed"
	PrimaryCurbsideAllocationStatusCancelled  PrimaryCurbsideAllocationStatus = "cancelled"
)

// PrimaryCurbsideAllocation is a primary curbside allocation. Its code is unique within a tenant.
type PrimaryCurbsideAllocation struct {
	Code        string
	Name        string
	Description string
	Country     string
	Version     int
	Phone       string
	TaxCode     string
	GraceDays   int
	Status      PrimaryCurbsideAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryCurbsideAllocation) IsTerminal() bool {
	switch p.Status {
	case PrimaryCurbsideAllocationStatusCancelled:
		return true
	}
	return false
}

func (p *PrimaryCurbsideAllocation) CanMoveTo(next PrimaryCurbsideAllocationStatus) bool {
	switch p.Status {
	case PrimaryCurbsideAllocationStatusPlanned:
		switch next {
		case PrimaryCurbsideAllocationStatusScheduled:
			return true
		}
		return false
	case PrimaryCurbsideAllocationStatusScheduled:
		return next == PrimaryCurbsideAllocationStatusInProgress || next == PrimaryCurbsideAllocationStatusCancelled
	case PrimaryCurbsideAllocationStatusInProgress:
		return next == PrimaryCurbsideAllocationStatusCompleted
	case PrimaryCurbsideAllocationStatusCompleted:
		return next == PrimaryCurbsideAllocationStatusCancelled
	}
	return false
}

func (p *PrimaryCurbsideAllocation) MoveTo(next PrimaryCurbsideAllocationStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary curbside allocation %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Version += 1
	return nil
}

func (p *PrimaryCurbsideAllocation) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Name)
}

func (p *PrimaryCurbsideAllocation) EffectiveTotal() float64 {
	return math.Round((float64(p.GraceDays)-float64(p.Version))*100) / 100
}

func (p *PrimaryCurbsideAllocation) Copy() *PrimaryCurbsideAllocation {
	return &PrimaryCurbsideAllocation{
		Code:        p.Code,
		Name:        p.Name,
		Description: p.Description,
		Country:     p.Country,
		Version:     p.Version,
		Phone:       p.Phone,
		TaxCode:     p.TaxCode,
		GraceDays:   p.GraceDays,
		Status:      p.Status,
	}
}

func (p *PrimaryCurbsideAllocation) GroupKey() string {
	return text.Normalize(p.Country)
}

// NewPrimaryCurbsideAllocation starts a primary curbside allocation in status planned.
func NewPrimaryCurbsideAllocation(code string, name string) *PrimaryCurbsideAllocation {
	return &PrimaryCurbsideAllocation{
		Code:        code,
		Name:        name,
		Description: "",
		Country:     "",
		Version:     0,
		Phone:       "",
		TaxCode:     "",
		GraceDays:   0,
		Status:      PrimaryCurbsideAllocationStatusPlanned,
	}
}

// PrimaryCurbsideAllocationRule is a rule a primary curbside allocation must pass. Check returns its
// problems, or none.
type PrimaryCurbsideAllocationRule interface {
	Check(item *PrimaryCurbsideAllocation) []string
}

type PrimaryCurbsideAllocationRequiredCodeRule struct {
	Message string
}

var _ PrimaryCurbsideAllocationRule = (*PrimaryCurbsideAllocationRequiredCodeRule)(nil)

func (p *PrimaryCurbsideAllocationRequiredCodeRule) Check(item *PrimaryCurbsideAllocation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryCurbsideAllocationCodePrefixRule struct {
	Prefix string
}

var _ PrimaryCurbsideAllocationRule = (*PrimaryCurbsideAllocationCodePrefixRule)(nil)

func (p *PrimaryCurbsideAllocationCodePrefixRule) Check(item *PrimaryCurbsideAllocation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PrimaryCurbsideAllocationCodeLengthRule struct {
	MaxLength int
}

var _ PrimaryCurbsideAllocationRule = (*PrimaryCurbsideAllocationCodeLengthRule)(nil)

func (p *PrimaryCurbsideAllocationCodeLengthRule) Check(item *PrimaryCurbsideAllocation) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryCurbsideAllocationNameLengthRule struct {
	MaxLength int
}

var _ PrimaryCurbsideAllocationRule = (*PrimaryCurbsideAllocationNameLengthRule)(nil)

func (p *PrimaryCurbsideAllocationNameLengthRule) Check(item *PrimaryCurbsideAllocation) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PrimaryCurbsideAllocationValidator runs every rule of a primary curbside allocation.
type PrimaryCurbsideAllocationValidator struct {
	Rules []PrimaryCurbsideAllocationRule
}

func (p *PrimaryCurbsideAllocationValidator) Validate(item *PrimaryCurbsideAllocation) []string {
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

func (p *PrimaryCurbsideAllocationValidator) RequireValid(item *PrimaryCurbsideAllocation) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryCurbsideAllocationValidator) ValidateAll(items []*PrimaryCurbsideAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryCurbsideAllocationValidator() *PrimaryCurbsideAllocationValidator {
	return &PrimaryCurbsideAllocationValidator{
		Rules: []PrimaryCurbsideAllocationRule{
			&PrimaryCurbsideAllocationRequiredCodeRule{Message: "primary curbside allocation needs an entry"},
			&PrimaryCurbsideAllocationCodePrefixRule{Prefix: "Q"},
			&PrimaryCurbsideAllocationCodeLengthRule{MaxLength: 3600},
			&PrimaryCurbsideAllocationNameLengthRule{MaxLength: 120},
		},
	}
}

// PrimaryCurbsideAllocationStore keeps primary curbside allocations by code.
type PrimaryCurbsideAllocationStore interface {
	Find(code string) (*PrimaryCurbsideAllocation, bool)
	Save(item *PrimaryCurbsideAllocation)
	Remove(code string) bool
	List() []*PrimaryCurbsideAllocation
}

// MemoryPrimaryCurbsideAllocationStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryCurbsideAllocationStore struct {
	Items map[string]*PrimaryCurbsideAllocation
	Order []string
}

var _ PrimaryCurbsideAllocationStore = (*MemoryPrimaryCurbsideAllocationStore)(nil)

func (m *MemoryPrimaryCurbsideAllocationStore) Find(code string) (*PrimaryCurbsideAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryCurbsideAllocationStore) Save(item *PrimaryCurbsideAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryCurbsideAllocationStore) Remove(code string) bool {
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

func (m *MemoryPrimaryCurbsideAllocationStore) List() []*PrimaryCurbsideAllocation {
	out := []*PrimaryCurbsideAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryCurbsideAllocationStore() PrimaryCurbsideAllocationStore {
	return &MemoryPrimaryCurbsideAllocationStore{
		Items: map[string]*PrimaryCurbsideAllocation{},
		Order: []string{},
	}
}

// CachedPrimaryCurbsideAllocationStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryCurbsideAllocationStore struct {
	Inner  PrimaryCurbsideAllocationStore
	Cache  *cache.TTLCache[*PrimaryCurbsideAllocation]
	Hits   int
	Misses int
}

var _ PrimaryCurbsideAllocationStore = (*CachedPrimaryCurbsideAllocationStore)(nil)

func (c *CachedPrimaryCurbsideAllocationStore) Find(code string) (*PrimaryCurbsideAllocation, bool) {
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

func (c *CachedPrimaryCurbsideAllocationStore) Save(item *PrimaryCurbsideAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryCurbsideAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryCurbsideAllocationStore) List() []*PrimaryCurbsideAllocation {
	return c.Inner.List()
}

func NewCachedPrimaryCurbsideAllocationStore(inner PrimaryCurbsideAllocationStore, ttl int, clockValue clock.Clock) PrimaryCurbsideAllocationStore {
	return &CachedPrimaryCurbsideAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryCurbsideAllocation](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryCurbsideAllocationQuery selects primary curbside allocations. Empty fields match all.
type PrimaryCurbsideAllocationQuery struct {
	Country      string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (p *PrimaryCurbsideAllocationQuery) Matches(item *PrimaryCurbsideAllocation) bool {
	if p.Country != "" && text.Normalize(item.Country) != text.Normalize(p.Country) {
		return false
	}
	if item.GraceDays < p.MinGraceDays {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryCurbsideAllocationQuery) Apply(items []*PrimaryCurbsideAllocation) []*PrimaryCurbsideAllocation {
	matched := collections.Filter(items, func(candidate *PrimaryCurbsideAllocation) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryCurbsideAllocations(store PrimaryCurbsideAllocationStore, query *PrimaryCurbsideAllocationQuery) []*PrimaryCurbsideAllocation {
	return query.Apply(store.List())
}

// PrimaryCurbsideAllocationAdjuster is one step of the primary curbside allocation calculation.
type PrimaryCurbsideAllocationAdjuster interface {
	Describe() string
	Adjust(item *PrimaryCurbsideAllocation, value float64) float64
}

type PrimaryCurbsideAllocationGraceDaysOffsetAdjuster struct {
	Weight float64
}

var _ PrimaryCurbsideAllocationAdjuster = (*PrimaryCurbsideAllocationGraceDaysOffsetAdjuster)(nil)

func (p *PrimaryCurbsideAllocationGraceDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus grace days times %v", p.Weight)
}

func (p *PrimaryCurbsideAllocationGraceDaysOffsetAdjuster) Adjust(item *PrimaryCurbsideAllocation, value float64) float64 {
	return value + float64(item.GraceDays)*p.Weight
}

type RoundingPrimaryCurbsideAllocationAdjuster struct {
	Step float64
}

var _ PrimaryCurbsideAllocationAdjuster = (*RoundingPrimaryCurbsideAllocationAdjuster)(nil)

func (r *RoundingPrimaryCurbsideAllocationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPrimaryCurbsideAllocationAdjuster) Adjust(item *PrimaryCurbsideAllocation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapPrimaryCurbsideAllocationAdjuster struct {
	Cap float64
}

var _ PrimaryCurbsideAllocationAdjuster = (*CapPrimaryCurbsideAllocationAdjuster)(nil)

func (c *CapPrimaryCurbsideAllocationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPrimaryCurbsideAllocationAdjuster) Adjust(item *PrimaryCurbsideAllocation, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumPrimaryCurbsideAllocationAdjuster struct {
	Minimum float64
}

var _ PrimaryCurbsideAllocationAdjuster = (*MinimumPrimaryCurbsideAllocationAdjuster)(nil)

func (m *MinimumPrimaryCurbsideAllocationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPrimaryCurbsideAllocationAdjuster) Adjust(item *PrimaryCurbsideAllocation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedPrimaryCurbsideAllocationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PrimaryCurbsideAllocationAdjuster = (*FlaggedPrimaryCurbsideAllocationAdjuster)(nil)

func (f *FlaggedPrimaryCurbsideAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPrimaryCurbsideAllocationAdjuster) Adjust(item *PrimaryCurbsideAllocation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentPrimaryCurbsideAllocationAdjuster struct {
	Percent float64
}

var _ PrimaryCurbsideAllocationAdjuster = (*PercentPrimaryCurbsideAllocationAdjuster)(nil)

func (p *PercentPrimaryCurbsideAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPrimaryCurbsideAllocationAdjuster) Adjust(item *PrimaryCurbsideAllocation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// PrimaryCurbsideAllocationEngine runs the primary curbside allocation steps in order and keeps a trace of
// each.
type PrimaryCurbsideAllocationEngine struct {
	Steps   []PrimaryCurbsideAllocationAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryCurbsideAllocationEngine) Price(item *PrimaryCurbsideAllocation) float64 {
	current := item.EffectiveTotal()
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

func (p *PrimaryCurbsideAllocationEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryCurbsideAllocationEngine) EvaluateAll(items []*PrimaryCurbsideAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPrimaryCurbsideAllocationEngine(flagsValue *flags.Registry) *PrimaryCurbsideAllocationEngine {
	return &PrimaryCurbsideAllocationEngine{
		Steps: []PrimaryCurbsideAllocationAdjuster{
			&PrimaryCurbsideAllocationGraceDaysOffsetAdjuster{Weight: 0.79},
			&RoundingPrimaryCurbsideAllocationAdjuster{Step: 0.05},
			&CapPrimaryCurbsideAllocationAdjuster{Cap: 36077.0},
			&MinimumPrimaryCurbsideAllocationAdjuster{Minimum: 16.5},
			&FlaggedPrimaryCurbsideAllocationAdjuster{
				Flags:   flagsValue,
				Flag:    "primary-curbside-allocation-weighted",
				Percent: 9.5,
			},
			&PercentPrimaryCurbsideAllocationAdjuster{Percent: -2.1},
		},
		Trace:   []string{},
		Floor:   3.5,
		Ceiling: 70548.3,
	}
}

// PrimaryCurbsideAllocationView how screens and exports show a primary curbside allocation.
type PrimaryCurbsideAllocationView struct {
	CodeText        string
	Name            string
	DescriptionText string
	Country         string
	Version         string
	Phone           string
	TaxCodeText     string
	GraceDays       string
	StatusLabel     string
}

func ToPrimaryCurbsideAllocationView(item *PrimaryCurbsideAllocation) *PrimaryCurbsideAllocationView {
	return &PrimaryCurbsideAllocationView{
		CodeText:        text.Truncate(item.Code, 80),
		Name:            item.Name,
		DescriptionText: item.Description,
		Country:         text.Truncate(item.Country, 40),
		Version:         strconv.Itoa(item.Version),
		Phone:           item.Phone,
		TaxCodeText:     text.Truncate(item.TaxCode, 80),
		GraceDays:       strconv.Itoa(item.GraceDays),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToPrimaryCurbsideAllocationViews(items []*PrimaryCurbsideAllocation) []*PrimaryCurbsideAllocationView {
	views := []*PrimaryCurbsideAllocationView{}
	for _, item := range items {
		views = append(views, ToPrimaryCurbsideAllocationView(item))
	}
	return views
}

func SumPrimaryCurbsideAllocationView(view *PrimaryCurbsideAllocationView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return float64(parsedVersion) + float64(parsedGraceDays), nil
}

// PrimaryCurbsideAllocationReport totals of primary curbside allocations by country.
type PrimaryCurbsideAllocationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PrimaryCurbsideAllocationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PrimaryCurbsideAllocationReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"country", "count", "total", "share"})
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

func BuildPrimaryCurbsideAllocationReport(title string, items []*PrimaryCurbsideAllocation, clockValue clock.Clock) *PrimaryCurbsideAllocationReport {
	groups := collections.GroupBy(items, func(entry *PrimaryCurbsideAllocation) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PrimaryCurbsideAllocation) float64 { return entry.EffectiveTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &PrimaryCurbsideAllocationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PrimaryCurbsideAllocationService moves primary curbside allocations through their life cycle and keeps a
// journal of what it did.
type PrimaryCurbsideAllocationService struct {
	Store     PrimaryCurbsideAllocationStore
	Validator *PrimaryCurbsideAllocationValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PrimaryCurbsideAllocationEngine
}

func (p *PrimaryCurbsideAllocationService) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PrimaryCurbsideAllocationService) Open(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary curbside allocation %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PrimaryCurbsideAllocationStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (p *PrimaryCurbsideAllocationService) Complete(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary curbside allocation %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PrimaryCurbsideAllocationStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (p *PrimaryCurbsideAllocationService) Evaluate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("primary curbside allocation %v not found", code)
	}
	result := p.Engine.Price(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PrimaryCurbsideAllocationService) Scan(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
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

func NewPrimaryCurbsideAllocationService(store PrimaryCurbsideAllocationStore, clockValue clock.Clock, flagsValue *flags.Registry) *PrimaryCurbsideAllocationService {
	return &PrimaryCurbsideAllocationService{
		Store:     store,
		Validator: DefaultPrimaryCurbsideAllocationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPrimaryCurbsideAllocationEngine(flagsValue),
	}
}

func PrimaryCurbsideAllocationBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func PrimaryCurbsideAllocationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.73
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// PrimaryCurbsideAllocationBudgetFit counts how many amounts fit in a budget of 46602.0, in order.
func PrimaryCurbsideAllocationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 46602.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyPrimaryCurbsideAllocation names the band a primary curbside allocation score falls in.
func ClassifyPrimaryCurbsideAllocation(score float64) string {
	if score < 13.9 {
		return "ok"
	}
	if score < 24.0 {
		return "critical"
	}
	if score < 28.3 {
		return "medium"
	}
	if score < 33.9 {
		return "low"
	}
	return "minimal"
}
