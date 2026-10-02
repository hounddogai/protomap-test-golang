package rollup

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultCurbsideVarianceStatus where a default curbside variance is in its life cycle.
type DefaultCurbsideVarianceStatus string

const (
	DefaultCurbsideVarianceStatusCreated   DefaultCurbsideVarianceStatus = "created"
	DefaultCurbsideVarianceStatusValidated DefaultCurbsideVarianceStatus = "validated"
	DefaultCurbsideVarianceStatusPublished DefaultCurbsideVarianceStatus = "published"
	DefaultCurbsideVarianceStatusRetired   DefaultCurbsideVarianceStatus = "retired"
)

// DefaultCurbsideVariance is a default curbside variance as the curbside team keeps it.
type DefaultCurbsideVariance struct {
	Code        string
	Title       string
	ExternalRef string
	TaxCode     string
	Channel     string
	Brand       string
	Approved    bool
	WindowDays  int
	Status      DefaultCurbsideVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultCurbsideVariance) IsTerminal() bool {
	switch d.Status {
	case DefaultCurbsideVarianceStatusRetired:
		return true
	}
	return false
}

func (d *DefaultCurbsideVariance) CanMoveTo(next DefaultCurbsideVarianceStatus) bool {
	switch d.Status {
	case DefaultCurbsideVarianceStatusCreated:
		return next == DefaultCurbsideVarianceStatusPublished || next == DefaultCurbsideVarianceStatusRetired
	case DefaultCurbsideVarianceStatusValidated:
		switch next {
		case DefaultCurbsideVarianceStatusRetired:
			return true
		}
		return false
	case DefaultCurbsideVarianceStatusPublished:
		switch next {
		case DefaultCurbsideVarianceStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultCurbsideVariance) MoveTo(next DefaultCurbsideVarianceStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default curbside variance %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultCurbsideVariance) Label() string {
	return fmt.Sprintf("%v [%v]", d.Code, d.Title)
}

func (d *DefaultCurbsideVariance) MeasuredValue() float64 {
	return float64(d.WindowDays)
}

func (d *DefaultCurbsideVariance) Copy() *DefaultCurbsideVariance {
	return &DefaultCurbsideVariance{
		Code:        d.Code,
		Title:       d.Title,
		ExternalRef: d.ExternalRef,
		TaxCode:     d.TaxCode,
		Channel:     d.Channel,
		Brand:       d.Brand,
		Approved:    d.Approved,
		WindowDays:  d.WindowDays,
		Status:      d.Status,
	}
}

func (d *DefaultCurbsideVariance) GroupKey() string {
	return text.Normalize(d.Channel)
}

// NewDefaultCurbsideVariance starts a default curbside variance in status created.
func NewDefaultCurbsideVariance(code string, title string) *DefaultCurbsideVariance {
	return &DefaultCurbsideVariance{
		Code:        code,
		Title:       title,
		ExternalRef: "",
		TaxCode:     "",
		Channel:     "",
		Brand:       "",
		Approved:    false,
		WindowDays:  0,
		Status:      DefaultCurbsideVarianceStatusCreated,
	}
}

// DefaultCurbsideVarianceRule is a rule a default curbside variance must pass. Check returns its problems, or
// none.
type DefaultCurbsideVarianceRule interface {
	Check(item *DefaultCurbsideVariance) []string
}

type DefaultCurbsideVarianceRequiredTaxCodeRule struct {
	Message string
}

var _ DefaultCurbsideVarianceRule = (*DefaultCurbsideVarianceRequiredTaxCodeRule)(nil)

func (d *DefaultCurbsideVarianceRequiredTaxCodeRule) Check(item *DefaultCurbsideVariance) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultCurbsideVarianceCodeLengthRule struct {
	MaxLength int
}

var _ DefaultCurbsideVarianceRule = (*DefaultCurbsideVarianceCodeLengthRule)(nil)

func (d *DefaultCurbsideVarianceCodeLengthRule) Check(item *DefaultCurbsideVariance) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultCurbsideVarianceTitleLengthRule struct {
	MaxLength int
}

var _ DefaultCurbsideVarianceRule = (*DefaultCurbsideVarianceTitleLengthRule)(nil)

func (d *DefaultCurbsideVarianceTitleLengthRule) Check(item *DefaultCurbsideVariance) []string {
	size := len(item.Title)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DefaultCurbsideVarianceValidator runs every rule of a default curbside variance.
type DefaultCurbsideVarianceValidator struct {
	Rules []DefaultCurbsideVarianceRule
}

func (d *DefaultCurbsideVarianceValidator) Validate(item *DefaultCurbsideVariance) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DefaultCurbsideVarianceValidator) RequireValid(item *DefaultCurbsideVariance) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultCurbsideVarianceValidator) ValidateAll(items []*DefaultCurbsideVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultCurbsideVarianceValidator() *DefaultCurbsideVarianceValidator {
	return &DefaultCurbsideVarianceValidator{
		Rules: []DefaultCurbsideVarianceRule{
			&DefaultCurbsideVarianceRequiredTaxCodeRule{Message: "default curbside variance needs an entry"},
			&DefaultCurbsideVarianceCodeLengthRule{MaxLength: 1000},
			&DefaultCurbsideVarianceTitleLengthRule{MaxLength: 32},
		},
	}
}

// DefaultCurbsideVarianceStore keeps default curbside variances by code.
type DefaultCurbsideVarianceStore interface {
	Find(code string) (*DefaultCurbsideVariance, bool)
	Save(item *DefaultCurbsideVariance)
	Remove(code string) bool
	List() []*DefaultCurbsideVariance
}

// MemoryDefaultCurbsideVarianceStore keeps records in memory, in the order they were first saved.
type MemoryDefaultCurbsideVarianceStore struct {
	Items map[string]*DefaultCurbsideVariance
	Order []string
}

var _ DefaultCurbsideVarianceStore = (*MemoryDefaultCurbsideVarianceStore)(nil)

func (m *MemoryDefaultCurbsideVarianceStore) Find(code string) (*DefaultCurbsideVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultCurbsideVarianceStore) Save(item *DefaultCurbsideVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultCurbsideVarianceStore) Remove(code string) bool {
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

func (m *MemoryDefaultCurbsideVarianceStore) List() []*DefaultCurbsideVariance {
	out := []*DefaultCurbsideVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultCurbsideVarianceStore() DefaultCurbsideVarianceStore {
	return &MemoryDefaultCurbsideVarianceStore{Items: map[string]*DefaultCurbsideVariance{}, Order: []string{}}
}

// CachedDefaultCurbsideVarianceStore serves reads from a short-lived cache in front of another store.
type CachedDefaultCurbsideVarianceStore struct {
	Inner  DefaultCurbsideVarianceStore
	Cache  *cache.TTLCache[*DefaultCurbsideVariance]
	Hits   int
	Misses int
}

var _ DefaultCurbsideVarianceStore = (*CachedDefaultCurbsideVarianceStore)(nil)

func (c *CachedDefaultCurbsideVarianceStore) Find(code string) (*DefaultCurbsideVariance, bool) {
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

func (c *CachedDefaultCurbsideVarianceStore) Save(item *DefaultCurbsideVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultCurbsideVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultCurbsideVarianceStore) List() []*DefaultCurbsideVariance {
	return c.Inner.List()
}

func NewCachedDefaultCurbsideVarianceStore(inner DefaultCurbsideVarianceStore, ttl int, clockValue clock.Clock) DefaultCurbsideVarianceStore {
	return &CachedDefaultCurbsideVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultCurbsideVariance](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultCurbsideVarianceQuery selects default curbside variances. Empty fields match all.
type DefaultCurbsideVarianceQuery struct {
	Channel       string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (d *DefaultCurbsideVarianceQuery) Matches(item *DefaultCurbsideVariance) bool {
	if d.Channel != "" && text.Normalize(item.Channel) != text.Normalize(d.Channel) {
		return false
	}
	if item.WindowDays < d.MinWindowDays {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultCurbsideVarianceQuery) Apply(items []*DefaultCurbsideVariance) []*DefaultCurbsideVariance {
	matched := collections.Filter(items, func(candidate *DefaultCurbsideVariance) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultCurbsideVariances(store DefaultCurbsideVarianceStore, query *DefaultCurbsideVarianceQuery) []*DefaultCurbsideVariance {
	return query.Apply(store.List())
}

// DefaultCurbsideVarianceModifier is one step of the default curbside variance calculation.
type DefaultCurbsideVarianceModifier interface {
	Describe() string
	Adjust(item *DefaultCurbsideVariance, value float64) float64
}

type CapDefaultCurbsideVarianceAdjuster struct {
	Cap float64
}

var _ DefaultCurbsideVarianceModifier = (*CapDefaultCurbsideVarianceAdjuster)(nil)

func (c *CapDefaultCurbsideVarianceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultCurbsideVarianceAdjuster) Adjust(item *DefaultCurbsideVariance, value float64) float64 {
	return min(value, c.Cap)
}

type PercentDefaultCurbsideVarianceAdjuster struct {
	Percent float64
}

var _ DefaultCurbsideVarianceModifier = (*PercentDefaultCurbsideVarianceAdjuster)(nil)

func (p *PercentDefaultCurbsideVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDefaultCurbsideVarianceAdjuster) Adjust(item *DefaultCurbsideVariance, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type DefaultCurbsideVarianceWindowDaysOffsetAdjuster struct {
	Weight float64
}

var _ DefaultCurbsideVarianceModifier = (*DefaultCurbsideVarianceWindowDaysOffsetAdjuster)(nil)

func (d *DefaultCurbsideVarianceWindowDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus window days times %v", d.Weight)
}

func (d *DefaultCurbsideVarianceWindowDaysOffsetAdjuster) Adjust(item *DefaultCurbsideVariance, value float64) float64 {
	return value + float64(item.WindowDays)*d.Weight
}

// DefaultCurbsideVarianceEngine runs the default curbside variance steps in order and keeps a trace of each.
type DefaultCurbsideVarianceEngine struct {
	Steps   []DefaultCurbsideVarianceModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultCurbsideVarianceEngine) Compute(item *DefaultCurbsideVariance) float64 {
	current := item.MeasuredValue()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DefaultCurbsideVarianceEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultCurbsideVarianceEngine) EvaluateAll(items []*DefaultCurbsideVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Compute(item)
	}
	return results
}

func DefaultDefaultCurbsideVarianceEngine() *DefaultCurbsideVarianceEngine {
	return &DefaultCurbsideVarianceEngine{
		Steps: []DefaultCurbsideVarianceModifier{
			&CapDefaultCurbsideVarianceAdjuster{Cap: 35016.0},
			&PercentDefaultCurbsideVarianceAdjuster{Percent: 18.5},
			&DefaultCurbsideVarianceWindowDaysOffsetAdjuster{Weight: 0.28},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 15708.4,
	}
}

// DefaultCurbsideVarianceView how screens and exports show a default curbside variance.
type DefaultCurbsideVarianceView struct {
	Code            string
	Title           string
	ExternalRefText string
	TaxCode         string
	Channel         string
	Brand           string
	Approved        string
	WindowDaysText  string
	StatusLabel     string
}

func ToDefaultCurbsideVarianceView(item *DefaultCurbsideVariance) *DefaultCurbsideVarianceView {
	return &DefaultCurbsideVarianceView{
		Code:            text.Truncate(item.Code, 120),
		Title:           item.Title,
		ExternalRefText: text.Truncate(item.ExternalRef, 64),
		TaxCode:         item.TaxCode,
		Channel:         item.Channel,
		Brand:           text.Truncate(item.Brand, 80),
		Approved:        fmt.Sprintf("%v", item.Approved),
		WindowDaysText:  strconv.Itoa(item.WindowDays),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultCurbsideVarianceViews(items []*DefaultCurbsideVariance) []*DefaultCurbsideVarianceView {
	views := []*DefaultCurbsideVarianceView{}
	for _, item := range items {
		views = append(views, ToDefaultCurbsideVarianceView(item))
	}
	return views
}

func SumDefaultCurbsideVarianceView(view *DefaultCurbsideVarianceView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return float64(parsedWindowDays), nil
}

// DefaultCurbsideVarianceService moves default curbside variances through their life cycle and keeps a
// journal of what it did.
type DefaultCurbsideVarianceService struct {
	Store     DefaultCurbsideVarianceStore
	Validator *DefaultCurbsideVarianceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DefaultCurbsideVarianceEngine
}

func (d *DefaultCurbsideVarianceService) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DefaultCurbsideVarianceService) Open(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default curbside variance %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DefaultCurbsideVarianceStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (d *DefaultCurbsideVarianceService) Finish(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default curbside variance %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DefaultCurbsideVarianceStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (d *DefaultCurbsideVarianceService) Evaluate(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("default curbside variance %v not found", code)
	}
	result := d.Engine.Compute(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DefaultCurbsideVarianceService) Scan(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDefaultCurbsideVarianceService(store DefaultCurbsideVarianceStore, clockValue clock.Clock) *DefaultCurbsideVarianceService {
	return &DefaultCurbsideVarianceService{
		Store:     store,
		Validator: DefaultDefaultCurbsideVarianceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDefaultCurbsideVarianceEngine(),
	}
}

// ClassifyDefaultCurbsideVariance names the band a default curbside variance score falls in.
func ClassifyDefaultCurbsideVariance(score float64) string {
	if score < 80.5 {
		return "medium"
	}
	if score < 92.0 {
		return "minimal"
	}
	return "high"
}

func DefaultCurbsideVarianceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// NormalizeDefaultCurbsideVarianceCode puts a default curbside variance code in its canonical DCV- form.
func NormalizeDefaultCurbsideVarianceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DCV-") {
		return clean
	}
	return fmt.Sprintf("DCV-%v", strings.ReplaceAll(clean, " ", "-"))
}

func DefaultCurbsideVarianceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.92
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
