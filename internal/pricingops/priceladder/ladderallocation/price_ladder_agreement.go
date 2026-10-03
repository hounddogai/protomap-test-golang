package ladderallocation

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceLadderAgreementStatus where a price ladder agreement is in its life cycle.
type PriceLadderAgreementStatus string

const (
	PriceLadderAgreementStatusCreated   PriceLadderAgreementStatus = "created"
	PriceLadderAgreementStatusValidated PriceLadderAgreementStatus = "validated"
	PriceLadderAgreementStatusPublished PriceLadderAgreementStatus = "published"
	PriceLadderAgreementStatusRetired   PriceLadderAgreementStatus = "retired"
)

// PriceLadderAgreement is a price ladder agreement. Its code is unique within a tenant.
type PriceLadderAgreement struct {
	Code         string
	Title        string
	Summary      string
	Phone        string
	Reviewer     string
	Weight       float64
	Currency     string
	Version      int
	ContactEmail string
	Region       string
	Priority     int
	Status       PriceLadderAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceLadderAgreement) IsTerminal() bool {
	switch p.Status {
	case PriceLadderAgreementStatusRetired:
		return true
	}
	return false
}

func (p *PriceLadderAgreement) CanMoveTo(next PriceLadderAgreementStatus) bool {
	switch p.Status {
	case PriceLadderAgreementStatusCreated:
		return next == PriceLadderAgreementStatusPublished || next == PriceLadderAgreementStatusRetired
	case PriceLadderAgreementStatusValidated:
		return next == PriceLadderAgreementStatusPublished
	case PriceLadderAgreementStatusPublished:
		switch next {
		case PriceLadderAgreementStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (p *PriceLadderAgreement) MoveTo(next PriceLadderAgreementStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price ladder agreement %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Version += 1
	return nil
}

func (p *PriceLadderAgreement) Label() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Title)
}

func (p *PriceLadderAgreement) ProjectedValue() float64 {
	return math.Round((float64(p.Version)+p.Weight)*100) / 100
}

func (p *PriceLadderAgreement) Copy() *PriceLadderAgreement {
	return &PriceLadderAgreement{
		Code:         p.Code,
		Title:        p.Title,
		Summary:      p.Summary,
		Phone:        p.Phone,
		Reviewer:     p.Reviewer,
		Weight:       p.Weight,
		Currency:     p.Currency,
		Version:      p.Version,
		ContactEmail: p.ContactEmail,
		Region:       p.Region,
		Priority:     p.Priority,
		Status:       p.Status,
	}
}

func (p *PriceLadderAgreement) GroupKey() string {
	return text.Normalize(p.Region)
}

// NewPriceLadderAgreement starts a price ladder agreement in status created.
func NewPriceLadderAgreement(code string, title string) *PriceLadderAgreement {
	return &PriceLadderAgreement{
		Code:         code,
		Title:        title,
		Summary:      "",
		Phone:        "",
		Reviewer:     "",
		Weight:       0.0,
		Currency:     "",
		Version:      0,
		ContactEmail: "",
		Region:       "",
		Priority:     0,
		Status:       PriceLadderAgreementStatusCreated,
	}
}

// PriceLadderAgreementRule is a rule a price ladder agreement must pass. Check returns its problems, or none.
type PriceLadderAgreementRule interface {
	Check(item *PriceLadderAgreement) []string
}

type PriceLadderAgreementPriorityRangeRule struct {
	Min int
	Max int
}

var _ PriceLadderAgreementRule = (*PriceLadderAgreementPriorityRangeRule)(nil)

func (p *PriceLadderAgreementPriorityRangeRule) Check(item *PriceLadderAgreement) []string {
	value := item.Priority
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("priority %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PriceLadderAgreementRequiredCodeRule struct {
	Message string
}

var _ PriceLadderAgreementRule = (*PriceLadderAgreementRequiredCodeRule)(nil)

func (p *PriceLadderAgreementRequiredCodeRule) Check(item *PriceLadderAgreement) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceLadderAgreementCodeLengthRule struct {
	MaxLength int
}

var _ PriceLadderAgreementRule = (*PriceLadderAgreementCodeLengthRule)(nil)

func (p *PriceLadderAgreementCodeLengthRule) Check(item *PriceLadderAgreement) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceLadderAgreementSummaryLengthRule struct {
	MaxLength int
}

var _ PriceLadderAgreementRule = (*PriceLadderAgreementSummaryLengthRule)(nil)

func (p *PriceLadderAgreementSummaryLengthRule) Check(item *PriceLadderAgreement) []string {
	size := len(item.Summary)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PriceLadderAgreementValidator runs every rule of a price ladder agreement.
type PriceLadderAgreementValidator struct {
	Rules []PriceLadderAgreementRule
}

func (p *PriceLadderAgreementValidator) Validate(item *PriceLadderAgreement) []string {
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

func (p *PriceLadderAgreementValidator) RequireValid(item *PriceLadderAgreement) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceLadderAgreementValidator) ValidateAll(items []*PriceLadderAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceLadderAgreementValidator() *PriceLadderAgreementValidator {
	return &PriceLadderAgreementValidator{
		Rules: []PriceLadderAgreementRule{
			&PriceLadderAgreementPriorityRangeRule{Min: 32, Max: 255},
			&PriceLadderAgreementRequiredCodeRule{Message: "price ladder agreement needs a value"},
			&PriceLadderAgreementCodeLengthRule{MaxLength: 120},
			&PriceLadderAgreementSummaryLengthRule{MaxLength: 16},
		},
	}
}

// PriceLadderAgreementStore keeps price ladder agreements by code.
type PriceLadderAgreementStore interface {
	Find(code string) (*PriceLadderAgreement, bool)
	Save(item *PriceLadderAgreement)
	Remove(code string) bool
	List() []*PriceLadderAgreement
}

// MemoryPriceLadderAgreementStore keeps records in memory, in the order they were first saved.
type MemoryPriceLadderAgreementStore struct {
	Items map[string]*PriceLadderAgreement
	Order []string
}

var _ PriceLadderAgreementStore = (*MemoryPriceLadderAgreementStore)(nil)

func (m *MemoryPriceLadderAgreementStore) Find(code string) (*PriceLadderAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceLadderAgreementStore) Save(item *PriceLadderAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceLadderAgreementStore) Remove(code string) bool {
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

func (m *MemoryPriceLadderAgreementStore) List() []*PriceLadderAgreement {
	out := []*PriceLadderAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceLadderAgreementStore() PriceLadderAgreementStore {
	return &MemoryPriceLadderAgreementStore{Items: map[string]*PriceLadderAgreement{}, Order: []string{}}
}

// CachedPriceLadderAgreementStore serves reads from a short-lived cache in front of another store.
type CachedPriceLadderAgreementStore struct {
	Inner  PriceLadderAgreementStore
	Cache  *cache.TTLCache[*PriceLadderAgreement]
	Hits   int
	Misses int
}

var _ PriceLadderAgreementStore = (*CachedPriceLadderAgreementStore)(nil)

func (c *CachedPriceLadderAgreementStore) Find(code string) (*PriceLadderAgreement, bool) {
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

func (c *CachedPriceLadderAgreementStore) Save(item *PriceLadderAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceLadderAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceLadderAgreementStore) List() []*PriceLadderAgreement {
	return c.Inner.List()
}

func NewCachedPriceLadderAgreementStore(inner PriceLadderAgreementStore, ttl int, clockValue clock.Clock) PriceLadderAgreementStore {
	return &CachedPriceLadderAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceLadderAgreement](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceLadderAgreementQuery selects price ladder agreements. Empty fields match all.
type PriceLadderAgreementQuery struct {
	Region     string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (p *PriceLadderAgreementQuery) Matches(item *PriceLadderAgreement) bool {
	if p.Region != "" && text.Normalize(item.Region) != text.Normalize(p.Region) {
		return false
	}
	if item.Version < p.MinVersion {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceLadderAgreementQuery) Apply(items []*PriceLadderAgreement) []*PriceLadderAgreement {
	matched := collections.Filter(items, func(candidate *PriceLadderAgreement) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceLadderAgreements(store PriceLadderAgreementStore, query *PriceLadderAgreementQuery) []*PriceLadderAgreement {
	return query.Apply(store.List())
}

// PriceLadderAgreementFactor is one step of the price ladder agreement calculation.
type PriceLadderAgreementFactor interface {
	Describe() string
	Adjust(item *PriceLadderAgreement, value float64) float64
}

type PercentPriceLadderAgreementAdjuster struct {
	Percent float64
}

var _ PriceLadderAgreementFactor = (*PercentPriceLadderAgreementAdjuster)(nil)

func (p *PercentPriceLadderAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPriceLadderAgreementAdjuster) Adjust(item *PriceLadderAgreement, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredPriceLadderAgreementAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PriceLadderAgreementFactor = (*TieredPriceLadderAgreementAdjuster)(nil)

func (tplaa *TieredPriceLadderAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tplaa.Bounds))
}

func (tplaa *TieredPriceLadderAgreementAdjuster) Adjust(item *PriceLadderAgreement, value float64) float64 {
	for index := range len(tplaa.Bounds) {
		if value <= tplaa.Bounds[index] && index < len(tplaa.Rates) {
			return value * tplaa.Rates[index]
		}
	}
	return value
}

type CapPriceLadderAgreementAdjuster struct {
	Cap float64
}

var _ PriceLadderAgreementFactor = (*CapPriceLadderAgreementAdjuster)(nil)

func (c *CapPriceLadderAgreementAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPriceLadderAgreementAdjuster) Adjust(item *PriceLadderAgreement, value float64) float64 {
	return min(value, c.Cap)
}

// PriceLadderAgreementEngine runs the price ladder agreement steps in order and keeps a trace of each.
type PriceLadderAgreementEngine struct {
	Steps   []PriceLadderAgreementFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceLadderAgreementEngine) Evaluate(item *PriceLadderAgreement) float64 {
	current := item.ProjectedValue()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PriceLadderAgreementEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceLadderAgreementEngine) EvaluateAll(items []*PriceLadderAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPriceLadderAgreementEngine() *PriceLadderAgreementEngine {
	return &PriceLadderAgreementEngine{
		Steps: []PriceLadderAgreementFactor{
			&PercentPriceLadderAgreementAdjuster{Percent: -11.4},
			&TieredPriceLadderAgreementAdjuster{
				Bounds: []float64{72.0, 2866.0, 4396.0, 6542.0},
				Rates:  []float64{1.16, 1.07, 1.02, 0.98},
			},
			&CapPriceLadderAgreementAdjuster{Cap: 13133.0},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 7279.8,
	}
}

// PriceLadderAgreementView how screens and exports show a price ladder agreement.
type PriceLadderAgreementView struct {
	Code         string
	Title        string
	Summary      string
	PhoneText    string
	Reviewer     string
	WeightText   string
	Currency     string
	VersionText  string
	ContactEmail string
	Region       string
	PriorityText string
	StatusLabel  string
}

func ToPriceLadderAgreementView(item *PriceLadderAgreement) *PriceLadderAgreementView {
	return &PriceLadderAgreementView{
		Code:         item.Code,
		Title:        item.Title,
		Summary:      item.Summary,
		PhoneText:    item.Phone,
		Reviewer:     item.Reviewer,
		WeightText:   strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Currency:     text.Truncate(item.Currency, 64),
		VersionText:  strconv.Itoa(item.Version),
		ContactEmail: item.ContactEmail,
		Region:       text.Truncate(item.Region, 40),
		PriorityText: strconv.Itoa(item.Priority),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPriceLadderAgreementViews(items []*PriceLadderAgreement) []*PriceLadderAgreementView {
	views := []*PriceLadderAgreementView{}
	for _, item := range items {
		views = append(views, ToPriceLadderAgreementView(item))
	}
	return views
}

func SumPriceLadderAgreementView(view *PriceLadderAgreementView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.WeightText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.VersionText)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return parsedWeight + float64(parsedVersion) + float64(parsedPriority), nil
}

// PriceLadderAgreementReport totals of price ladder agreements by region.
type PriceLadderAgreementReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PriceLadderAgreementReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PriceLadderAgreementReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"region", "count", "total", "share"})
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

func BuildPriceLadderAgreementReport(title string, items []*PriceLadderAgreement, clockValue clock.Clock) *PriceLadderAgreementReport {
	groups := collections.GroupBy(items, func(entry *PriceLadderAgreement) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PriceLadderAgreement) float64 { return entry.ProjectedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &PriceLadderAgreementReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PriceLadderAgreementCoordinator moves price ladder agreements through their life cycle and keeps a journal
// of what it did.
type PriceLadderAgreementCoordinator struct {
	Store     PriceLadderAgreementStore
	Validator *PriceLadderAgreementValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PriceLadderAgreementEngine
}

func (p *PriceLadderAgreementCoordinator) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PriceLadderAgreementCoordinator) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price ladder agreement %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PriceLadderAgreementStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (p *PriceLadderAgreementCoordinator) Retire(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price ladder agreement %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PriceLadderAgreementStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (p *PriceLadderAgreementCoordinator) Score(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("price ladder agreement %v not found", code)
	}
	result := p.Engine.Evaluate(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PriceLadderAgreementCoordinator) ReviewStale(cutoff int) int {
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

func NewPriceLadderAgreementCoordinator(store PriceLadderAgreementStore, clockValue clock.Clock) *PriceLadderAgreementCoordinator {
	return &PriceLadderAgreementCoordinator{
		Store:     store,
		Validator: DefaultPriceLadderAgreementValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPriceLadderAgreementEngine(),
	}
}

func MergePriceLadderAgreementLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// PriceLadderAgreementBudgetFit counts how many amounts fit in a budget of 87346.0, in order.
func PriceLadderAgreementBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 87346.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
