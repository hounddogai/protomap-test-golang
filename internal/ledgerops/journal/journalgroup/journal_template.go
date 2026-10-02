package journalgroup

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// JournalTemplateStatus where a journal template is in its life cycle.
type JournalTemplateStatus string

const (
	JournalTemplateStatusCreated   JournalTemplateStatus = "created"
	JournalTemplateStatusValidated JournalTemplateStatus = "validated"
	JournalTemplateStatusPublished JournalTemplateStatus = "published"
	JournalTemplateStatusRetired   JournalTemplateStatus = "retired"
)

// JournalTemplate is a journal template as the journal team keeps it.
type JournalTemplate struct {
	Code        string
	Title       string
	Checksum    string
	Brand       string
	ExternalRef string
	Pinned      bool
	Margin      float64
	Status      JournalTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (j *JournalTemplate) IsTerminal() bool {
	switch j.Status {
	case JournalTemplateStatusRetired:
		return true
	}
	return false
}

func (j *JournalTemplate) CanMoveTo(next JournalTemplateStatus) bool {
	switch j.Status {
	case JournalTemplateStatusCreated:
		switch next {
		case JournalTemplateStatusPublished, JournalTemplateStatusRetired:
			return true
		}
		return false
	case JournalTemplateStatusValidated:
		switch next {
		case JournalTemplateStatusPublished, JournalTemplateStatusRetired:
			return true
		}
		return false
	case JournalTemplateStatusPublished:
		switch next {
		case JournalTemplateStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (j *JournalTemplate) MoveTo(next JournalTemplateStatus) error {
	if !j.CanMoveTo(next) {
		return fmt.Errorf("journal template %v cannot move from %v to %v", j.Code, j.Status, next)
	}
	j.Status = next
	return nil
}

func (j *JournalTemplate) Label() string {
	return fmt.Sprintf("%v %v", "journal template", j.Code)
}

func (j *JournalTemplate) MeasuredValue() float64 {
	return j.Margin
}

func (j *JournalTemplate) Copy() *JournalTemplate {
	return &JournalTemplate{
		Code:        j.Code,
		Title:       j.Title,
		Checksum:    j.Checksum,
		Brand:       j.Brand,
		ExternalRef: j.ExternalRef,
		Pinned:      j.Pinned,
		Margin:      j.Margin,
		Status:      j.Status,
	}
}

func (j *JournalTemplate) GroupKey() string {
	return text.Normalize(j.Title)
}

// NewJournalTemplate starts a journal template in status created.
func NewJournalTemplate(code string, title string) *JournalTemplate {
	return &JournalTemplate{
		Code:        code,
		Title:       title,
		Checksum:    "",
		Brand:       "",
		ExternalRef: "",
		Pinned:      false,
		Margin:      0.0,
		Status:      JournalTemplateStatusCreated,
	}
}

// JournalTemplateRule is a rule a journal template must pass. Check returns its problems, or none.
type JournalTemplateRule interface {
	Check(item *JournalTemplate) []string
}

type JournalTemplateRequiredChecksumRule struct {
	Message string
}

var _ JournalTemplateRule = (*JournalTemplateRequiredChecksumRule)(nil)

func (j *JournalTemplateRequiredChecksumRule) Check(item *JournalTemplate) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{j.Message}
	}
	return []string{}
}

type JournalTemplateRequiredBrandRule struct {
	Message string
}

var _ JournalTemplateRule = (*JournalTemplateRequiredBrandRule)(nil)

func (j *JournalTemplateRequiredBrandRule) Check(item *JournalTemplate) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{j.Message}
	}
	return []string{}
}

type JournalTemplateAllowedCodeRule struct {
	Allowed []string
}

var _ JournalTemplateRule = (*JournalTemplateAllowedCodeRule)(nil)

