package window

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

// PendingEndlessAisleClaimStatus where a pending endless aisle claim is in its life cycle.
type PendingEndlessAisleClaimStatus string

const (
	PendingEndlessAisleClaimStatusPlanned    PendingEndlessAisleClaimStatus = "planned"
	PendingEndlessAisleClaimStatusScheduled  PendingEndlessAisleClaimStatus = "scheduled"
	PendingEndlessAisleClaimStatusInProgress PendingEndlessAisleClaimStatus = "in_progress"
	PendingEndlessAisleClaimStatusCompleted  PendingEndlessAisleClaimStatus = "completed"
	PendingEndlessAisleClaimStatusCancelled  PendingEndlessAisleClaimStatus = "cancelled"
)

// PendingEndlessAisleClaim is a pending endless aisle claim as the endless aisle team keeps it.
type PendingEndlessAisleClaim struct {
	Code       string
	Name       string
	Currency   string
	WindowDays int
	Checksum   string
	Status     PendingEndlessAisleClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingEndlessAisleClaim) IsTerminal() bool {
	switch p.Status {
	case PendingEndlessAisleClaimStatusCancelled:
		return true
	}
	return false
}

func (p *PendingEndlessAisleClaim) CanMoveTo(next PendingEndlessAisleClaimStatus) bool {
	switch p.Status {
	case PendingEndlessAisleClaimStatusPlanned:
		return next == PendingEndlessAisleClaimStatusScheduled || next == PendingEndlessAisleClaimStatusInProgress
	case PendingEndlessAisleClaimStatusScheduled:
		switch next {
		case PendingEndlessAisleClaimStatusCancelled:
			return true
		}
		return false
	case PendingEndlessAisleClaimStatusInProgress:
		return next == PendingEndlessAisleClaimStatusCompleted || next == PendingEndlessAisleClaimStatusCancelled
	case PendingEndlessAisleClaimStatusCompleted:
		return next == PendingEndlessAisleClaimStatusCancelled
	}
	return false
}

func (p *PendingEndlessAisleClaim) MoveTo(next PendingEndlessAisleClaimStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending endless aisle claim %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingEndlessAisleClaim) Label() string {
	return fmt.Sprintf("%v %v", "pending endless aisle claim", p.Code)
}

func (p *PendingEndlessAisleClaim) MeasuredValue() float64 {
	return float64(p.WindowDays)
}

func (p *PendingEndlessAisleClaim) Copy() *PendingEndlessAisleClaim {
	return &PendingEndlessAisleClaim{
		Code:       p.Code,
		Name:       p.Name,
		Currency:   p.Currency,
		WindowDays: p.WindowDays,
		Checksum:   p.Checksum,
		Status:     p.Status,
	}
}

func (p *PendingEndlessAisleClaim) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPendingEndlessAisleClaim starts a pending endless aisle claim in status planned.
func NewPendingEndlessAisleClaim(code string, name string) *PendingEndlessAisleClaim {
	return &PendingEndlessAisleClaim{
		Code:       code,
		Name:       name,
		Currency:   "",
		WindowDays: 0,
		Checksum:   "",
		Status:     PendingEndlessAisleClaimStatusPlanned,
	}
}

// PendingEndlessAisleClaimRule is a rule a pending endless aisle claim must pass. Check returns its problems,
// or none.
type PendingEndlessAisleClaimRule interface {
	Check(item *PendingEndlessAisleClaim) []string
}

type PendingEndlessAisleClaimRequiredChecksumRule struct {
	Message string
}

var _ PendingEndlessAisleClaimRule = (*PendingEndlessAisleClaimRequiredChecksumRule)(nil)

func (p *PendingEndlessAisleClaimRequiredChecksumRule) Check(item *PendingEndlessAisleClaim) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingEndlessAisleClaimCurrencyLengthRule struct {
	MaxLength int
}

