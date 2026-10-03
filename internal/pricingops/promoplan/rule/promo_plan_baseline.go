package rule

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

// PromoPlanBaselineStatus where a promo plan baseline is in its life cycle.
type PromoPlanBaselineStatus string

const (
	PromoPlanBaselineStatusDraft     PromoPlanBaselineStatus = "draft"
	PromoPlanBaselineStatusPending   PromoPlanBaselineStatus = "pending"
	PromoPlanBaselineStatusActive    PromoPlanBaselineStatus = "active"
	PromoPlanBaselineStatusSuspended PromoPlanBaselineStatus = "suspended"
	PromoPlanBaselineStatusClosed    PromoPlanBaselineStatus = "closed"
)

// PromoPlanBaseline is a promo plan baseline. Its code is unique within a tenant.
type PromoPlanBaseline struct {
	Code       string
	Title      string
	Phone      string
	CreatedAt  int
	Attempts   int
	Summary    string
	PackSize   int
	FloorValue float64
	Discount   float64
	Region     string
	Status     PromoPlanBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PromoPlanBaseline) IsTerminal() bool {
	switch p.Status {
	case PromoPlanBaselineStatusClosed:
		return true
	}
	return false
}

func (p *PromoPlanBaseline) CanMoveTo(next PromoPlanBaselineStatus) bool {
	switch p.Status {
	case PromoPlanBaselineStatusDraft:
		switch next {
		case PromoPlanBaselineStatusActive:
			return true
		}
		return false
	case PromoPlanBaselineStatusPending:
		switch next {
		case PromoPlanBaselineStatusActive:
			return true
		}
		return false
	case PromoPlanBaselineStatusActive:
		return next == PromoPlanBaselineStatusSuspended
	case PromoPlanBaselineStatusSuspended:
		switch next {
		case PromoPlanBaselineStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (p *PromoPlanBaseline) MoveTo(next PromoPlanBaselineStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("promo plan baseline %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.CreatedAt = int(time.Now().Unix())
	return nil
}

func (p *PromoPlanBaseline) Label() string {
	return fmt.Sprintf("%v %v", "promo plan baseline", p.Code)
}

func (p *PromoPlanBaseline) EffectiveValue() float64 {
	return math.Round(p.Discount*float64(p.CreatedAt)*100) / 100
}

func (p *PromoPlanBaseline) Copy() *PromoPlanBaseline {
	return &PromoPlanBaseline{
		Code:       p.Code,
		Title:      p.Title,
		Phone:      p.Phone,
		CreatedAt:  p.CreatedAt,
		Attempts:   p.Attempts,
		Summary:    p.Summary,
		PackSize:   p.PackSize,
		FloorValue: p.FloorValue,
		Discount:   p.Discount,
		Region:     p.Region,
		Status:     p.Status,
	}
}

func (p *PromoPlanBaseline) GroupKey() string {
	return text.Normalize(p.Region)
}

// NewPromoPlanBaseline starts a promo plan baseline in status draft.
func NewPromoPlanBaseline(code string, title string) *PromoPlanBaseline {
	return &PromoPlanBaseline{
		Code:       code,
		Title:      title,
		Phone:      "",
		CreatedAt:  0,
		Attempts:   0,
		Summary:    "",
		PackSize:   0,
		FloorValue: 0.0,
		Discount:   0.0,
		Region:     "",
		Status:     PromoPlanBaselineStatusDraft,
	}
}

// PromoPlanBaselineRule is a rule a promo plan baseline must pass. Check returns its problems, or none.
type PromoPlanBaselineRule interface {
	Check(item *PromoPlanBaseline) []string
}

type PromoPlanBaselineFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ PromoPlanBaselineRule = (*PromoPlanBaselineFloorValueRangeRule)(nil)

func (p *PromoPlanBaselineFloorValueRangeRule) Check(item *PromoPlanBaseline) []string {
	value := item.FloorValue
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PromoPlanBaselinePackSizeRangeRule struct {
	Min int
	Max int
}

var _ PromoPlanBaselineRule = (*PromoPlanBaselinePackSizeRangeRule)(nil)

func (p *PromoPlanBaselinePackSizeRangeRule) Check(item *PromoPlanBaseline) []string {
	value := item.PackSize
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, p.Max))
	}
	return problems
}

type PromoPlanBaselineAttemptsRangeRule struct {
	Min int
	Max int
}

var _ PromoPlanBaselineRule = (*PromoPlanBaselineAttemptsRangeRule)(nil)

func (p *PromoPlanBaselineAttemptsRangeRule) Check(item *PromoPlanBaseline) []string {
	value := item.Attempts
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, p.Max))
	}
	return problems
}

