package feedprofile

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingCatalogFeedOverrideStatus where a rolling catalog feed override is in its life cycle.
type RollingCatalogFeedOverrideStatus string

const (
	RollingCatalogFeedOverrideStatusProposed  RollingCatalogFeedOverrideStatus = "proposed"
	RollingCatalogFeedOverrideStatusApproved  RollingCatalogFeedOverrideStatus = "approved"
	RollingCatalogFeedOverrideStatusRejected  RollingCatalogFeedOverrideStatus = "rejected"
	RollingCatalogFeedOverrideStatusWithdrawn RollingCatalogFeedOverrideStatus = "withdrawn"
)

// RollingCatalogFeedOverride is a rolling catalog feed override as the catalog feed team keeps it.
type RollingCatalogFeedOverride struct {
	Code      string
	Title     string
	Margin    float64
	BatchSize int
	ExpiresAt int
	VendorID  string
	StartsAt  int
	Priority  int
	Revision  int
	Visible   bool
	Status    RollingCatalogFeedOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingCatalogFeedOverride) IsTerminal() bool {
	switch r.Status {
	case RollingCatalogFeedOverrideStatusWithdrawn:
		return true
	}
	return false
}

func (r *RollingCatalogFeedOverride) CanMoveTo(next RollingCatalogFeedOverrideStatus) bool {
	switch r.Status {
	case RollingCatalogFeedOverrideStatusProposed:
		return next == RollingCatalogFeedOverrideStatusApproved || next == RollingCatalogFeedOverrideStatusRejected
	case RollingCatalogFeedOverrideStatusApproved:
		switch next {
		case RollingCatalogFeedOverrideStatusRejected, RollingCatalogFeedOverrideStatusWithdrawn:
			return true
		}
		return false
	case RollingCatalogFeedOverrideStatusRejected:
		switch next {
		case RollingCatalogFeedOverrideStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (r *RollingCatalogFeedOverride) MoveTo(next RollingCatalogFeedOverrideStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling catalog feed override %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.ExpiresAt = int(time.Now().Unix())
	r.Revision += 1
	return nil
}

func (r *RollingCatalogFeedOverride) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Title)
}

func (r *RollingCatalogFeedOverride) NetTotal() float64 {
	return math.Round(float64(r.Revision)*float64(r.ExpiresAt)*100) / 100
}

func (r *RollingCatalogFeedOverride) Copy() *RollingCatalogFeedOverride {
	return &RollingCatalogFeedOverride{
		Code:      r.Code,
		Title:     r.Title,
		Margin:    r.Margin,
		BatchSize: r.BatchSize,
		ExpiresAt: r.ExpiresAt,
		VendorID:  r.VendorID,
		StartsAt:  r.StartsAt,
		Priority:  r.Priority,
		Revision:  r.Revision,
		Visible:   r.Visible,
		Status:    r.Status,
	}
}

func (r *RollingCatalogFeedOverride) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRollingCatalogFeedOverride starts a rolling catalog feed override in status proposed.
func NewRollingCatalogFeedOverride(code string, title string) *RollingCatalogFeedOverride {
	return &RollingCatalogFeedOverride{
		Code:      code,
		Title:     title,
		Margin:    0.0,
		BatchSize: 0,
		ExpiresAt: 0,
		VendorID:  "",
		StartsAt:  0,
		Priority:  0,
		Revision:  0,
		Visible:   false,
		Status:    RollingCatalogFeedOverrideStatusProposed,
	}
}

// RollingCatalogFeedOverrideRule is a rule a rolling catalog feed override must pass. Check returns its
// problems, or none.
type RollingCatalogFeedOverrideRule interface {
	Check(item *RollingCatalogFeedOverride) []string
}

type RollingCatalogFeedOverrideVisibleGuardRule struct {
	Limit float64
}

var _ RollingCatalogFeedOverrideRule = (*RollingCatalogFeedOverrideVisibleGuardRule)(nil)

func (r *RollingCatalogFeedOverrideVisibleGuardRule) Check(item *RollingCatalogFeedOverride) []string {
	if item.Visible && item.Margin > r.Limit {
		return []string{fmt.Sprintf("margin %v exceeds %v while visible", item.Margin, r.Limit)}
	}
	return []string{}
}

type RollingCatalogFeedOverrideBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ RollingCatalogFeedOverrideRule = (*RollingCatalogFeedOverrideBatchSizeRangeRule)(nil)

func (r *RollingCatalogFeedOverrideBatchSizeRangeRule) Check(item *RollingCatalogFeedOverride) []string {
	value := item.BatchSize
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("batch size %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RollingCatalogFeedOverrideCodeLengthRule struct {
	MaxLength int
}

var _ RollingCatalogFeedOverrideRule = (*RollingCatalogFeedOverrideCodeLengthRule)(nil)

func (r *RollingCatalogFeedOverrideCodeLengthRule) Check(item *RollingCatalogFeedOverride) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingCatalogFeedOverrideStartsAtRangeRule struct {
	Min int
	Max int
}

var _ RollingCatalogFeedOverrideRule = (*RollingCatalogFeedOverrideStartsAtRangeRule)(nil)

func (r *RollingCatalogFeedOverrideStartsAtRangeRule) Check(item *RollingCatalogFeedOverride) []string {
	value := item.StartsAt
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RollingCatalogFeedOverrideRequiredTitleRule struct {
	Message string
}

var _ RollingCatalogFeedOverrideRule = (*RollingCatalogFeedOverrideRequiredTitleRule)(nil)

func (r *RollingCatalogFeedOverrideRequiredTitleRule) Check(item *RollingCatalogFeedOverride) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RollingCatalogFeedOverrideValidator runs every rule of a rolling catalog feed override.
type RollingCatalogFeedOverrideValidator struct {
	Rules []RollingCatalogFeedOverrideRule
}

func (r *RollingCatalogFeedOverrideValidator) Validate(item *RollingCatalogFeedOverride) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingCatalogFeedOverrideValidator) RequireValid(item *RollingCatalogFeedOverride) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingCatalogFeedOverrideValidator) ValidateAll(items []*RollingCatalogFeedOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingCatalogFeedOverrideValidator() *RollingCatalogFeedOverrideValidator {
	return &RollingCatalogFeedOverrideValidator{
		Rules: []RollingCatalogFeedOverrideRule{
			&RollingCatalogFeedOverrideVisibleGuardRule{Limit: 9.1},
			&RollingCatalogFeedOverrideBatchSizeRangeRule{Min: 32, Max: 80},
			&RollingCatalogFeedOverrideCodeLengthRule{MaxLength: 120},
			&RollingCatalogFeedOverrideStartsAtRangeRule{Min: 80, Max: 3600},
			&RollingCatalogFeedOverrideRequiredTitleRule{
				Message: "rolling catalog feed override needs an entry",
			},
		},
	}
}

// RollingCatalogFeedOverrideStore keeps rolling catalog feed overrides by code.
type RollingCatalogFeedOverrideStore interface {
	Find(code string) (*RollingCatalogFeedOverride, bool)
	Save(item *RollingCatalogFeedOverride)
	Remove(code string) bool
	List() []*RollingCatalogFeedOverride
}

// MemoryRollingCatalogFeedOverrideStore keeps records in memory, in the order they were first saved.
type MemoryRollingCatalogFeedOverrideStore struct {
	Items map[string]*RollingCatalogFeedOverride
	Order []string
}

var _ RollingCatalogFeedOverrideStore = (*MemoryRollingCatalogFeedOverrideStore)(nil)

func (m *MemoryRollingCatalogFeedOverrideStore) Find(code string) (*RollingCatalogFeedOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingCatalogFeedOverrideStore) Save(item *RollingCatalogFeedOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingCatalogFeedOverrideStore) Remove(code string) bool {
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

func (m *MemoryRollingCatalogFeedOverrideStore) List() []*RollingCatalogFeedOverride {
	out := []*RollingCatalogFeedOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingCatalogFeedOverrideStore() RollingCatalogFeedOverrideStore {
	return &MemoryRollingCatalogFeedOverrideStore{
		Items: map[string]*RollingCatalogFeedOverride{},
		Order: []string{},
	}
}

// CachedRollingCatalogFeedOverrideStore serves reads from a short-lived cache in front of another store.
type CachedRollingCatalogFeedOverrideStore struct {
	Inner  RollingCatalogFeedOverrideStore
	Cache  *cache.TTLCache[*RollingCatalogFeedOverride]
	Hits   int
	Misses int
}

var _ RollingCatalogFeedOverrideStore = (*CachedRollingCatalogFeedOverrideStore)(nil)

func (c *CachedRollingCatalogFeedOverrideStore) Find(code string) (*RollingCatalogFeedOverride, bool) {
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

func (c *CachedRollingCatalogFeedOverrideStore) Save(item *RollingCatalogFeedOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingCatalogFeedOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingCatalogFeedOverrideStore) List() []*RollingCatalogFeedOverride {
	return c.Inner.List()
}

func NewCachedRollingCatalogFeedOverrideStore(inner RollingCatalogFeedOverrideStore, ttl int, clockValue clock.Clock) RollingCatalogFeedOverrideStore {
	return &CachedRollingCatalogFeedOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingCatalogFeedOverride](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingCatalogFeedOverrideQuery selects rolling catalog feed overrides. Empty fields match all.
type RollingCatalogFeedOverrideQuery struct {
	Title       string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (r *RollingCatalogFeedOverrideQuery) Matches(item *RollingCatalogFeedOverride) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.StartsAt < r.MinStartsAt {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingCatalogFeedOverrideQuery) Apply(items []*RollingCatalogFeedOverride) []*RollingCatalogFeedOverride {
	matched := collections.Filter(items, func(candidate *RollingCatalogFeedOverride) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingCatalogFeedOverrides(store RollingCatalogFeedOverrideStore, query *RollingCatalogFeedOverrideQuery) []*RollingCatalogFeedOverride {
	return query.Apply(store.List())
}

// RollingCatalogFeedOverrideFactor is one step of the rolling catalog feed override calculation.
type RollingCatalogFeedOverrideFactor interface {
	Describe() string
	Adjust(item *RollingCatalogFeedOverride, value float64) float64
}

type RollingCatalogFeedOverrideStartsAtOffsetAdjuster struct {
	Weight float64
}

var _ RollingCatalogFeedOverrideFactor = (*RollingCatalogFeedOverrideStartsAtOffsetAdjuster)(nil)

func (r *RollingCatalogFeedOverrideStartsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus starts at times %v", r.Weight)
}

func (r *RollingCatalogFeedOverrideStartsAtOffsetAdjuster) Adjust(item *RollingCatalogFeedOverride, value float64) float64 {
	return value + float64(item.StartsAt)*r.Weight
}

type PercentRollingCatalogFeedOverrideAdjuster struct {
	Percent float64
}

var _ RollingCatalogFeedOverrideFactor = (*PercentRollingCatalogFeedOverrideAdjuster)(nil)

func (p *PercentRollingCatalogFeedOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRollingCatalogFeedOverrideAdjuster) Adjust(item *RollingCatalogFeedOverride, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumRollingCatalogFeedOverrideAdjuster struct {
	Minimum float64
}

var _ RollingCatalogFeedOverrideFactor = (*MinimumRollingCatalogFeedOverrideAdjuster)(nil)

func (m *MinimumRollingCatalogFeedOverrideAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRollingCatalogFeedOverrideAdjuster) Adjust(item *RollingCatalogFeedOverride, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// RollingCatalogFeedOverrideEngine runs the rolling catalog feed override steps in order and keeps a trace of
// each.
type RollingCatalogFeedOverrideEngine struct {
	Steps   []RollingCatalogFeedOverrideFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RollingCatalogFeedOverrideEngine) Price(item *RollingCatalogFeedOverride) float64 {
	current := item.NetTotal()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RollingCatalogFeedOverrideEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RollingCatalogFeedOverrideEngine) EvaluateAll(items []*RollingCatalogFeedOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRollingCatalogFeedOverrideEngine() *RollingCatalogFeedOverrideEngine {
	return &RollingCatalogFeedOverrideEngine{
		Steps: []RollingCatalogFeedOverrideFactor{
			&RollingCatalogFeedOverrideStartsAtOffsetAdjuster{Weight: 0.73},
			&PercentRollingCatalogFeedOverrideAdjuster{Percent: -18.0},
			&MinimumRollingCatalogFeedOverrideAdjuster{Minimum: 38.3},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 48106.9,
	}
}

// RollingCatalogFeedOverrideView how screens and exports show a rolling catalog feed override.
type RollingCatalogFeedOverrideView struct {
	CodeText      string
	TitleText     string
	Margin        string
	BatchSizeText string
	ExpiresAt     string
	VendorID      string
	StartsAt      string
	Priority      string
	Revision      string
	VisibleText   string
	StatusLabel   string
}

func ToRollingCatalogFeedOverrideView(item *RollingCatalogFeedOverride) *RollingCatalogFeedOverrideView {
	return &RollingCatalogFeedOverrideView{
		CodeText:      text.Truncate(item.Code, 40),
		TitleText:     item.Title,
		Margin:        strconv.FormatFloat(item.Margin, 'f', 2, 64),
		BatchSizeText: strconv.Itoa(item.BatchSize),
		ExpiresAt:     strconv.Itoa(item.ExpiresAt),
		VendorID:      item.VendorID,
		StartsAt:      strconv.Itoa(item.StartsAt),
		Priority:      strconv.Itoa(item.Priority),
		Revision:      strconv.Itoa(item.Revision),
		VisibleText:   fmt.Sprintf("%v", item.Visible),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToRollingCatalogFeedOverrideViews(items []*RollingCatalogFeedOverride) []*RollingCatalogFeedOverrideView {
	views := []*RollingCatalogFeedOverrideView{}
	for _, item := range items {
		views = append(views, ToRollingCatalogFeedOverrideView(item))
	}
	return views
}

func SumRollingCatalogFeedOverrideView(view *RollingCatalogFeedOverrideView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return parsedMargin + float64(parsedBatchSize) + float64(parsedExpiresAt), nil
}

// RollingCatalogFeedOverrideWorkflow moves rolling catalog feed overrides through their life cycle and keeps
// a journal of what it did.
type RollingCatalogFeedOverrideWorkflow struct {
	Store     RollingCatalogFeedOverrideStore
	Validator *RollingCatalogFeedOverrideValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RollingCatalogFeedOverrideEngine
}

func (r *RollingCatalogFeedOverrideWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RollingCatalogFeedOverrideWorkflow) Open(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling catalog feed override %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RollingCatalogFeedOverrideStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (r *RollingCatalogFeedOverrideWorkflow) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling catalog feed override %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RollingCatalogFeedOverrideStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (r *RollingCatalogFeedOverrideWorkflow) Score(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("rolling catalog feed override %v not found", code)
	}
	result := r.Engine.Price(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RollingCatalogFeedOverrideWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewRollingCatalogFeedOverrideWorkflow(store RollingCatalogFeedOverrideStore, clockValue clock.Clock) *RollingCatalogFeedOverrideWorkflow {
	return &RollingCatalogFeedOverrideWorkflow{
		Store:     store,
		Validator: DefaultRollingCatalogFeedOverrideValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRollingCatalogFeedOverrideEngine(),
	}
}

// NormalizeRollingCatalogFeedOverrideCode puts a rolling catalog feed override code in its canonical RCFO-
// form.
func NormalizeRollingCatalogFeedOverrideCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RCFO-") {
		return clean
	}
	return fmt.Sprintf("RCFO-%v", strings.ReplaceAll(clean, " ", "-"))
}

func RollingCatalogFeedOverrideSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

func RollingCatalogFeedOverrideWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.44
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// RollingCatalogFeedOverrideBudgetFit counts how many amounts fit in a budget of 3273.0, in order.
func RollingCatalogFeedOverrideBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 3273.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
