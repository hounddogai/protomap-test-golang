package plan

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PreferenceTemplateStatus where a preference template is in its life cycle.
type PreferenceTemplateStatus string

const (
	PreferenceTemplateStatusPlanned    PreferenceTemplateStatus = "planned"
	PreferenceTemplateStatusScheduled  PreferenceTemplateStatus = "scheduled"
	PreferenceTemplateStatusInProgress PreferenceTemplateStatus = "in_progress"
	PreferenceTemplateStatusCompleted  PreferenceTemplateStatus = "completed"
	PreferenceTemplateStatusCancelled  PreferenceTemplateStatus = "cancelled"
)

// PreferenceTemplate is a preference template. Its code is unique within a tenant.
type PreferenceTemplate struct {
	Code       string
	Title      string
	Tags       []string
	Discount   float64
	Segment    string
	FloorValue float64
	CreatedAt  int
	Phone      string
	Weight     float64
	ExpiresAt  int
	Priority   int
	Status     PreferenceTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PreferenceTemplate) IsTerminal() bool {
	switch p.Status {
	case PreferenceTemplateStatusCancelled:
		return true
	}
	return false
}

func (p *PreferenceTemplate) CanMoveTo(next PreferenceTemplateStatus) bool {
	switch p.Status {
	case PreferenceTemplateStatusPlanned:
		return next == PreferenceTemplateStatusCancelled
	case PreferenceTemplateStatusScheduled:
		return next == PreferenceTemplateStatusCompleted
	case PreferenceTemplateStatusInProgress:
		return next == PreferenceTemplateStatusCompleted
	case PreferenceTemplateStatusCompleted:
		switch next {
		case PreferenceTemplateStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (p *PreferenceTemplate) MoveTo(next PreferenceTemplateStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("preference template %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.CreatedAt = int(time.Now().Unix())
	return nil
}

func (p *PreferenceTemplate) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Title)
}

func (p *PreferenceTemplate) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PreferenceTemplate) WeightedTotal() float64 {
	return math.Round((p.Weight+float64(p.Priority))*100) / 100
}

func (p *PreferenceTemplate) Copy() *PreferenceTemplate {
	return &PreferenceTemplate{
		Code:       p.Code,
		Title:      p.Title,
		Tags:       p.Tags,
		Discount:   p.Discount,
		Segment:    p.Segment,
		FloorValue: p.FloorValue,
		CreatedAt:  p.CreatedAt,
		Phone:      p.Phone,
		Weight:     p.Weight,
		ExpiresAt:  p.ExpiresAt,
		Priority:   p.Priority,
		Status:     p.Status,
	}
}

func (p *PreferenceTemplate) GroupKey() string {
	return text.Normalize(p.Segment)
}

// NewPreferenceTemplate starts a preference template in status planned.
func NewPreferenceTemplate(code string, title string) *PreferenceTemplate {
	return &PreferenceTemplate{
		Code:       code,
		Title:      title,
		Tags:       []string{},
		Discount:   0.0,
		Segment:    "",
		FloorValue: 0.0,
		CreatedAt:  0,
		Phone:      "",
		Weight:     0.0,
		ExpiresAt:  0,
		Priority:   0,
		Status:     PreferenceTemplateStatusPlanned,
	}
}

// PreferenceTemplateRule is a rule a preference template must pass. Check returns its problems, or none.
type PreferenceTemplateRule interface {
	Check(item *PreferenceTemplate) []string
}

type PreferenceTemplateRequiredPhoneRule struct {
	Message string
}

var _ PreferenceTemplateRule = (*PreferenceTemplateRequiredPhoneRule)(nil)

func (p *PreferenceTemplateRequiredPhoneRule) Check(item *PreferenceTemplate) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PreferenceTemplateCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ PreferenceTemplateRule = (*PreferenceTemplateCreatedAtRangeRule)(nil)

func (p *PreferenceTemplateCreatedAtRangeRule) Check(item *PreferenceTemplate) []string {
	value := item.CreatedAt
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("created at %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("created at %v is above %v", value, p.Max))
	}
	return problems
}

type PreferenceTemplateCodeLengthRule struct {
	MaxLength int
}

var _ PreferenceTemplateRule = (*PreferenceTemplateCodeLengthRule)(nil)

func (p *PreferenceTemplateCodeLengthRule) Check(item *PreferenceTemplate) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PreferenceTemplateTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ PreferenceTemplateRule = (*PreferenceTemplateTagsLimitRule)(nil)

func (p *PreferenceTemplateTagsLimitRule) Check(item *PreferenceTemplate) []string {
	problems := []string{}
	if len(item.Tags) > p.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), p.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(p.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type PreferenceTemplateFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ PreferenceTemplateRule = (*PreferenceTemplateFloorValueRangeRule)(nil)

func (p *PreferenceTemplateFloorValueRangeRule) Check(item *PreferenceTemplate) []string {
	value := item.FloorValue
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PreferenceTemplateDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ PreferenceTemplateRule = (*PreferenceTemplateDiscountRangeRule)(nil)

func (p *PreferenceTemplateDiscountRangeRule) Check(item *PreferenceTemplate) []string {
	value := item.Discount
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, p.Max))
	}
	return problems
}

