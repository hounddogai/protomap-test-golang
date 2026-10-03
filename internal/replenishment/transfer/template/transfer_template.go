// Package template holds the transfer template records of replenishment's transfer work, and the rules,
// stores, and calculations around them.
package template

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TransferTemplateStatus where a transfer template is in its life cycle.
type TransferTemplateStatus string

const (
	TransferTemplateStatusProposed  TransferTemplateStatus = "proposed"
	TransferTemplateStatusApproved  TransferTemplateStatus = "approved"
	TransferTemplateStatusRejected  TransferTemplateStatus = "rejected"
	TransferTemplateStatusWithdrawn TransferTemplateStatus = "withdrawn"
)

// TransferTemplate is a transfer template as the transfer team keeps it.
type TransferTemplate struct {
	Code        string
	Label       string
	Budget      float64
	SKU         string
	Attributes  map[string]string
	ExpiresAt   int
	Name        string
	ExternalRef string
	Status      TransferTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tt *TransferTemplate) IsTerminal() bool {
	switch tt.Status {
	case TransferTemplateStatusWithdrawn:
		return true
	}
	return false
}

func (tt *TransferTemplate) CanMoveTo(next TransferTemplateStatus) bool {
	switch tt.Status {
	case TransferTemplateStatusProposed:
		switch next {
		case TransferTemplateStatusApproved:
			return true
		}
		return false
	case TransferTemplateStatusApproved:
		return next == TransferTemplateStatusRejected || next == TransferTemplateStatusWithdrawn
	case TransferTemplateStatusRejected:
		return next == TransferTemplateStatusWithdrawn
	}
	return false
}

func (tt *TransferTemplate) MoveTo(next TransferTemplateStatus) error {
	if !tt.CanMoveTo(next) {
		return fmt.Errorf("transfer template %v cannot move from %v to %v", tt.Code, tt.Status, next)
	}
	tt.Status = next
	tt.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (tt *TransferTemplate) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", tt.Code, tt.Label)
}

func (tt *TransferTemplate) Attribute(key string, fallback string) string {
	found, ok := tt.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (tt *TransferTemplate) WeightedExposure() float64 {
	return math.Round((tt.Budget-float64(tt.ExpiresAt))*100) / 100
}

func (tt *TransferTemplate) Copy() *TransferTemplate {
	return &TransferTemplate{
		Code:        tt.Code,
		Label:       tt.Label,
		Budget:      tt.Budget,
		SKU:         tt.SKU,
		Attributes:  tt.Attributes,
		ExpiresAt:   tt.ExpiresAt,
		Name:        tt.Name,
		ExternalRef: tt.ExternalRef,
		Status:      tt.Status,
	}
}

func (tt *TransferTemplate) GroupKey() string {
	return text.Normalize(tt.Label)
}

// NewTransferTemplate starts a transfer template in status proposed.
func NewTransferTemplate(code string, label string) *TransferTemplate {
	return &TransferTemplate{
		Code:        code,
		Label:       label,
		Budget:      0.0,
		SKU:         "",
		Attributes:  map[string]string{},
		ExpiresAt:   0,
		Name:        "",
		ExternalRef: "",
		Status:      TransferTemplateStatusProposed,
	}
}

// TransferTemplateRule is a rule a transfer template must pass. Check returns its problems, or none.
type TransferTemplateRule interface {
	Check(item *TransferTemplate) []string
}

type TransferTemplateAllowedLabelRule struct {
	Allowed []string
}

var _ TransferTemplateRule = (*TransferTemplateAllowedLabelRule)(nil)

func (ttalr *TransferTemplateAllowedLabelRule) Check(item *TransferTemplate) []string {
	if len(ttalr.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(ttalr.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is missing", item.Label)}
	}
	return []string{}
}

type TransferTemplateCodePrefixRule struct {
	Prefix string
}

var _ TransferTemplateRule = (*TransferTemplateCodePrefixRule)(nil)

func (ttcpr *TransferTemplateCodePrefixRule) Check(item *TransferTemplate) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(ttcpr.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", ttcpr.Prefix)}
	}
	return []string{}
}

type TransferTemplateLabelLengthRule struct {
	MaxLength int
}

var _ TransferTemplateRule = (*TransferTemplateLabelLengthRule)(nil)

func (ttllr *TransferTemplateLabelLengthRule) Check(item *TransferTemplate) []string {
	size := len(item.Label)
	if size > ttllr.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, ttllr.MaxLength)}
	}
	return []string{}
}