var _ PendingEndlessAisleClaimRule = (*PendingEndlessAisleClaimCurrencyLengthRule)(nil)

func (p *PendingEndlessAisleClaimCurrencyLengthRule) Check(item *PendingEndlessAisleClaim) []string {
	size := len(item.Currency)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingEndlessAisleClaimRequiredCodeRule struct {
	Message string
}

var _ PendingEndlessAisleClaimRule = (*PendingEndlessAisleClaimRequiredCodeRule)(nil)

func (p *PendingEndlessAisleClaimRequiredCodeRule) Check(item *PendingEndlessAisleClaim) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingEndlessAisleClaimNameLengthRule struct {
	MaxLength int
}

var _ PendingEndlessAisleClaimRule = (*PendingEndlessAisleClaimNameLengthRule)(nil)

func (p *PendingEndlessAisleClaimNameLengthRule) Check(item *PendingEndlessAisleClaim) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingEndlessAisleClaimChecksumLengthRule struct {
	MaxLength int
}

var _ PendingEndlessAisleClaimRule = (*PendingEndlessAisleClaimChecksumLengthRule)(nil)

func (p *PendingEndlessAisleClaimChecksumLengthRule) Check(item *PendingEndlessAisleClaim) []string {
	size := len(item.Checksum)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingEndlessAisleClaimAllowedChecksumRule struct {
	Allowed []string
}

var _ PendingEndlessAisleClaimRule = (*PendingEndlessAisleClaimAllowedChecksumRule)(nil)

func (p *PendingEndlessAisleClaimAllowedChecksumRule) Check(item *PendingEndlessAisleClaim) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Checksum)) {
		return []string{fmt.Sprintf("checksum %v is missing", item.Checksum)}
	}
	return []string{}
}

// PendingEndlessAisleClaimValidator runs every rule of a pending endless aisle claim.
type PendingEndlessAisleClaimValidator struct {
	Rules []PendingEndlessAisleClaimRule
}