// PreferenceTemplateValidator runs every rule of a preference template.
type PreferenceTemplateValidator struct {
	Rules []PreferenceTemplateRule
}

func (p *PreferenceTemplateValidator) Validate(item *PreferenceTemplate) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PreferenceTemplateValidator) RequireValid(item *PreferenceTemplate) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PreferenceTemplateValidator) ValidateAll(items []*PreferenceTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPreferenceTemplateValidator() *PreferenceTemplateValidator {
	return &PreferenceTemplateValidator{
		Rules: []PreferenceTemplateRule{
			&PreferenceTemplateRequiredPhoneRule{Message: "preference template needs a value"},
			&PreferenceTemplateCreatedAtRangeRule{Min: 32, Max: 86400},
			&PreferenceTemplateCodeLengthRule{MaxLength: 1000},
			&PreferenceTemplateTagsLimitRule{MaxCount: 16, Banned: []string{}},
			&PreferenceTemplateFloorValueRangeRule{Min: 3.7, Max: 3676.5},
			&PreferenceTemplateDiscountRangeRule{Min: 1.0, Max: 306.6},
		},
	}
}

// PreferenceTemplateStore keeps preference templates by code.
type PreferenceTemplateStore interface {
	Find(code string) (*PreferenceTemplate, bool)
	Save(item *PreferenceTemplate)
	Remove(code string) bool
	List() []*PreferenceTemplate
}

// MemoryPreferenceTemplateStore keeps records in memory, in the order they were first saved.
type MemoryPreferenceTemplateStore struct {
	Items map[string]*PreferenceTemplate
	Order []string
}

var _ PreferenceTemplateStore = (*MemoryPreferenceTemplateStore)(nil)

func (m *MemoryPreferenceTemplateStore) Find(code string) (*PreferenceTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPreferenceTemplateStore) Save(item *PreferenceTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPreferenceTemplateStore) Remove(code string) bool {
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

func (m *MemoryPreferenceTemplateStore) List() []*PreferenceTemplate {
	out := []*PreferenceTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPreferenceTemplateStore() PreferenceTemplateStore {
	return &MemoryPreferenceTemplateStore{Items: map[string]*PreferenceTemplate{}, Order: []string{}}
}

// CachedPreferenceTemplateStore serves reads from a short-lived cache in front of another store.
type CachedPreferenceTemplateStore struct {
	Inner  PreferenceTemplateStore
	Cache  *cache.TTLCache[*PreferenceTemplate]
	Hits   int
	Misses int
}

var _ PreferenceTemplateStore = (*CachedPreferenceTemplateStore)(nil)

func (c *CachedPreferenceTemplateStore) Find(code string) (*PreferenceTemplate, bool) {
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

func (c *CachedPreferenceTemplateStore) Save(item *PreferenceTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPreferenceTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPreferenceTemplateStore) List() []*PreferenceTemplate {
	return c.Inner.List()
}

func NewCachedPreferenceTemplateStore(inner PreferenceTemplateStore, ttl int, clockValue clock.Clock) PreferenceTemplateStore {
	return &CachedPreferenceTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PreferenceTemplate](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PreferenceTemplateQuery selects preference templates. Empty fields match all.
type PreferenceTemplateQuery struct {
	Segment     string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (p *PreferenceTemplateQuery) Matches(item *PreferenceTemplate) bool {
	if p.Segment != "" && text.Normalize(item.Segment) != text.Normalize(p.Segment) {
		return false
	}
	if item.Discount < p.MinDiscount {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PreferenceTemplateQuery) Apply(items []*PreferenceTemplate) []*PreferenceTemplate {
	matched := collections.Filter(items, func(candidate *PreferenceTemplate) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPreferenceTemplates(store PreferenceTemplateStore, query *PreferenceTemplateQuery) []*PreferenceTemplate {
	return query.Apply(store.List())
}

// PreferenceTemplateService moves preference templates through their life cycle and keeps a journal of what
// it did.
type PreferenceTemplateService struct {
	Store     PreferenceTemplateStore
	Validator *PreferenceTemplateValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PreferenceTemplateService) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PreferenceTemplateService) Open(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("preference template %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PreferenceTemplateStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (p *PreferenceTemplateService) Finish(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("preference template %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PreferenceTemplateStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (p *PreferenceTemplateService) Sweep(cutoff int) int {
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

func NewPreferenceTemplateService(store PreferenceTemplateStore, clockValue clock.Clock) *PreferenceTemplateService {
	return &PreferenceTemplateService{
		Store:     store,
		Validator: DefaultPreferenceTemplateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizePreferenceTemplateCode puts a preference template code in its canonical PT- form.
func NormalizePreferenceTemplateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PT-") {
		return clean
	}
	return fmt.Sprintf("PT-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergePreferenceTemplateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func PreferenceTemplateBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
