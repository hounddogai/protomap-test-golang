package group

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ForecastRunMetricStatus where a forecast run metric is in its life cycle.
type ForecastRunMetricStatus string

const (
	ForecastRunMetricStatusNew     ForecastRunMetricStatus = "new"
	ForecastRunMetricStatusQueued  ForecastRunMetricStatus = "queued"
	ForecastRunMetricStatusRunning ForecastRunMetricStatus = "running"
	ForecastRunMetricStatusDone    ForecastRunMetricStatus = "done"
	ForecastRunMetricStatusFailed  ForecastRunMetricStatus = "failed"
)

// ForecastRunMetric is the record of a forecast run metric and its current status.
type ForecastRunMetric struct {
	Code       string
	Name       string
	ShelfCode  string
	Source     string
	Score      float64
	FloorValue float64
	Version    int
	Budget     float64
	Priority   int
	Status     ForecastRunMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *ForecastRunMetric) IsTerminal() bool {
	switch f.Status {
	case ForecastRunMetricStatusFailed:
		return true
	}
	return false
}

func (f *ForecastRunMetric) CanMoveTo(next ForecastRunMetricStatus) bool {
	switch f.Status {
	case ForecastRunMetricStatusNew:
		switch next {
		case ForecastRunMetricStatusQueued, ForecastRunMetricStatusDone:
			return true
		}
		return false
	case ForecastRunMetricStatusQueued:
		return next == ForecastRunMetricStatusRunning || next == ForecastRunMetricStatusDone
	case ForecastRunMetricStatusRunning:
		return next == ForecastRunMetricStatusDone
	case ForecastRunMetricStatusDone:
		switch next {
		case ForecastRunMetricStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (f *ForecastRunMetric) MoveTo(next ForecastRunMetricStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("forecast run metric %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.Version += 1
	return nil
}

func (f *ForecastRunMetric) Label() string {
	return fmt.Sprintf("%v %v", "forecast run metric", f.Code)
}

func (f *ForecastRunMetric) NetValue() float64 {
	return math.Round((f.FloorValue-float64(f.Priority))*100) / 100
}

func (f *ForecastRunMetric) Copy() *ForecastRunMetric {
	return &ForecastRunMetric{
		Code:       f.Code,
		Name:       f.Name,
		ShelfCode:  f.ShelfCode,
		Source:     f.Source,
		Score:      f.Score,
		FloorValue: f.FloorValue,
		Version:    f.Version,
		Budget:     f.Budget,
		Priority:   f.Priority,
		Status:     f.Status,
	}
}

func (f *ForecastRunMetric) GroupKey() string {
	return text.Normalize(f.Source)
}

// NewForecastRunMetric starts a forecast run metric in status new.
func NewForecastRunMetric(code string, name string) *ForecastRunMetric {
	return &ForecastRunMetric{
		Code:       code,
		Name:       name,
		ShelfCode:  "",
		Source:     "",
		Score:      0.0,
		FloorValue: 0.0,
		Version:    0,
		Budget:     0.0,
		Priority:   0,
		Status:     ForecastRunMetricStatusNew,
	}
}

// ForecastRunMetricRule is a rule a forecast run metric must pass. Check returns its problems, or none.
type ForecastRunMetricRule interface {
	Check(item *ForecastRunMetric) []string
}

type ForecastRunMetricScoreRangeRule struct {
	Min float64
	Max float64
}

var _ ForecastRunMetricRule = (*ForecastRunMetricScoreRangeRule)(nil)

func (f *ForecastRunMetricScoreRangeRule) Check(item *ForecastRunMetric) []string {
	value := item.Score
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type ForecastRunMetricCodePrefixRule struct {
	Prefix string
}

var _ ForecastRunMetricRule = (*ForecastRunMetricCodePrefixRule)(nil)

func (f *ForecastRunMetricCodePrefixRule) Check(item *ForecastRunMetric) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type ForecastRunMetricRequiredShelfCodeRule struct {
	Message string
}

var _ ForecastRunMetricRule = (*ForecastRunMetricRequiredShelfCodeRule)(nil)

func (f *ForecastRunMetricRequiredShelfCodeRule) Check(item *ForecastRunMetric) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type ForecastRunMetricShelfCodeLengthRule struct {
	MaxLength int
}

var _ ForecastRunMetricRule = (*ForecastRunMetricShelfCodeLengthRule)(nil)

func (f *ForecastRunMetricShelfCodeLengthRule) Check(item *ForecastRunMetric) []string {
	size := len(item.ShelfCode)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type ForecastRunMetricSourceLengthRule struct {
	MaxLength int
}

var _ ForecastRunMetricRule = (*ForecastRunMetricSourceLengthRule)(nil)

func (f *ForecastRunMetricSourceLengthRule) Check(item *ForecastRunMetric) []string {
	size := len(item.Source)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// ForecastRunMetricValidator runs every rule of a forecast run metric.
type ForecastRunMetricValidator struct {
	Rules []ForecastRunMetricRule
}

func (f *ForecastRunMetricValidator) Validate(item *ForecastRunMetric) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *ForecastRunMetricValidator) RequireValid(item *ForecastRunMetric) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *ForecastRunMetricValidator) ValidateAll(items []*ForecastRunMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultForecastRunMetricValidator() *ForecastRunMetricValidator {
	return &ForecastRunMetricValidator{
		Rules: []ForecastRunMetricRule{
			&ForecastRunMetricScoreRangeRule{Min: 8.2, Max: 3880.5},
			&ForecastRunMetricCodePrefixRule{Prefix: "ACM"},
			&ForecastRunMetricRequiredShelfCodeRule{Message: "forecast run metric needs an entry"},
			&ForecastRunMetricShelfCodeLengthRule{MaxLength: 80},
			&ForecastRunMetricSourceLengthRule{MaxLength: 3600},
		},
	}
}

// ForecastRunMetricStore keeps forecast run metrics by code.
type ForecastRunMetricStore interface {
	Find(code string) (*ForecastRunMetric, bool)
	Save(item *ForecastRunMetric)
	Remove(code string) bool
	List() []*ForecastRunMetric
}

// MemoryForecastRunMetricStore keeps records in memory, in the order they were first saved.
type MemoryForecastRunMetricStore struct {
	Items map[string]*ForecastRunMetric
	Order []string
}

var _ ForecastRunMetricStore = (*MemoryForecastRunMetricStore)(nil)

func (m *MemoryForecastRunMetricStore) Find(code string) (*ForecastRunMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryForecastRunMetricStore) Save(item *ForecastRunMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryForecastRunMetricStore) Remove(code string) bool {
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

func (m *MemoryForecastRunMetricStore) List() []*ForecastRunMetric {
	out := []*ForecastRunMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryForecastRunMetricStore() ForecastRunMetricStore {
	return &MemoryForecastRunMetricStore{Items: map[string]*ForecastRunMetric{}, Order: []string{}}
}

// CachedForecastRunMetricStore serves reads from a short-lived cache in front of another store.
type CachedForecastRunMetricStore struct {
	Inner  ForecastRunMetricStore
	Cache  *cache.TTLCache[*ForecastRunMetric]
	Hits   int
	Misses int
}

var _ ForecastRunMetricStore = (*CachedForecastRunMetricStore)(nil)

func (c *CachedForecastRunMetricStore) Find(code string) (*ForecastRunMetric, bool) {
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

func (c *CachedForecastRunMetricStore) Save(item *ForecastRunMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedForecastRunMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedForecastRunMetricStore) List() []*ForecastRunMetric {
	return c.Inner.List()
}

func NewCachedForecastRunMetricStore(inner ForecastRunMetricStore, ttl int, clockValue clock.Clock) ForecastRunMetricStore {
	return &CachedForecastRunMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ForecastRunMetric](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ForecastRunMetricQuery selects forecast run metrics. Empty fields match all.
type ForecastRunMetricQuery struct {
	Source      string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (f *ForecastRunMetricQuery) Matches(item *ForecastRunMetric) bool {
	if f.Source != "" && text.Normalize(item.Source) != text.Normalize(f.Source) {
		return false
	}
	if item.Priority < f.MinPriority {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *ForecastRunMetricQuery) Apply(items []*ForecastRunMetric) []*ForecastRunMetric {
	matched := collections.Filter(items, func(candidate *ForecastRunMetric) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindForecastRunMetrics(store ForecastRunMetricStore, query *ForecastRunMetricQuery) []*ForecastRunMetric {
	return query.Apply(store.List())
}

// ForecastRunMetricView how screens and exports show a forecast run metric.
type ForecastRunMetricView struct {
	Code           string
	Name           string
	ShelfCode      string
	Source         string
	ScoreText      string
	FloorValueText string
	Version        string
	BudgetText     string
	Priority       string
	StatusLabel    string
}

func ToForecastRunMetricView(item *ForecastRunMetric) *ForecastRunMetricView {
	return &ForecastRunMetricView{
		Code:           item.Code,
		Name:           item.Name,
		ShelfCode:      text.Truncate(item.ShelfCode, 80),
		Source:         item.Source,
		ScoreText:      strconv.FormatFloat(item.Score, 'f', 2, 64),
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Version:        strconv.Itoa(item.Version),
		BudgetText:     strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Priority:       strconv.Itoa(item.Priority),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToForecastRunMetricViews(items []*ForecastRunMetric) []*ForecastRunMetricView {
	views := []*ForecastRunMetricView{}
	for _, item := range items {
		views = append(views, ToForecastRunMetricView(item))
	}
	return views
}

func SumForecastRunMetricView(view *ForecastRunMetricView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	return parsedScore + parsedFloorValue + float64(parsedVersion), nil
}

// ForecastRunMetricWorkflow moves forecast run metrics through their life cycle and keeps a journal of what
// it did.
type ForecastRunMetricWorkflow struct {
	Store     ForecastRunMetricStore
	Validator *ForecastRunMetricValidator
	Clock     clock.Clock
	Journal   []string
}

func (f *ForecastRunMetricWorkflow) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *ForecastRunMetricWorkflow) Submit(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("forecast run metric %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ForecastRunMetricStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (f *ForecastRunMetricWorkflow) Close(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("forecast run metric %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ForecastRunMetricStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (f *ForecastRunMetricWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewForecastRunMetricWorkflow(store ForecastRunMetricStore, clockValue clock.Clock) *ForecastRunMetricWorkflow {
	return &ForecastRunMetricWorkflow{
		Store:     store,
		Validator: DefaultForecastRunMetricValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeForecastRunMetricCode puts a forecast run metric code in its canonical FRM- form.
func NormalizeForecastRunMetricCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FRM-") {
		return clean
	}
	return fmt.Sprintf("FRM-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyForecastRunMetric names the band a forecast run metric score falls in.
func ClassifyForecastRunMetric(score float64) string {
	if score < 75.6 {
		return "low"
	}
	if score < 90.0 {
		return "critical"
	}
	return "elevated"
}

func MergeForecastRunMetricLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
