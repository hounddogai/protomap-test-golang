package estimate

import (
	"fmt"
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

// RollingMarkdownAuditStatus where a rolling markdown audit is in its life cycle.
type RollingMarkdownAuditStatus string

const (
	RollingMarkdownAuditStatusProposed  RollingMarkdownAuditStatus = "proposed"
	RollingMarkdownAuditStatusApproved  RollingMarkdownAuditStatus = "approved"
	RollingMarkdownAuditStatusRejected  RollingMarkdownAuditStatus = "rejected"
	RollingMarkdownAuditStatusWithdrawn RollingMarkdownAuditStatus = "withdrawn"
)

// RollingMarkdownAudit is one rolling markdown audit, with what the planners need to act on it.
type RollingMarkdownAudit struct {
	Code        string
	Title       string
	Notes       string
	Description string
	PackSize    int
	Timezone    string
	Status      RollingMarkdownAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingMarkdownAudit) IsTerminal() bool {
	switch r.Status {
	case RollingMarkdownAuditStatusWithdrawn:
		return true
	}
	return false
}

func (r *RollingMarkdownAudit) CanMoveTo(next RollingMarkdownAuditStatus) bool {
	switch r.Status {
	case RollingMarkdownAuditStatusProposed:
		return next == RollingMarkdownAuditStatusApproved || next == RollingMarkdownAuditStatusWithdrawn
	case RollingMarkdownAuditStatusApproved:
		switch next {
		case RollingMarkdownAuditStatusWithdrawn:
			return true
		}
		return false
	case RollingMarkdownAuditStatusRejected:
		return next == RollingMarkdownAuditStatusWithdrawn
	}
	return false
}

func (r *RollingMarkdownAudit) MoveTo(next RollingMarkdownAuditStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling markdown audit %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RollingMarkdownAudit) Label() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Title)
}

func (r *RollingMarkdownAudit) MeasuredValue() float64 {
	return float64(r.PackSize)
}

func (r *RollingMarkdownAudit) Copy() *RollingMarkdownAudit {
	return &RollingMarkdownAudit{
		Code:        r.Code,
		Title:       r.Title,
		Notes:       r.Notes,
		Description: r.Description,
		PackSize:    r.PackSize,
		Timezone:    r.Timezone,
		Status:      r.Status,
	}
}

func (r *RollingMarkdownAudit) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRollingMarkdownAudit starts a rolling markdown audit in status proposed.
func NewRollingMarkdownAudit(code string, title string) *RollingMarkdownAudit {
	return &RollingMarkdownAudit{
		Code:        code,
		Title:       title,
		Notes:       "",
		Description: "",
		PackSize:    0,
		Timezone:    "",
		Status:      RollingMarkdownAuditStatusProposed,
	}
}

// RollingMarkdownAuditRule is a rule a rolling markdown audit must pass. Check returns its problems, or none.
type RollingMarkdownAuditRule interface {
	Check(item *RollingMarkdownAudit) []string
}

type RollingMarkdownAuditTitleLengthRule struct {
	MaxLength int
}

var _ RollingMarkdownAuditRule = (*RollingMarkdownAuditTitleLengthRule)(nil)

func (r *RollingMarkdownAuditTitleLengthRule) Check(item *RollingMarkdownAudit) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingMarkdownAuditNotesLengthRule struct {
	MaxLength int
}

var _ RollingMarkdownAuditRule = (*RollingMarkdownAuditNotesLengthRule)(nil)