type PromoPlanBaselineRequiredPhoneRule struct {
	Message string
}

var _ PromoPlanBaselineRule = (*PromoPlanBaselineRequiredPhoneRule)(nil)

func (p *PromoPlanBaselineRequiredPhoneRule) Check(item *PromoPlanBaseline) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PromoPlanBaselinePhoneLengthRule struct {
	MaxLength int
}

var _ PromoPlanBaselineRule = (*PromoPlanBaselinePhoneLengthRule)(nil)

func (p *PromoPlanBaselinePhoneLengthRule) Check(item *PromoPlanBaseline) []string {
	size := len(item.Phone)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PromoPlanBaselineTitleLengthRule struct {
	MaxLength int
}

var _ PromoPlanBaselineRule = (*PromoPlanBaselineTitleLengthRule)(nil)

func (p *PromoPlanBaselineTitleLengthRule) Check(item *PromoPlanBaseline) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PromoPlanBaselineValidator runs every rule of a promo plan baseline.
type PromoPlanBaselineValidator struct {
	Rules []PromoPlanBaselineRule
}

func (p *PromoPlanBaselineValidator) Validate(item *PromoPlanBaseline) []string {
	problems := []string{}
	for _, ruleValue := range p.Rules {
		for _, problem := range ruleValue.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PromoPlanBaselineValidator) RequireValid(item *PromoPlanBaseline) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PromoPlanBaselineValidator) ValidateAll(items []*PromoPlanBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPromoPlanBaselineValidator() *PromoPlanBaselineValidator {
	return &PromoPlanBaselineValidator{
		Rules: []PromoPlanBaselineRule{
			&PromoPlanBaselineFloorValueRangeRule{Min: 0.5, Max: 4908.5},
			&PromoPlanBaselinePackSizeRangeRule{Min: 3600, Max: 3600},
			&PromoPlanBaselineAttemptsRangeRule{Min: 32, Max: 1000},
			&PromoPlanBaselineRequiredPhoneRule{Message: "promo plan baseline needs this field"},
			&PromoPlanBaselinePhoneLengthRule{MaxLength: 1000},
			&PromoPlanBaselineTitleLengthRule{MaxLength: 255},
		},
	}
}

// PromoPlanBaselineStore keeps promo plan baselines by code.
type PromoPlanBaselineStore interface {
	Find(code string) (*PromoPlanBaseline, bool)
	Save(item *PromoPlanBaseline)
	Remove(code string) bool
	List() []*PromoPlanBaseline
}

// MemoryPromoPlanBaselineStore keeps records in memory, in the order they were first saved.
type MemoryPromoPlanBaselineStore struct {
	Items map[string]*PromoPlanBaseline
	Order []string
}

var _ PromoPlanBaselineStore = (*MemoryPromoPlanBaselineStore)(nil)

func (m *MemoryPromoPlanBaselineStore) Find(code string) (*PromoPlanBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPromoPlanBaselineStore) Save(item *PromoPlanBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPromoPlanBaselineStore) Remove(code string) bool {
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

func (m *MemoryPromoPlanBaselineStore) List() []*PromoPlanBaseline {
	out := []*PromoPlanBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPromoPlanBaselineStore() PromoPlanBaselineStore {
	return &MemoryPromoPlanBaselineStore{Items: map[string]*PromoPlanBaseline{}, Order: []string{}}
}

// CachedPromoPlanBaselineStore serves reads from a short-lived cache in front of another store.
type CachedPromoPlanBaselineStore struct {
	Inner  PromoPlanBaselineStore
	Cache  *cache.TTLCache[*PromoPlanBaseline]
	Hits   int
	Misses int
}

var _ PromoPlanBaselineStore = (*CachedPromoPlanBaselineStore)(nil)

func (c *CachedPromoPlanBaselineStore) Find(code string) (*PromoPlanBaseline, bool) {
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

func (c *CachedPromoPlanBaselineStore) Save(item *PromoPlanBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPromoPlanBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPromoPlanBaselineStore) List() []*PromoPlanBaseline {
	return c.Inner.List()
}

func NewCachedPromoPlanBaselineStore(inner PromoPlanBaselineStore, ttl int, clockValue clock.Clock) PromoPlanBaselineStore {
	return &CachedPromoPlanBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PromoPlanBaseline](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PromoPlanBaselineQuery selects promo plan baselines. Empty fields match all.
type PromoPlanBaselineQuery struct {
	Region      string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (p *PromoPlanBaselineQuery) Matches(item *PromoPlanBaseline) bool {
	if p.Region != "" && text.Normalize(item.Region) != text.Normalize(p.Region) {
		return false
	}
	if item.PackSize < p.MinPackSize {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PromoPlanBaselineQuery) Apply(items []*PromoPlanBaseline) []*PromoPlanBaseline {
	matched := collections.Filter(items, func(candidate *PromoPlanBaseline) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPromoPlanBaselines(store PromoPlanBaselineStore, query *PromoPlanBaselineQuery) []*PromoPlanBaseline {
	return query.Apply(store.List())
}

// PromoPlanBaselineView how screens and exports show a promo plan baseline.
type PromoPlanBaselineView struct {
	Code           string
	Title          string
	Phone          string
	CreatedAt      string
	Attempts       string
	Summary        string
	PackSize       string
	FloorValueText string
	Discount       string
	Region         string
	StatusLabel    string
}

func ToPromoPlanBaselineView(item *PromoPlanBaseline) *PromoPlanBaselineView {
	return &PromoPlanBaselineView{
		Code:           item.Code,
		Title:          text.Truncate(item.Title, 80),
		Phone:          item.Phone,
		CreatedAt:      strconv.Itoa(item.CreatedAt),
		Attempts:       strconv.Itoa(item.Attempts),
		Summary:        item.Summary,
		PackSize:       strconv.Itoa(item.PackSize),
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Discount:       strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Region:         item.Region,
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToPromoPlanBaselineViews(items []*PromoPlanBaseline) []*PromoPlanBaselineView {
	views := []*PromoPlanBaselineView{}
	for _, item := range items {
		views = append(views, ToPromoPlanBaselineView(item))
	}
	return views
}

func SumPromoPlanBaselineView(view *PromoPlanBaselineView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return float64(parsedCreatedAt) + float64(parsedAttempts) + float64(parsedPackSize), nil
}

// PromoPlanBaselineReport totals of promo plan baselines by region.
type PromoPlanBaselineReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PromoPlanBaselineReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PromoPlanBaselineReport) Render() string {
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

func BuildPromoPlanBaselineReport(title string, items []*PromoPlanBaseline, clockValue clock.Clock) *PromoPlanBaselineReport {
	groups := collections.GroupBy(items, func(entry *PromoPlanBaseline) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PromoPlanBaseline) float64 { return entry.EffectiveValue() })*100) / 100
		counts[key] = len(members)
	}
	return &PromoPlanBaselineReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PromoPlanBaselineWorkflow moves promo plan baselines through their life cycle and keeps a journal of what
// it did.
type PromoPlanBaselineWorkflow struct {
	Store     PromoPlanBaselineStore
	Validator *PromoPlanBaselineValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PromoPlanBaselineWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PromoPlanBaselineWorkflow) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("promo plan baseline %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PromoPlanBaselineStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (p *PromoPlanBaselineWorkflow) Settle(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("promo plan baseline %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PromoPlanBaselineStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (p *PromoPlanBaselineWorkflow) Audit(cutoff int) int {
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

func NewPromoPlanBaselineWorkflow(store PromoPlanBaselineStore, clockValue clock.Clock) *PromoPlanBaselineWorkflow {
	return &PromoPlanBaselineWorkflow{
		Store:     store,
		Validator: DefaultPromoPlanBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// PromoPlanBaselineBudgetFit counts how many amounts fit in a budget of 33290.0, in order.
func PromoPlanBaselineBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 33290.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergePromoPlanBaselineLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizePromoPlanBaselineCode puts a promo plan baseline code in its canonical PPB- form.
func NormalizePromoPlanBaselineCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PPB-") {
		return clean
	}
	return fmt.Sprintf("PPB-%v", strings.ReplaceAll(clean, " ", "-"))
}