func (j *JournalTemplateAllowedCodeRule) Check(item *JournalTemplate) []string {
	if len(j.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(j.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is inconsistent", item.Code)}
	}
	return []string{}
}

// JournalTemplateValidator runs every rule of a journal template.
type JournalTemplateValidator struct {
	Rules []JournalTemplateRule
}

func (j *JournalTemplateValidator) Validate(item *JournalTemplate) []string {
	problems := []string{}
	for _, rule := range j.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (j *JournalTemplateValidator) RequireValid(item *JournalTemplate) error {
	problems := j.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (j *JournalTemplateValidator) ValidateAll(items []*JournalTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := j.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultJournalTemplateValidator() *JournalTemplateValidator {
	return &JournalTemplateValidator{
		Rules: []JournalTemplateRule{
			&JournalTemplateRequiredChecksumRule{Message: "journal template needs a value"},
			&JournalTemplateRequiredBrandRule{Message: "journal template needs an entry"},
			&JournalTemplateAllowedCodeRule{Allowed: []string{"default", "global", "rolling"}},
		},
	}
}

// JournalTemplateStore keeps journal templates by code.
type JournalTemplateStore interface {
	Find(code string) (*JournalTemplate, bool)
	Save(item *JournalTemplate)
	Remove(code string) bool
	List() []*JournalTemplate
}

// MemoryJournalTemplateStore keeps records in memory, in the order they were first saved.
type MemoryJournalTemplateStore struct {
	Items map[string]*JournalTemplate
	Order []string
}

var _ JournalTemplateStore = (*MemoryJournalTemplateStore)(nil)

func (m *MemoryJournalTemplateStore) Find(code string) (*JournalTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryJournalTemplateStore) Save(item *JournalTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryJournalTemplateStore) Remove(code string) bool {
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

func (m *MemoryJournalTemplateStore) List() []*JournalTemplate {
	out := []*JournalTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryJournalTemplateStore() JournalTemplateStore {
	return &MemoryJournalTemplateStore{Items: map[string]*JournalTemplate{}, Order: []string{}}
}

// CachedJournalTemplateStore serves reads from a short-lived cache in front of another store.
type CachedJournalTemplateStore struct {
	Inner  JournalTemplateStore
	Cache  *cache.TTLCache[*JournalTemplate]
	Hits   int
	Misses int
}

var _ JournalTemplateStore = (*CachedJournalTemplateStore)(nil)

func (c *CachedJournalTemplateStore) Find(code string) (*JournalTemplate, bool) {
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

func (c *CachedJournalTemplateStore) Save(item *JournalTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedJournalTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedJournalTemplateStore) List() []*JournalTemplate {
	return c.Inner.List()
}

func NewCachedJournalTemplateStore(inner JournalTemplateStore, ttl int, clockValue clock.Clock) JournalTemplateStore {
	return &CachedJournalTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*JournalTemplate](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// JournalTemplateQuery selects journal templates. Empty fields match all.
type JournalTemplateQuery struct {
	Title     string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (j *JournalTemplateQuery) Matches(item *JournalTemplate) bool {
	if j.Title != "" && text.Normalize(item.Title) != text.Normalize(j.Title) {
		return false
	}
	if item.Margin < j.MinMargin {
		return false
	}
	if len(j.Statuses) > 0 && !slices.Contains(j.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (j *JournalTemplateQuery) Apply(items []*JournalTemplate) []*JournalTemplate {
	matched := collections.Filter(items, func(candidate *JournalTemplate) bool { return j.Matches(candidate) })
	if j.Limit > 0 && len(matched) > j.Limit {
		return collections.Take(matched, j.Limit)
	}
	return matched
}

func FindJournalTemplates(store JournalTemplateStore, query *JournalTemplateQuery) []*JournalTemplate {
	return query.Apply(store.List())
}

// JournalTemplateFactor is one step of the journal template calculation.
type JournalTemplateFactor interface {
	Describe() string
	Adjust(item *JournalTemplate, value float64) float64
}

type RoundingJournalTemplateAdjuster struct {
	Step float64
}

var _ JournalTemplateFactor = (*RoundingJournalTemplateAdjuster)(nil)

func (r *RoundingJournalTemplateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingJournalTemplateAdjuster) Adjust(item *JournalTemplate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapJournalTemplateAdjuster struct {
	Cap float64
}

var _ JournalTemplateFactor = (*CapJournalTemplateAdjuster)(nil)

func (c *CapJournalTemplateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapJournalTemplateAdjuster) Adjust(item *JournalTemplate, value float64) float64 {
	return min(value, c.Cap)
}

type PercentJournalTemplateAdjuster struct {
	Percent float64
}

var _ JournalTemplateFactor = (*PercentJournalTemplateAdjuster)(nil)

func (p *PercentJournalTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentJournalTemplateAdjuster) Adjust(item *JournalTemplate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type JournalTemplateMarginOffsetAdjuster struct {
	Weight float64
}

var _ JournalTemplateFactor = (*JournalTemplateMarginOffsetAdjuster)(nil)

func (j *JournalTemplateMarginOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin times %v", j.Weight)
}

func (j *JournalTemplateMarginOffsetAdjuster) Adjust(item *JournalTemplate, value float64) float64 {
	return value + item.Margin*j.Weight
}

// JournalTemplateEngine runs the journal template steps in order and keeps a trace of each.
type JournalTemplateEngine struct {
	Steps   []JournalTemplateFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (j *JournalTemplateEngine) Compute(item *JournalTemplate) float64 {
	current := item.MeasuredValue()
	j.Trace = []string{}
	for index := range len(j.Steps) {
		step := j.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			j.Trace = append(j.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < j.Floor {
		return j.Floor
	}
	if current > j.Ceiling {
		return j.Ceiling
	}
	return current
}

func (j *JournalTemplateEngine) Explain() string {
	return strings.Join(j.Trace, "\n")
}

func (j *JournalTemplateEngine) EvaluateAll(items []*JournalTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = j.Compute(item)
	}
	return results
}

func DefaultJournalTemplateEngine() *JournalTemplateEngine {
	return &JournalTemplateEngine{
		Steps: []JournalTemplateFactor{
			&RoundingJournalTemplateAdjuster{Step: 5.0},
			&CapJournalTemplateAdjuster{Cap: 34461.0},
			&PercentJournalTemplateAdjuster{Percent: -18.2},
			&JournalTemplateMarginOffsetAdjuster{Weight: 0.28},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 66488.8,
	}
}

// JournalTemplateView how screens and exports show a journal template.
type JournalTemplateView struct {
	Code        string
	TitleText   string
	Checksum    string
	BrandText   string
	ExternalRef string
	PinnedText  string
	Margin      string
	StatusLabel string
}

func ToJournalTemplateView(item *JournalTemplate) *JournalTemplateView {
	return &JournalTemplateView{
		Code:        item.Code,
		TitleText:   text.Truncate(item.Title, 64),
		Checksum:    item.Checksum,
		BrandText:   text.Truncate(item.Brand, 40),
		ExternalRef: item.ExternalRef,
		PinnedText:  fmt.Sprintf("%v", item.Pinned),
		Margin:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToJournalTemplateViews(items []*JournalTemplate) []*JournalTemplateView {
	views := []*JournalTemplateView{}
	for _, item := range items {
		views = append(views, ToJournalTemplateView(item))
	}
	return views
}

func SumJournalTemplateView(view *JournalTemplateView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return parsedMargin, nil
}

// JournalTemplateWorkflow moves journal templates through their life cycle and keeps a journal of what it
// did.
type JournalTemplateWorkflow struct {
	Store     JournalTemplateStore
	Validator *JournalTemplateValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *JournalTemplateEngine
}

func (j *JournalTemplateWorkflow) note(message string) {
	j.Journal = append(j.Journal, fmt.Sprintf("%v %v", j.Clock.Now(), message))
}

func (j *JournalTemplateWorkflow) Open(code string) error {
	item, ok := j.Store.Find(code)
	if !ok {
		return fmt.Errorf("journal template %v not found", code)
	}
	if err := j.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(JournalTemplateStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	j.Store.Save(item)
	j.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (j *JournalTemplateWorkflow) Finish(code string, reason string) error {
	item, ok := j.Store.Find(code)
	if !ok {
		return fmt.Errorf("journal template %v not found", code)
	}
	if item.IsTerminal() {
		j.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(JournalTemplateStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	j.Store.Save(item)
	j.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (j *JournalTemplateWorkflow) Estimate(code string) (float64, error) {
	item, ok := j.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("journal template %v not found", code)
	}
	result := j.Engine.Compute(item)
	j.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (j *JournalTemplateWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range j.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := j.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		j.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewJournalTemplateWorkflow(store JournalTemplateStore, clockValue clock.Clock) *JournalTemplateWorkflow {
	return &JournalTemplateWorkflow{
		Store:     store,
		Validator: DefaultJournalTemplateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultJournalTemplateEngine(),
	}
}

func MergeJournalTemplateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// JournalTemplateBudgetFit counts how many amounts fit in a budget of 68741.0, in order.
func JournalTemplateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 68741.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