func (p *PendingEndlessAisleClaimValidator) Validate(item *PendingEndlessAisleClaim) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PendingEndlessAisleClaimValidator) RequireValid(item *PendingEndlessAisleClaim) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingEndlessAisleClaimValidator) ValidateAll(items []*PendingEndlessAisleClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingEndlessAisleClaimValidator() *PendingEndlessAisleClaimValidator {
	return &PendingEndlessAisleClaimValidator{
		Rules: []PendingEndlessAisleClaimRule{
			&PendingEndlessAisleClaimRequiredChecksumRule{Message: "pending endless aisle claim needs a value"},
			&PendingEndlessAisleClaimCurrencyLengthRule{MaxLength: 80},
			&PendingEndlessAisleClaimRequiredCodeRule{Message: "pending endless aisle claim needs a value"},
			&PendingEndlessAisleClaimNameLengthRule{MaxLength: 64},
			&PendingEndlessAisleClaimChecksumLengthRule{MaxLength: 80},
			&PendingEndlessAisleClaimAllowedChecksumRule{Allowed: []string{"adaptive"}},
		},
	}
}

// PendingEndlessAisleClaimStore keeps pending endless aisle claims by code.
type PendingEndlessAisleClaimStore interface {
	Find(code string) (*PendingEndlessAisleClaim, bool)
	Save(item *PendingEndlessAisleClaim)
	Remove(code string) bool
	List() []*PendingEndlessAisleClaim
}

// MemoryPendingEndlessAisleClaimStore keeps records in memory, in the order they were first saved.
type MemoryPendingEndlessAisleClaimStore struct {
	Items map[string]*PendingEndlessAisleClaim
	Order []string
}

var _ PendingEndlessAisleClaimStore = (*MemoryPendingEndlessAisleClaimStore)(nil)

func (m *MemoryPendingEndlessAisleClaimStore) Find(code string) (*PendingEndlessAisleClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingEndlessAisleClaimStore) Save(item *PendingEndlessAisleClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingEndlessAisleClaimStore) Remove(code string) bool {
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

func (m *MemoryPendingEndlessAisleClaimStore) List() []*PendingEndlessAisleClaim {
	out := []*PendingEndlessAisleClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingEndlessAisleClaimStore() PendingEndlessAisleClaimStore {
	return &MemoryPendingEndlessAisleClaimStore{
		Items: map[string]*PendingEndlessAisleClaim{},
		Order: []string{},
	}
}

// CachedPendingEndlessAisleClaimStore serves reads from a short-lived cache in front of another store.
type CachedPendingEndlessAisleClaimStore struct {
	Inner  PendingEndlessAisleClaimStore
	Cache  *cache.TTLCache[*PendingEndlessAisleClaim]
	Hits   int
	Misses int
}

var _ PendingEndlessAisleClaimStore = (*CachedPendingEndlessAisleClaimStore)(nil)

func (c *CachedPendingEndlessAisleClaimStore) Find(code string) (*PendingEndlessAisleClaim, bool) {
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

func (c *CachedPendingEndlessAisleClaimStore) Save(item *PendingEndlessAisleClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingEndlessAisleClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingEndlessAisleClaimStore) List() []*PendingEndlessAisleClaim {
	return c.Inner.List()
}

func NewCachedPendingEndlessAisleClaimStore(inner PendingEndlessAisleClaimStore, ttl int, clockValue clock.Clock) PendingEndlessAisleClaimStore {
	return &CachedPendingEndlessAisleClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingEndlessAisleClaim](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingEndlessAisleClaimQuery selects pending endless aisle claims. Empty fields match all.
type PendingEndlessAisleClaimQuery struct {
	Name          string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (p *PendingEndlessAisleClaimQuery) Matches(item *PendingEndlessAisleClaim) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.WindowDays < p.MinWindowDays {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingEndlessAisleClaimQuery) Apply(items []*PendingEndlessAisleClaim) []*PendingEndlessAisleClaim {
	matched := collections.Filter(items, func(candidate *PendingEndlessAisleClaim) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingEndlessAisleClaims(store PendingEndlessAisleClaimStore, query *PendingEndlessAisleClaimQuery) []*PendingEndlessAisleClaim {
	return query.Apply(store.List())
}

// PendingEndlessAisleClaimModifier is one step of the pending endless aisle claim calculation.
type PendingEndlessAisleClaimModifier interface {
	Describe() string
	Adjust(item *PendingEndlessAisleClaim, value float64) float64
}

type PendingEndlessAisleClaimWindowDaysOffsetAdjuster struct {
	Weight float64
}

var _ PendingEndlessAisleClaimModifier = (*PendingEndlessAisleClaimWindowDaysOffsetAdjuster)(nil)

func (p *PendingEndlessAisleClaimWindowDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus window days times %v", p.Weight)
}

func (p *PendingEndlessAisleClaimWindowDaysOffsetAdjuster) Adjust(item *PendingEndlessAisleClaim, value float64) float64 {
	return value + float64(item.WindowDays)*p.Weight
}

type PercentPendingEndlessAisleClaimAdjuster struct {
	Percent float64
}

var _ PendingEndlessAisleClaimModifier = (*PercentPendingEndlessAisleClaimAdjuster)(nil)

func (p *PercentPendingEndlessAisleClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPendingEndlessAisleClaimAdjuster) Adjust(item *PendingEndlessAisleClaim, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapPendingEndlessAisleClaimAdjuster struct {
	Cap float64
}

var _ PendingEndlessAisleClaimModifier = (*CapPendingEndlessAisleClaimAdjuster)(nil)

func (c *CapPendingEndlessAisleClaimAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPendingEndlessAisleClaimAdjuster) Adjust(item *PendingEndlessAisleClaim, value float64) float64 {
	return min(value, c.Cap)
}

// PendingEndlessAisleClaimEngine runs the pending endless aisle claim steps in order and keeps a trace of
// each.
type PendingEndlessAisleClaimEngine struct {
	Steps   []PendingEndlessAisleClaimModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingEndlessAisleClaimEngine) Compute(item *PendingEndlessAisleClaim) float64 {
	current := item.MeasuredValue()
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

func (p *PendingEndlessAisleClaimEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingEndlessAisleClaimEngine) EvaluateAll(items []*PendingEndlessAisleClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPendingEndlessAisleClaimEngine() *PendingEndlessAisleClaimEngine {
	return &PendingEndlessAisleClaimEngine{
		Steps: []PendingEndlessAisleClaimModifier{
			&PendingEndlessAisleClaimWindowDaysOffsetAdjuster{Weight: 0.66},
			&PercentPendingEndlessAisleClaimAdjuster{Percent: -24.9},
			&CapPendingEndlessAisleClaimAdjuster{Cap: 12436.0},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 93913.5,
	}
}

// PendingEndlessAisleClaimView how screens and exports show a pending endless aisle claim.
type PendingEndlessAisleClaimView struct {
	CodeText     string
	Name         string
	CurrencyText string
	WindowDays   string
	Checksum     string
	StatusLabel  string
}

func ToPendingEndlessAisleClaimView(item *PendingEndlessAisleClaim) *PendingEndlessAisleClaimView {
	return &PendingEndlessAisleClaimView{
		CodeText:     text.Truncate(item.Code, 64),
		Name:         item.Name,
		CurrencyText: text.Truncate(item.Currency, 40),
		WindowDays:   strconv.Itoa(item.WindowDays),
		Checksum:     item.Checksum,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPendingEndlessAisleClaimViews(items []*PendingEndlessAisleClaim) []*PendingEndlessAisleClaimView {
	views := []*PendingEndlessAisleClaimView{}
	for _, item := range items {
		views = append(views, ToPendingEndlessAisleClaimView(item))
	}
	return views
}

func SumPendingEndlessAisleClaimView(view *PendingEndlessAisleClaimView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return float64(parsedWindowDays), nil
}

// PendingEndlessAisleClaimReport totals of pending endless aisle claims by name.
type PendingEndlessAisleClaimReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PendingEndlessAisleClaimReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PendingEndlessAisleClaimReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"name", "count", "total", "share"})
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

func BuildPendingEndlessAisleClaimReport(title string, items []*PendingEndlessAisleClaim, clockValue clock.Clock) *PendingEndlessAisleClaimReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &PendingEndlessAisleClaimReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PendingEndlessAisleClaimDesk moves pending endless aisle claims through their life cycle and keeps a
// journal of what it did.
type PendingEndlessAisleClaimDesk struct {
	Store     PendingEndlessAisleClaimStore
	Validator *PendingEndlessAisleClaimValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PendingEndlessAisleClaimEngine
}

func (p *PendingEndlessAisleClaimDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PendingEndlessAisleClaimDesk) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending endless aisle claim %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PendingEndlessAisleClaimStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (p *PendingEndlessAisleClaimDesk) Retire(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending endless aisle claim %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PendingEndlessAisleClaimStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (p *PendingEndlessAisleClaimDesk) Score(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("pending endless aisle claim %v not found", code)
	}
	result := p.Engine.Compute(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PendingEndlessAisleClaimDesk) Sweep(cutoff int) int {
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

func NewPendingEndlessAisleClaimDesk(store PendingEndlessAisleClaimStore, clockValue clock.Clock) *PendingEndlessAisleClaimDesk {
	return &PendingEndlessAisleClaimDesk{
		Store:     store,
		Validator: DefaultPendingEndlessAisleClaimValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPendingEndlessAisleClaimEngine(),
	}
}

func PendingEndlessAisleClaimSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

func PendingEndlessAisleClaimWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.52
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func PendingEndlessAisleClaimBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