type TransferTemplateRequiredSKURule struct {
	Message string
}

var _ TransferTemplateRule = (*TransferTemplateRequiredSKURule)(nil)

func (ttrsr *TransferTemplateRequiredSKURule) Check(item *TransferTemplate) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{ttrsr.Message}
	}
	return []string{}
}

type TransferTemplateRequiredCodeRule struct {
	Message string
}

var _ TransferTemplateRule = (*TransferTemplateRequiredCodeRule)(nil)

func (ttrcr *TransferTemplateRequiredCodeRule) Check(item *TransferTemplate) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{ttrcr.Message}
	}
	return []string{}
}

// TransferTemplateValidator runs every rule of a transfer template.
type TransferTemplateValidator struct {
	Rules []TransferTemplateRule
}

func (ttv *TransferTemplateValidator) Validate(item *TransferTemplate) []string {
	problems := []string{}
	for _, rule := range ttv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (ttv *TransferTemplateValidator) RequireValid(item *TransferTemplate) error {
	problems := ttv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (ttv *TransferTemplateValidator) ValidateAll(items []*TransferTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := ttv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTransferTemplateValidator() *TransferTemplateValidator {
	return &TransferTemplateValidator{
		Rules: []TransferTemplateRule{
			&TransferTemplateAllowedLabelRule{Allowed: []string{"rolling"}},
			&TransferTemplateCodePrefixRule{Prefix: "ACM"},
			&TransferTemplateLabelLengthRule{MaxLength: 3600},
			&TransferTemplateRequiredSKURule{Message: "transfer template needs this field"},
			&TransferTemplateRequiredCodeRule{Message: "transfer template needs an entry"},
		},
	}
}

// TransferTemplateStore keeps transfer templates by code.
type TransferTemplateStore interface {
	Find(code string) (*TransferTemplate, bool)
	Save(item *TransferTemplate)
	Remove(code string) bool
	List() []*TransferTemplate
}

// MemoryTransferTemplateStore keeps records in memory, in the order they were first saved.
type MemoryTransferTemplateStore struct {
	Items map[string]*TransferTemplate
	Order []string
}

var _ TransferTemplateStore = (*MemoryTransferTemplateStore)(nil)

func (m *MemoryTransferTemplateStore) Find(code string) (*TransferTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTransferTemplateStore) Save(item *TransferTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTransferTemplateStore) Remove(code string) bool {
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

func (m *MemoryTransferTemplateStore) List() []*TransferTemplate {
	out := []*TransferTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTransferTemplateStore() TransferTemplateStore {
	return &MemoryTransferTemplateStore{Items: map[string]*TransferTemplate{}, Order: []string{}}
}

// CachedTransferTemplateStore serves reads from a short-lived cache in front of another store.
type CachedTransferTemplateStore struct {
	Inner  TransferTemplateStore
	Cache  *cache.TTLCache[*TransferTemplate]
	Hits   int
	Misses int
}

var _ TransferTemplateStore = (*CachedTransferTemplateStore)(nil)

func (c *CachedTransferTemplateStore) Find(code string) (*TransferTemplate, bool) {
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

func (c *CachedTransferTemplateStore) Save(item *TransferTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTransferTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTransferTemplateStore) List() []*TransferTemplate {
	return c.Inner.List()
}

func NewCachedTransferTemplateStore(inner TransferTemplateStore, ttl int, clockValue clock.Clock) TransferTemplateStore {
	return &CachedTransferTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TransferTemplate](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TransferTemplateQuery selects transfer templates. Empty fields match all.
type TransferTemplateQuery struct {
	Label        string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (ttq *TransferTemplateQuery) Matches(item *TransferTemplate) bool {
	if ttq.Label != "" && text.Normalize(item.Label) != text.Normalize(ttq.Label) {
		return false
	}
	if item.ExpiresAt < ttq.MinExpiresAt {
		return false
	}
	if len(ttq.Statuses) > 0 && !slices.Contains(ttq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (ttq *TransferTemplateQuery) Apply(items []*TransferTemplate) []*TransferTemplate {
	matched := collections.Filter(items, func(candidate *TransferTemplate) bool { return ttq.Matches(candidate) })
	if ttq.Limit > 0 && len(matched) > ttq.Limit {
		return collections.Take(matched, ttq.Limit)
	}
	return matched
}

func FindTransferTemplates(store TransferTemplateStore, query *TransferTemplateQuery) []*TransferTemplate {
	return query.Apply(store.List())
}

// TransferTemplateAdjuster is one step of the transfer template calculation.
type TransferTemplateAdjuster interface {
	Describe() string
	Adjust(item *TransferTemplate, value float64) float64
}

type TransferTemplateBudgetOffsetAdjuster struct {
	Weight float64
}

var _ TransferTemplateAdjuster = (*TransferTemplateBudgetOffsetAdjuster)(nil)

func (ttboa *TransferTemplateBudgetOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus budget times %v", ttboa.Weight)
}

func (ttboa *TransferTemplateBudgetOffsetAdjuster) Adjust(item *TransferTemplate, value float64) float64 {
	return value + item.Budget*ttboa.Weight
}

type PercentTransferTemplateAdjuster struct {
	Percent float64
}

var _ TransferTemplateAdjuster = (*PercentTransferTemplateAdjuster)(nil)

func (p *PercentTransferTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTransferTemplateAdjuster) Adjust(item *TransferTemplate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumTransferTemplateAdjuster struct {
	Minimum float64
}

var _ TransferTemplateAdjuster = (*MinimumTransferTemplateAdjuster)(nil)

func (m *MinimumTransferTemplateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTransferTemplateAdjuster) Adjust(item *TransferTemplate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredTransferTemplateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TransferTemplateAdjuster = (*TieredTransferTemplateAdjuster)(nil)

func (ttta *TieredTransferTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttta.Bounds))
}

func (ttta *TieredTransferTemplateAdjuster) Adjust(item *TransferTemplate, value float64) float64 {
	for index := range len(ttta.Bounds) {
		if value <= ttta.Bounds[index] && index < len(ttta.Rates) {
			return value * ttta.Rates[index]
		}
	}
	return value
}

type LabelTransferTemplateAdjuster struct {
	Factors map[string]float64
}

var _ TransferTemplateAdjuster = (*LabelTransferTemplateAdjuster)(nil)

func (l *LabelTransferTemplateAdjuster) Describe() string {
	return "by label"
}

func (l *LabelTransferTemplateAdjuster) Adjust(item *TransferTemplate, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedTransferTemplateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TransferTemplateAdjuster = (*FlaggedTransferTemplateAdjuster)(nil)

func (f *FlaggedTransferTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTransferTemplateAdjuster) Adjust(item *TransferTemplate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// TransferTemplateEngine runs the transfer template steps in order and keeps a trace of each.
type TransferTemplateEngine struct {
	Steps   []TransferTemplateAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tte *TransferTemplateEngine) Evaluate(item *TransferTemplate) float64 {
	current := item.WeightedExposure()
	tte.Trace = []string{}
	for index := range len(tte.Steps) {
		step := tte.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tte.Trace = append(tte.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tte.Floor {
		return tte.Floor
	}
	if current > tte.Ceiling {
		return tte.Ceiling
	}
	return current
}

func (tte *TransferTemplateEngine) Explain() string {
	return strings.Join(tte.Trace, "\n")
}

func (tte *TransferTemplateEngine) EvaluateAll(items []*TransferTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tte.Evaluate(item)
	}
	return results
}

func DefaultTransferTemplateEngine(flagsValue *flags.Registry) *TransferTemplateEngine {
	return &TransferTemplateEngine{
		Steps: []TransferTemplateAdjuster{
			&TransferTemplateBudgetOffsetAdjuster{Weight: 0.04},
			&PercentTransferTemplateAdjuster{Percent: -0.5},
			&MinimumTransferTemplateAdjuster{Minimum: 21.0},
			&TieredTransferTemplateAdjuster{
				Bounds: []float64{3907.0, 4707.0, 4722.0, 9350.0},
				Rates:  []float64{1.2, 0.93, 1.13, 0.95},
			},
			&LabelTransferTemplateAdjuster{Factors: map[string]float64{"north": 0.77, "retail": 1.02}},
			&FlaggedTransferTemplateAdjuster{
				Flags:   flagsValue,
				Flag:    "transfer-template-regional",
				Percent: 1.3,
			},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 30205.8,
	}
}

// TransferTemplateView how screens and exports show a transfer template.
type TransferTemplateView struct {
	Code        string
	Label       string
	Budget      string
	SKU         string
	ExpiresAt   string
	Name        string
	ExternalRef string
	StatusLabel string
}

func ToTransferTemplateView(item *TransferTemplate) *TransferTemplateView {
	return &TransferTemplateView{
		Code:        text.Truncate(item.Code, 120),
		Label:       text.Truncate(item.Label, 120),
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		SKU:         text.Truncate(item.SKU, 120),
		ExpiresAt:   strconv.Itoa(item.ExpiresAt),
		Name:        text.Truncate(item.Name, 64),
		ExternalRef: text.Truncate(item.ExternalRef, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToTransferTemplateViews(items []*TransferTemplate) []*TransferTemplateView {
	views := []*TransferTemplateView{}
	for _, item := range items {
		views = append(views, ToTransferTemplateView(item))
	}
	return views
}

func SumTransferTemplateView(view *TransferTemplateView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return parsedBudget + float64(parsedExpiresAt), nil
}

// TransferTemplateCoordinator moves transfer templates through their life cycle and keeps a journal of what
// it did.
type TransferTemplateCoordinator struct {
	Store     TransferTemplateStore
	Validator *TransferTemplateValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TransferTemplateEngine
}

func (ttc *TransferTemplateCoordinator) note(message string) {
	ttc.Journal = append(ttc.Journal, fmt.Sprintf("%v %v", ttc.Clock.Now(), message))
}

func (ttc *TransferTemplateCoordinator) Open(code string) error {
	item, ok := ttc.Store.Find(code)
	if !ok {
		return fmt.Errorf("transfer template %v not found", code)
	}
	if err := ttc.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TransferTemplateStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	ttc.Store.Save(item)
	ttc.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (ttc *TransferTemplateCoordinator) Finish(code string, reason string) error {
	item, ok := ttc.Store.Find(code)
	if !ok {
		return fmt.Errorf("transfer template %v not found", code)
	}
	if item.IsTerminal() {
		ttc.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TransferTemplateStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	ttc.Store.Save(item)
	ttc.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (ttc *TransferTemplateCoordinator) Estimate(code string) (float64, error) {
	item, ok := ttc.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("transfer template %v not found", code)
	}
	result := ttc.Engine.Evaluate(item)
	ttc.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (ttc *TransferTemplateCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range ttc.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
			continue
		}
		problems := ttc.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		ttc.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTransferTemplateCoordinator(store TransferTemplateStore, clockValue clock.Clock, flagsValue *flags.Registry) *TransferTemplateCoordinator {
	return &TransferTemplateCoordinator{
		Store:     store,
		Validator: DefaultTransferTemplateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTransferTemplateEngine(flagsValue),
	}
}

func MergeTransferTemplateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func TransferTemplateBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ProbeTransferTemplate runs the default retry policy against a probe that succeeds late.
func ProbeTransferTemplate() int {
	policy := retry.DefaultPolicy("transfer-template")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
