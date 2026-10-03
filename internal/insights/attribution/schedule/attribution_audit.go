package schedule

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AttributionAuditStatus where a attribution audit is in its life cycle.
type AttributionAuditStatus string

const (
	AttributionAuditStatusPlanned    AttributionAuditStatus = "planned"
	AttributionAuditStatusScheduled  AttributionAuditStatus = "scheduled"
	AttributionAuditStatusInProgress AttributionAuditStatus = "in_progress"
	AttributionAuditStatusCompleted  AttributionAuditStatus = "completed"
	AttributionAuditStatusCancelled  AttributionAuditStatus = "cancelled"
)

// AttributionAudit is a attribution audit. Its code is unique within a tenant.
type AttributionAudit struct {
	Code       string
	Name       string
	Version    int
	Brand      string
	Tags       []string
	WindowDays int
	Timezone   string
	Score      float64
	PackSize   int
	StoreID    string
	Status     AttributionAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AttributionAudit) IsTerminal() bool {
	switch a.Status {
	case AttributionAuditStatusCancelled:
		return true
	}
	return false
}

func (a *AttributionAudit) CanMoveTo(next AttributionAuditStatus) bool {
	switch a.Status {
	case AttributionAuditStatusPlanned:
		return next == AttributionAuditStatusInProgress
	case AttributionAuditStatusScheduled:
		switch next {
		case AttributionAuditStatusInProgress:
			return true
		}
		return false
	case AttributionAuditStatusInProgress:
		switch next {
		case AttributionAuditStatusCancelled:
			return true
		}
		return false
	case AttributionAuditStatusCompleted:
		switch next {
		case AttributionAuditStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (a *AttributionAudit) MoveTo(next AttributionAuditStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("attribution audit %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.Version += 1
	return nil
}

func (a *AttributionAudit) Label() string {
	return fmt.Sprintf("%v %v", "attribution audit", a.Code)
}

func (a *AttributionAudit) HasTag(tag string) bool {
	for _, candidate := range a.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (a *AttributionAudit) NetExposure() float64 {
	return math.Round((a.Score+float64(a.PackSize))*100) / 100
}

func (a *AttributionAudit) Copy() *AttributionAudit {
	return &AttributionAudit{
		Code:       a.Code,
		Name:       a.Name,
		Version:    a.Version,
		Brand:      a.Brand,
		Tags:       a.Tags,
		WindowDays: a.WindowDays,
		Timezone:   a.Timezone,
		Score:      a.Score,
		PackSize:   a.PackSize,
		StoreID:    a.StoreID,
		Status:     a.Status,
	}
}

func (a *AttributionAudit) GroupKey() string {
	return text.Normalize(a.Name)
}

// NewAttributionAudit starts a attribution audit in status planned.
func NewAttributionAudit(code string, name string) *AttributionAudit {
	return &AttributionAudit{
		Code:       code,
		Name:       name,
		Version:    0,
		Brand:      "",
		Tags:       []string{},
		WindowDays: 0,
		Timezone:   "",
		Score:      0.0,
		PackSize:   0,
		StoreID:    "",
		Status:     AttributionAuditStatusPlanned,
	}
}

// AttributionAuditRule is a rule a attribution audit must pass. Check returns its problems, or none.
type AttributionAuditRule interface {
	Check(item *AttributionAudit) []string
}

type AttributionAuditWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ AttributionAuditRule = (*AttributionAuditWindowDaysRangeRule)(nil)

func (a *AttributionAuditWindowDaysRangeRule) Check(item *AttributionAudit) []string {
	value := item.WindowDays
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("window days %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("window days %v is above %v", value, a.Max))
	}
	return problems
}

type AttributionAuditRequiredCodeRule struct {
	Message string
}

var _ AttributionAuditRule = (*AttributionAuditRequiredCodeRule)(nil)

func (a *AttributionAuditRequiredCodeRule) Check(item *AttributionAudit) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AttributionAuditCodeLengthRule struct {
	MaxLength int
}

var _ AttributionAuditRule = (*AttributionAuditCodeLengthRule)(nil)

func (a *AttributionAuditCodeLengthRule) Check(item *AttributionAudit) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AttributionAuditPackSizeRangeRule struct {
	Min int
	Max int
}

var _ AttributionAuditRule = (*AttributionAuditPackSizeRangeRule)(nil)

func (a *AttributionAuditPackSizeRangeRule) Check(item *AttributionAudit) []string {
	value := item.PackSize
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, a.Max))
	}
	return problems
}

type AttributionAuditRequiredNameRule struct {
	Message string
}

var _ AttributionAuditRule = (*AttributionAuditRequiredNameRule)(nil)

func (a *AttributionAuditRequiredNameRule) Check(item *AttributionAudit) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AttributionAuditValidator runs every rule of a attribution audit.
type AttributionAuditValidator struct {
	Rules []AttributionAuditRule
}

func (a *AttributionAuditValidator) Validate(item *AttributionAudit) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AttributionAuditValidator) RequireValid(item *AttributionAudit) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AttributionAuditValidator) ValidateAll(items []*AttributionAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAttributionAuditValidator() *AttributionAuditValidator {
	return &AttributionAuditValidator{
		Rules: []AttributionAuditRule{
			&AttributionAuditWindowDaysRangeRule{Min: 80, Max: 3600},
			&AttributionAuditRequiredCodeRule{Message: "attribution audit needs this field"},
			&AttributionAuditCodeLengthRule{MaxLength: 255},
			&AttributionAuditPackSizeRangeRule{Min: 16, Max: 80},
			&AttributionAuditRequiredNameRule{Message: "attribution audit needs a value"},
		},
	}
}

// AttributionAuditStore keeps attribution audits by code.
type AttributionAuditStore interface {
	Find(code string) (*AttributionAudit, bool)
	Save(item *AttributionAudit)
	Remove(code string) bool
	List() []*AttributionAudit
}

// MemoryAttributionAuditStore keeps records in memory, in the order they were first saved.
type MemoryAttributionAuditStore struct {
	Items map[string]*AttributionAudit
	Order []string
}

var _ AttributionAuditStore = (*MemoryAttributionAuditStore)(nil)

func (m *MemoryAttributionAuditStore) Find(code string) (*AttributionAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAttributionAuditStore) Save(item *AttributionAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAttributionAuditStore) Remove(code string) bool {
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

func (m *MemoryAttributionAuditStore) List() []*AttributionAudit {
	out := []*AttributionAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAttributionAuditStore() AttributionAuditStore {
	return &MemoryAttributionAuditStore{Items: map[string]*AttributionAudit{}, Order: []string{}}
}

// CachedAttributionAuditStore serves reads from a short-lived cache in front of another store.
type CachedAttributionAuditStore struct {
	Inner  AttributionAuditStore
	Cache  *cache.TTLCache[*AttributionAudit]
	Hits   int
	Misses int
}

var _ AttributionAuditStore = (*CachedAttributionAuditStore)(nil)

func (c *CachedAttributionAuditStore) Find(code string) (*AttributionAudit, bool) {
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

func (c *CachedAttributionAuditStore) Save(item *AttributionAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAttributionAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAttributionAuditStore) List() []*AttributionAudit {
	return c.Inner.List()
}

func NewCachedAttributionAuditStore(inner AttributionAuditStore, ttl int, clockValue clock.Clock) AttributionAuditStore {
	return &CachedAttributionAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AttributionAudit](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AttributionAuditQuery selects attribution audits. Empty fields match all.
type AttributionAuditQuery struct {
	Name       string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (a *AttributionAuditQuery) Matches(item *AttributionAudit) bool {
	if a.Name != "" && text.Normalize(item.Name) != text.Normalize(a.Name) {
		return false
	}
	if item.Version < a.MinVersion {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AttributionAuditQuery) Apply(items []*AttributionAudit) []*AttributionAudit {
	matched := collections.Filter(items, func(candidate *AttributionAudit) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAttributionAudits(store AttributionAuditStore, query *AttributionAuditQuery) []*AttributionAudit {
	return query.Apply(store.List())
}

// AttributionAuditStep is one step of the attribution audit calculation.
type AttributionAuditStep interface {
	Describe() string
	Adjust(item *AttributionAudit, value float64) float64
}

type FlaggedAttributionAuditAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AttributionAuditStep = (*FlaggedAttributionAuditAdjuster)(nil)

func (f *FlaggedAttributionAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAttributionAuditAdjuster) Adjust(item *AttributionAudit, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingAttributionAuditAdjuster struct {
	Step float64
}

var _ AttributionAuditStep = (*RoundingAttributionAuditAdjuster)(nil)

func (r *RoundingAttributionAuditAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAttributionAuditAdjuster) Adjust(item *AttributionAudit, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type NameAttributionAuditAdjuster struct {
	Factors map[string]float64
}

var _ AttributionAuditStep = (*NameAttributionAuditAdjuster)(nil)

func (n *NameAttributionAuditAdjuster) Describe() string {
	return "by name"
}

func (n *NameAttributionAuditAdjuster) Adjust(item *AttributionAudit, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// AttributionAuditEngine runs the attribution audit steps in order and keeps a trace of each.
type AttributionAuditEngine struct {
	Steps   []AttributionAuditStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AttributionAuditEngine) Price(item *AttributionAudit) float64 {
	current := item.NetExposure()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AttributionAuditEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AttributionAuditEngine) EvaluateAll(items []*AttributionAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Price(item)
	}
	return results
}

func DefaultAttributionAuditEngine(flagsValue *flags.Registry) *AttributionAuditEngine {
	return &AttributionAuditEngine{
		Steps: []AttributionAuditStep{
			&FlaggedAttributionAuditAdjuster{Flags: flagsValue, Flag: "attribution-audit-tiered", Percent: -7.3},
			&RoundingAttributionAuditAdjuster{Step: 1.0},
			&NameAttributionAuditAdjuster{Factors: map[string]float64{"online": 0.77, "east": 1.02}},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 53966.7,
	}
}

// AttributionAuditView how screens and exports show a attribution audit.
type AttributionAuditView struct {
	CodeText       string
	Name           string
	Version        string
	Brand          string
	WindowDaysText string
	Timezone       string
	Score          string
	PackSizeText   string
	StoreID        string
	StatusLabel    string
}

func ToAttributionAuditView(item *AttributionAudit) *AttributionAuditView {
	return &AttributionAuditView{
		CodeText:       item.Code,
		Name:           item.Name,
		Version:        strconv.Itoa(item.Version),
		Brand:          item.Brand,
		WindowDaysText: strconv.Itoa(item.WindowDays),
		Timezone:       item.Timezone,
		Score:          strconv.FormatFloat(item.Score, 'f', 2, 64),
		PackSizeText:   strconv.Itoa(item.PackSize),
		StoreID:        text.Truncate(item.StoreID, 40),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToAttributionAuditViews(items []*AttributionAudit) []*AttributionAuditView {
	views := []*AttributionAuditView{}
	for _, item := range items {
		views = append(views, ToAttributionAuditView(item))
	}
	return views
}

func SumAttributionAuditView(view *AttributionAuditView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return float64(parsedVersion) + float64(parsedWindowDays) + parsedScore, nil
}

// AttributionAuditDesk moves attribution audits through their life cycle and keeps a journal of what it did.
type AttributionAuditDesk struct {
	Store     AttributionAuditStore
	Validator *AttributionAuditValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AttributionAuditEngine
}

func (a *AttributionAuditDesk) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AttributionAuditDesk) Open(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("attribution audit %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AttributionAuditStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (a *AttributionAuditDesk) Retire(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("attribution audit %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AttributionAuditStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (a *AttributionAuditDesk) Estimate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("attribution audit %v not found", code)
	}
	result := a.Engine.Price(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AttributionAuditDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAttributionAuditDesk(store AttributionAuditStore, clockValue clock.Clock, flagsValue *flags.Registry) *AttributionAuditDesk {
	return &AttributionAuditDesk{
		Store:     store,
		Validator: DefaultAttributionAuditValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAttributionAuditEngine(flagsValue),
	}
}

func AttributionAuditWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.51
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func AttributionAuditBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func AttributionAuditSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

func MergeAttributionAuditLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
