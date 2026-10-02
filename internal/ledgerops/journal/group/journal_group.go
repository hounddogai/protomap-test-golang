// Package group holds the journal group records of ledgerops's journal work, and the rules, stores, and
// calculations around them.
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// JournalGroupStatus where a journal group is in its life cycle.
type JournalGroupStatus string

const (
	JournalGroupStatusNew     JournalGroupStatus = "new"
	JournalGroupStatusQueued  JournalGroupStatus = "queued"
	JournalGroupStatusRunning JournalGroupStatus = "running"
	JournalGroupStatusDone    JournalGroupStatus = "done"
	JournalGroupStatusFailed  JournalGroupStatus = "failed"
)

// JournalGroup is a journal group. Its code is unique within a tenant.
type JournalGroup struct {
	Code     string
	Title    string
	PackSize int
	Priority int
	Name     string
	Rate     float64
	Status   JournalGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (j *JournalGroup) IsTerminal() bool {
	switch j.Status {
	case JournalGroupStatusFailed:
		return true
	}
	return false
}

func (j *JournalGroup) CanMoveTo(next JournalGroupStatus) bool {
	switch j.Status {
	case JournalGroupStatusNew:
		return next == JournalGroupStatusQueued
	case JournalGroupStatusQueued:
		return next == JournalGroupStatusDone
	case JournalGroupStatusRunning:
		return next == JournalGroupStatusDone || next == JournalGroupStatusFailed
	case JournalGroupStatusDone:
		return next == JournalGroupStatusFailed
	}
	return false
}

func (j *JournalGroup) MoveTo(next JournalGroupStatus) error {
	if !j.CanMoveTo(next) {
		return fmt.Errorf("journal group %v cannot move from %v to %v", j.Code, j.Status, next)
	}
	j.Status = next
	return nil
}

func (j *JournalGroup) Label() string {
	return fmt.Sprintf("%v (%v)", j.Code, j.Title)
}

func (j *JournalGroup) WeightedExposure() float64 {
	return math.Round((float64(j.Priority)+float64(j.PackSize))*100) / 100
}

func (j *JournalGroup) Copy() *JournalGroup {
	return &JournalGroup{
		Code:     j.Code,
		Title:    j.Title,
		PackSize: j.PackSize,
		Priority: j.Priority,
		Name:     j.Name,
		Rate:     j.Rate,
		Status:   j.Status,
	}
}

func (j *JournalGroup) GroupKey() string {
	return text.Normalize(j.Title)
}

// NewJournalGroup starts a journal group in status new.
func NewJournalGroup(code string, title string) *JournalGroup {
	return &JournalGroup{
		Code:     code,
		Title:    title,
		PackSize: 0,
		Priority: 0,
		Name:     "",
		Rate:     0.0,
		Status:   JournalGroupStatusNew,
	}
}

// JournalGroupRule is a rule a journal group must pass. Check returns its problems, or none.
type JournalGroupRule interface {
	Check(item *JournalGroup) []string
}

type JournalGroupCodeLengthRule struct {
	MaxLength int
}

var _ JournalGroupRule = (*JournalGroupCodeLengthRule)(nil)

func (j *JournalGroupCodeLengthRule) Check(item *JournalGroup) []string {
	size := len(item.Code)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalGroupTitleLengthRule struct {
	MaxLength int
}

var _ JournalGroupRule = (*JournalGroupTitleLengthRule)(nil)

func (j *JournalGroupTitleLengthRule) Check(item *JournalGroup) []string {
	size := len(item.Title)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalGroupPackSizeRangeRule struct {
	Min int
	Max int
}

var _ JournalGroupRule = (*JournalGroupPackSizeRangeRule)(nil)

func (j *JournalGroupPackSizeRangeRule) Check(item *JournalGroup) []string {
	value := item.PackSize
	problems := []string{}
	if value < j.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, j.Min))
	}
	if value > j.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, j.Max))
	}
	return problems
}

type JournalGroupCodePrefixRule struct {
	Prefix string
}

var _ JournalGroupRule = (*JournalGroupCodePrefixRule)(nil)

func (j *JournalGroupCodePrefixRule) Check(item *JournalGroup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(j.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", j.Prefix)}
	}
	return []string{}
}

type JournalGroupRequiredNameRule struct {
	Message string
}

var _ JournalGroupRule = (*JournalGroupRequiredNameRule)(nil)

func (j *JournalGroupRequiredNameRule) Check(item *JournalGroup) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{j.Message}
	}
	return []string{}
}

// JournalGroupValidator runs every rule of a journal group.
type JournalGroupValidator struct {
	Rules []JournalGroupRule
}