func (r *RollingMarkdownAuditNotesLengthRule) Check(item *RollingMarkdownAudit) []string {
	size := len(item.Notes)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingMarkdownAuditRequiredDescriptionRule struct {
	Message string
}

var _ RollingMarkdownAuditRule = (*RollingMarkdownAuditRequiredDescriptionRule)(nil)

func (r *RollingMarkdownAuditRequiredDescriptionRule) Check(item *RollingMarkdownAudit) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RollingMarkdownAuditValidator runs every rule of a rolling markdown audit.
type RollingMarkdownAuditValidator struct {
	Rules []RollingMarkdownAuditRule
}

func (r *RollingMarkdownAuditValidator) Validate(item *RollingMarkdownAudit) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RollingMarkdownAuditValidator) RequireValid(item *RollingMarkdownAudit) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingMarkdownAuditValidator) ValidateAll(items []*RollingMarkdownAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingMarkdownAuditValidator() *RollingMarkdownAuditValidator {
	return &RollingMarkdownAuditValidator{
		Rules: []RollingMarkdownAuditRule{
			&RollingMarkdownAuditTitleLengthRule{MaxLength: 120},
			&RollingMarkdownAuditNotesLengthRule{MaxLength: 32},
			&RollingMarkdownAuditRequiredDescriptionRule{Message: "rolling markdown audit needs this field"},
		},
	}
}

// RollingMarkdownAuditStore keeps rolling markdown audits by code.
type RollingMarkdownAuditStore interface {
	Find(code string) (*RollingMarkdownAudit, bool)
	Save(item *RollingMarkdownAudit)
	Remove(code string) bool
	List() []*RollingMarkdownAudit
}

// MemoryRollingMarkdownAuditStore keeps records in memory, in the order they were first saved.
type MemoryRollingMarkdownAuditStore struct {
	Items map[string]*RollingMarkdownAudit
	Order []string
}

var _ RollingMarkdownAuditStore = (*MemoryRollingMarkdownAuditStore)(nil)

func (m *MemoryRollingMarkdownAuditStore) Find(code string) (*RollingMarkdownAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingMarkdownAuditStore) Save(item *RollingMarkdownAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingMarkdownAuditStore) Remove(code string) bool {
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

func (m *MemoryRollingMarkdownAuditStore) List() []*RollingMarkdownAudit {
	out := []*RollingMarkdownAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingMarkdownAuditStore() RollingMarkdownAuditStore {
	return &MemoryRollingMarkdownAuditStore{Items: map[string]*RollingMarkdownAudit{}, Order: []string{}}
}

// CachedRollingMarkdownAuditStore serves reads from a short-lived cache in front of another store.
type CachedRollingMarkdownAuditStore struct {
	Inner  RollingMarkdownAuditStore
	Cache  *cache.TTLCache[*RollingMarkdownAudit]
	Hits   int
	Misses int
}

var _ RollingMarkdownAuditStore = (*CachedRollingMarkdownAuditStore)(nil)

func (c *CachedRollingMarkdownAuditStore) Find(code string) (*RollingMarkdownAudit, bool) {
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

func (c *CachedRollingMarkdownAuditStore) Save(item *RollingMarkdownAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingMarkdownAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingMarkdownAuditStore) List() []*RollingMarkdownAudit {
	return c.Inner.List()
}

func NewCachedRollingMarkdownAuditStore(inner RollingMarkdownAuditStore, ttl int, clockValue clock.Clock) RollingMarkdownAuditStore {
	return &CachedRollingMarkdownAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingMarkdownAudit](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingMarkdownAuditQuery selects rolling markdown audits. Empty fields match all.
type RollingMarkdownAuditQuery struct {
	Title       string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (r *RollingMarkdownAuditQuery) Matches(item *RollingMarkdownAudit) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.PackSize < r.MinPackSize {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingMarkdownAuditQuery) Apply(items []*RollingMarkdownAudit) []*RollingMarkdownAudit {
	matched := collections.Filter(items, func(candidate *RollingMarkdownAudit) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingMarkdownAudits(store RollingMarkdownAuditStore, query *RollingMarkdownAuditQuery) []*RollingMarkdownAudit {
	return query.Apply(store.List())
}

// RollingMarkdownAuditModifier is one step of the rolling markdown audit calculation.
type RollingMarkdownAuditModifier interface {
	Describe() string
	Adjust(item *RollingMarkdownAudit, value float64) float64
}

type TitleRollingMarkdownAuditAdjuster struct {
	Factors map[string]float64
}

var _ RollingMarkdownAuditModifier = (*TitleRollingMarkdownAuditAdjuster)(nil)

func (trmaa *TitleRollingMarkdownAuditAdjuster) Describe() string {
	return "by title"
}

func (trmaa *TitleRollingMarkdownAuditAdjuster) Adjust(item *RollingMarkdownAudit, value float64) float64 {
	factor, ok := trmaa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RollingMarkdownAuditPackSizeOffsetAdjuster struct {
	Weight float64
}

var _ RollingMarkdownAuditModifier = (*RollingMarkdownAuditPackSizeOffsetAdjuster)(nil)

func (r *RollingMarkdownAuditPackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", r.Weight)
}

func (r *RollingMarkdownAuditPackSizeOffsetAdjuster) Adjust(item *RollingMarkdownAudit, value float64) float64 {
	return value + float64(item.PackSize)*r.Weight
}

type CapRollingMarkdownAuditAdjuster struct {
	Cap float64
}

var _ RollingMarkdownAuditModifier = (*CapRollingMarkdownAuditAdjuster)(nil)

func (c *CapRollingMarkdownAuditAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRollingMarkdownAuditAdjuster) Adjust(item *RollingMarkdownAudit, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingRollingMarkdownAuditAdjuster struct {
	Step float64
}

var _ RollingMarkdownAuditModifier = (*RoundingRollingMarkdownAuditAdjuster)(nil)

func (r *RoundingRollingMarkdownAuditAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRollingMarkdownAuditAdjuster) Adjust(item *RollingMarkdownAudit, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedRollingMarkdownAuditAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RollingMarkdownAuditModifier = (*FlaggedRollingMarkdownAuditAdjuster)(nil)

func (f *FlaggedRollingMarkdownAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRollingMarkdownAuditAdjuster) Adjust(item *RollingMarkdownAudit, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// RollingMarkdownAuditEngine runs the rolling markdown audit steps in order and keeps a trace of each.
type RollingMarkdownAuditEngine struct {
	Steps   []RollingMarkdownAuditModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RollingMarkdownAuditEngine) Price(item *RollingMarkdownAudit) float64 {
	current := item.MeasuredValue()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RollingMarkdownAuditEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RollingMarkdownAuditEngine) EvaluateAll(items []*RollingMarkdownAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRollingMarkdownAuditEngine(flagsValue *flags.Registry) *RollingMarkdownAuditEngine {
	return &RollingMarkdownAuditEngine{
		Steps: []RollingMarkdownAuditModifier{
			&TitleRollingMarkdownAuditAdjuster{Factors: map[string]float64{"central": 1.02, "online": 0.99}},
			&RollingMarkdownAuditPackSizeOffsetAdjuster{Weight: 0.96},
			&CapRollingMarkdownAuditAdjuster{Cap: 8818.0},
			&RoundingRollingMarkdownAuditAdjuster{Step: 0.25},
			&FlaggedRollingMarkdownAuditAdjuster{
				Flags:   flagsValue,
				Flag:    "rolling-markdown-audit-fallback",
				Percent: -0.1,
			},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 17154.5,
	}
}

// RollingMarkdownAuditView how screens and exports show a rolling markdown audit.
type RollingMarkdownAuditView struct {
	Code        string
	TitleText   string
	Notes       string
	Description string
	PackSize    string
	Timezone    string
	StatusLabel string
}

func ToRollingMarkdownAuditView(item *RollingMarkdownAudit) *RollingMarkdownAuditView {
	return &RollingMarkdownAuditView{
		Code:        text.Truncate(item.Code, 80),
		TitleText:   item.Title,
		Notes:       item.Notes,
		Description: item.Description,
		PackSize:    strconv.Itoa(item.PackSize),
		Timezone:    text.Truncate(item.Timezone, 40),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRollingMarkdownAuditViews(items []*RollingMarkdownAudit) []*RollingMarkdownAuditView {
	views := []*RollingMarkdownAuditView{}
	for _, item := range items {
		views = append(views, ToRollingMarkdownAuditView(item))
	}
	return views
}

func SumRollingMarkdownAuditView(view *RollingMarkdownAuditView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return float64(parsedPackSize), nil
}

// RollingMarkdownAuditWorkflow moves rolling markdown audits through their life cycle and keeps a journal of
// what it did.
type RollingMarkdownAuditWorkflow struct {
	Store     RollingMarkdownAuditStore
	Validator *RollingMarkdownAuditValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RollingMarkdownAuditEngine
}

func (r *RollingMarkdownAuditWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RollingMarkdownAuditWorkflow) Open(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling markdown audit %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RollingMarkdownAuditStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (r *RollingMarkdownAuditWorkflow) Complete(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling markdown audit %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RollingMarkdownAuditStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (r *RollingMarkdownAuditWorkflow) Quote(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("rolling markdown audit %v not found", code)
	}
	result := r.Engine.Price(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RollingMarkdownAuditWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRollingMarkdownAuditWorkflow(store RollingMarkdownAuditStore, clockValue clock.Clock, flagsValue *flags.Registry) *RollingMarkdownAuditWorkflow {
	return &RollingMarkdownAuditWorkflow{
		Store:     store,
		Validator: DefaultRollingMarkdownAuditValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRollingMarkdownAuditEngine(flagsValue),
	}
}

func RollingMarkdownAuditSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

// ClassifyRollingMarkdownAudit names the band a rolling markdown audit score falls in.
func ClassifyRollingMarkdownAudit(score float64) string {
	if score < 61.7 {
		return "critical"
	}
	if score < 79.5 {
		return "watch"
	}
	if score < 84.7 {
		return "minimal"
	}
	return "medium"
}

// NormalizeRollingMarkdownAuditCode puts a rolling markdown audit code in its canonical RMA- form.
func NormalizeRollingMarkdownAuditCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RMA-") {
		return clean
	}
	return fmt.Sprintf("RMA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// RollingMarkdownAuditBudgetFit counts how many amounts fit in a budget of 88139.0, in order.
func RollingMarkdownAuditBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 88139.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