func (j *JournalGroupValidator) Validate(item *JournalGroup) []string {
	problems := []string{}
	for _, rule := range j.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (j *JournalGroupValidator) RequireValid(item *JournalGroup) error {
	problems := j.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (j *JournalGroupValidator) ValidateAll(items []*JournalGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := j.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultJournalGroupValidator() *JournalGroupValidator {
	return &JournalGroupValidator{
		Rules: []JournalGroupRule{
			&JournalGroupCodeLengthRule{MaxLength: 3600},
			&JournalGroupTitleLengthRule{MaxLength: 16},
			&JournalGroupPackSizeRangeRule{Min: 16, Max: 80},
			&JournalGroupCodePrefixRule{Prefix: "X"},
			&JournalGroupRequiredNameRule{Message: "journal group needs an entry"},
		},
	}
}

// JournalGroupStore keeps journal groups by code.
type JournalGroupStore interface {
	Find(code string) (*JournalGroup, bool)
	Save(item *JournalGroup)
	Remove(code string) bool
	List() []*JournalGroup
}

// MemoryJournalGroupStore keeps records in memory, in the order they were first saved.
type MemoryJournalGroupStore struct {
	Items map[string]*JournalGroup
	Order []string
}

var _ JournalGroupStore = (*MemoryJournalGroupStore)(nil)

func (m *MemoryJournalGroupStore) Find(code string) (*JournalGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryJournalGroupStore) Save(item *JournalGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryJournalGroupStore) Remove(code string) bool {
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

func (m *MemoryJournalGroupStore) List() []*JournalGroup {
	out := []*JournalGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryJournalGroupStore() JournalGroupStore {
	return &MemoryJournalGroupStore{Items: map[string]*JournalGroup{}, Order: []string{}}
}

// CachedJournalGroupStore serves reads from a short-lived cache in front of another store.
type CachedJournalGroupStore struct {
	Inner  JournalGroupStore
	Cache  *cache.TTLCache[*JournalGroup]
	Hits   int
	Misses int
}

var _ JournalGroupStore = (*CachedJournalGroupStore)(nil)

func (c *CachedJournalGroupStore) Find(code string) (*JournalGroup, bool) {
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

func (c *CachedJournalGroupStore) Save(item *JournalGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedJournalGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedJournalGroupStore) List() []*JournalGroup {
	return c.Inner.List()
}

func NewCachedJournalGroupStore(inner JournalGroupStore, ttl int, clockValue clock.Clock) JournalGroupStore {
	return &CachedJournalGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*JournalGroup](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// JournalGroupQuery selects journal groups. Empty fields match all.
type JournalGroupQuery struct {
	Title    string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (j *JournalGroupQuery) Matches(item *JournalGroup) bool {
	if j.Title != "" && text.Normalize(item.Title) != text.Normalize(j.Title) {
		return false
	}
	if item.Rate < j.MinRate {
		return false
	}
	if len(j.Statuses) > 0 && !slices.Contains(j.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (j *JournalGroupQuery) Apply(items []*JournalGroup) []*JournalGroup {
	matched := collections.Filter(items, func(candidate *JournalGroup) bool { return j.Matches(candidate) })
	if j.Limit > 0 && len(matched) > j.Limit {
		return collections.Take(matched, j.Limit)
	}
	return matched
}

func FindJournalGroups(store JournalGroupStore, query *JournalGroupQuery) []*JournalGroup {
	return query.Apply(store.List())
}

// JournalGroupAdjuster is one step of the journal group calculation.
type JournalGroupAdjuster interface {
	Describe() string
	Adjust(item *JournalGroup, value float64) float64
}

type CapJournalGroupAdjuster struct {
	Cap float64
}

var _ JournalGroupAdjuster = (*CapJournalGroupAdjuster)(nil)

func (c *CapJournalGroupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapJournalGroupAdjuster) Adjust(item *JournalGroup, value float64) float64 {
	return min(value, c.Cap)
}

type JournalGroupPriorityOffsetAdjuster struct {
	Weight float64
}

var _ JournalGroupAdjuster = (*JournalGroupPriorityOffsetAdjuster)(nil)

func (j *JournalGroupPriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", j.Weight)
}

func (j *JournalGroupPriorityOffsetAdjuster) Adjust(item *JournalGroup, value float64) float64 {
	return value + float64(item.Priority)*j.Weight
}

type TieredJournalGroupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ JournalGroupAdjuster = (*TieredJournalGroupAdjuster)(nil)

func (tjga *TieredJournalGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tjga.Bounds))
}

func (tjga *TieredJournalGroupAdjuster) Adjust(item *JournalGroup, value float64) float64 {
	for index := range len(tjga.Bounds) {
		if value <= tjga.Bounds[index] && index < len(tjga.Rates) {
			return value * tjga.Rates[index]
		}
	}
	return value
}

type MinimumJournalGroupAdjuster struct {
	Minimum float64
}

var _ JournalGroupAdjuster = (*MinimumJournalGroupAdjuster)(nil)

func (m *MinimumJournalGroupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumJournalGroupAdjuster) Adjust(item *JournalGroup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// JournalGroupEngine runs the journal group steps in order and keeps a trace of each.
type JournalGroupEngine struct {
	Steps   []JournalGroupAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (j *JournalGroupEngine) Compute(item *JournalGroup) float64 {
	current := item.WeightedExposure()
	j.Trace = []string{}
	for _, step := range j.Steps {
		next := step.Adjust(item, current)
		j.Trace = append(j.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, j.Floor, j.Ceiling)
}

func (j *JournalGroupEngine) Explain() string {
	return strings.Join(j.Trace, "\n")
}

func (j *JournalGroupEngine) EvaluateAll(items []*JournalGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = j.Compute(item)
	}
	return results
}

func DefaultJournalGroupEngine() *JournalGroupEngine {
	return &JournalGroupEngine{
		Steps: []JournalGroupAdjuster{
			&CapJournalGroupAdjuster{Cap: 35522.0},
			&JournalGroupPriorityOffsetAdjuster{Weight: 1.34},
			&TieredJournalGroupAdjuster{
				Bounds: []float64{1965.0, 6586.0, 7695.0},
				Rates:  []float64{0.89, 0.95, 0.8},
			},
			&MinimumJournalGroupAdjuster{Minimum: 18.3},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 74199.2,
	}
}

// JournalGroupView how screens and exports show a journal group.
type JournalGroupView struct {
	Code        string
	TitleText   string
	PackSize    string
	Priority    string
	Name        string
	Rate        string
	StatusLabel string
}

func ToJournalGroupView(item *JournalGroup) *JournalGroupView {
	return &JournalGroupView{
		Code:        text.Truncate(item.Code, 64),
		TitleText:   text.Truncate(item.Title, 64),
		PackSize:    strconv.Itoa(item.PackSize),
		Priority:    strconv.Itoa(item.Priority),
		Name:        text.Truncate(item.Name, 40),
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToJournalGroupViews(items []*JournalGroup) []*JournalGroupView {
	views := []*JournalGroupView{}
	for _, item := range items {
		views = append(views, ToJournalGroupView(item))
	}
	return views
}

func SumJournalGroupView(view *JournalGroupView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return float64(parsedPackSize) + float64(parsedPriority) + parsedRate, nil
}

// JournalGroupWorkflow moves journal groups through their life cycle and keeps a journal of what it did.
type JournalGroupWorkflow struct {
	Store     JournalGroupStore
	Validator *JournalGroupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *JournalGroupEngine
}

func (j *JournalGroupWorkflow) note(message string) {
	j.Journal = append(j.Journal, fmt.Sprintf("%v %v", j.Clock.Now(), message))
}

func (j *JournalGroupWorkflow) Open(code string) error {
	item, ok := j.Store.Find(code)
	if !ok {
		return fmt.Errorf("journal group %v not found", code)
	}
	if err := j.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(JournalGroupStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	j.Store.Save(item)
	j.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (j *JournalGroupWorkflow) Retire(code string, reason string) error {
	item, ok := j.Store.Find(code)
	if !ok {
		return fmt.Errorf("journal group %v not found", code)
	}
	if item.IsTerminal() {
		j.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(JournalGroupStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	j.Store.Save(item)
	j.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (j *JournalGroupWorkflow) Evaluate(code string) (float64, error) {
	item, ok := j.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("journal group %v not found", code)
	}
	result := j.Engine.Compute(item)
	j.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (j *JournalGroupWorkflow) Sweep(cutoff int) int {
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

func NewJournalGroupWorkflow(store JournalGroupStore, clockValue clock.Clock) *JournalGroupWorkflow {
	return &JournalGroupWorkflow{
		Store:     store,
		Validator: DefaultJournalGroupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultJournalGroupEngine(),
	}
}

func JournalGroupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

// ClassifyJournalGroup names the band a journal group score falls in.
func ClassifyJournalGroup(score float64) string {
	if score < 17.3 {
		return "low"
	}
	if score < 46.3 {
		return "ok"
	}
	return "minimal"
}
