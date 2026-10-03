package overrideitem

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

// FunnelQuotaStatus where a funnel quota is in its life cycle.
type FunnelQuotaStatus string

const (
	FunnelQuotaStatusProposed  FunnelQuotaStatus = "proposed"
	FunnelQuotaStatusApproved  FunnelQuotaStatus = "approved"
	FunnelQuotaStatusRejected  FunnelQuotaStatus = "rejected"
	FunnelQuotaStatusWithdrawn FunnelQuotaStatus = "withdrawn"
)

// FunnelQuota is a funnel quota. Its code is unique within a tenant.
type FunnelQuota struct {
	Code        string
	Label       string
	PackSize    int
	Retries     int
	ExternalRef string
	Archived    bool
	Rate        float64
	Status      FunnelQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FunnelQuota) IsTerminal() bool {
	switch f.Status {
	case FunnelQuotaStatusWithdrawn:
		return true
	}
	return false
}

func (f *FunnelQuota) CanMoveTo(next FunnelQuotaStatus) bool {
	switch f.Status {
	case FunnelQuotaStatusProposed:
		return next == FunnelQuotaStatusApproved || next == FunnelQuotaStatusWithdrawn
	case FunnelQuotaStatusApproved:
		return next == FunnelQuotaStatusRejected
	case FunnelQuotaStatusRejected:
		return next == FunnelQuotaStatusWithdrawn
	}
	return false
}

func (f *FunnelQuota) MoveTo(next FunnelQuotaStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("funnel quota %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FunnelQuota) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", f.Code, f.Label)
}

func (f *FunnelQuota) WeightedExposure() float64 {
	return math.Round((float64(f.PackSize)+f.Rate)*100) / 100
}

func (f *FunnelQuota) Copy() *FunnelQuota {
	return &FunnelQuota{
		Code:        f.Code,
		Label:       f.Label,
		PackSize:    f.PackSize,
		Retries:     f.Retries,
		ExternalRef: f.ExternalRef,
		Archived:    f.Archived,
		Rate:        f.Rate,
		Status:      f.Status,
	}
}

func (f *FunnelQuota) GroupKey() string {
	return text.Normalize(f.Label)
}

// NewFunnelQuota starts a funnel quota in status proposed.
func NewFunnelQuota(code string, label string) *FunnelQuota {
	return &FunnelQuota{
		Code:        code,
		Label:       label,
		PackSize:    0,
		Retries:     0,
		ExternalRef: "",
		Archived:    false,
		Rate:        0.0,
		Status:      FunnelQuotaStatusProposed,
	}
}

// FunnelQuotaRule is a rule a funnel quota must pass. Check returns its problems, or none.
type FunnelQuotaRule interface {
	Check(item *FunnelQuota) []string
}

type FunnelQuotaCodePrefixRule struct {
	Prefix string
}

var _ FunnelQuotaRule = (*FunnelQuotaCodePrefixRule)(nil)

func (f *FunnelQuotaCodePrefixRule) Check(item *FunnelQuota) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FunnelQuotaArchivedGuardRule struct {
	Limit int
}

var _ FunnelQuotaRule = (*FunnelQuotaArchivedGuardRule)(nil)

func (f *FunnelQuotaArchivedGuardRule) Check(item *FunnelQuota) []string {
	if item.Archived && item.PackSize > f.Limit {
		return []string{fmt.Sprintf("pack size %v exceeds %v while archived", item.PackSize, f.Limit)}
	}
	return []string{}
}

type FunnelQuotaLabelLengthRule struct {
	MaxLength int
}

var _ FunnelQuotaRule = (*FunnelQuotaLabelLengthRule)(nil)

func (f *FunnelQuotaLabelLengthRule) Check(item *FunnelQuota) []string {
	size := len(item.Label)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FunnelQuotaRequiredExternalRefRule struct {
	Message string
}

var _ FunnelQuotaRule = (*FunnelQuotaRequiredExternalRefRule)(nil)

func (f *FunnelQuotaRequiredExternalRefRule) Check(item *FunnelQuota) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FunnelQuotaPackSizeRangeRule struct {
	Min int
	Max int
}

var _ FunnelQuotaRule = (*FunnelQuotaPackSizeRangeRule)(nil)

func (f *FunnelQuotaPackSizeRangeRule) Check(item *FunnelQuota) []string {
	value := item.PackSize
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

// FunnelQuotaValidator runs every rule of a funnel quota.
type FunnelQuotaValidator struct {
	Rules []FunnelQuotaRule
}

func (f *FunnelQuotaValidator) Validate(item *FunnelQuota) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FunnelQuotaValidator) RequireValid(item *FunnelQuota) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FunnelQuotaValidator) ValidateAll(items []*FunnelQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFunnelQuotaValidator() *FunnelQuotaValidator {
	return &FunnelQuotaValidator{
		Rules: []FunnelQuotaRule{
			&FunnelQuotaCodePrefixRule{Prefix: "X"},
			&FunnelQuotaArchivedGuardRule{Limit: 16},
			&FunnelQuotaLabelLengthRule{MaxLength: 255},
			&FunnelQuotaRequiredExternalRefRule{Message: "funnel quota needs an entry"},
			&FunnelQuotaPackSizeRangeRule{Min: 80, Max: 120},
		},
	}
}

// FunnelQuotaStore keeps funnel quotas by code.
type FunnelQuotaStore interface {
	Find(code string) (*FunnelQuota, bool)
	Save(item *FunnelQuota)
	Remove(code string) bool
	List() []*FunnelQuota
}

// MemoryFunnelQuotaStore keeps records in memory, in the order they were first saved.
type MemoryFunnelQuotaStore struct {
	Items map[string]*FunnelQuota
	Order []string
}

var _ FunnelQuotaStore = (*MemoryFunnelQuotaStore)(nil)

func (m *MemoryFunnelQuotaStore) Find(code string) (*FunnelQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFunnelQuotaStore) Save(item *FunnelQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFunnelQuotaStore) Remove(code string) bool {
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

func (m *MemoryFunnelQuotaStore) List() []*FunnelQuota {
	out := []*FunnelQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFunnelQuotaStore() FunnelQuotaStore {
	return &MemoryFunnelQuotaStore{Items: map[string]*FunnelQuota{}, Order: []string{}}
}

// CachedFunnelQuotaStore serves reads from a short-lived cache in front of another store.
type CachedFunnelQuotaStore struct {
	Inner  FunnelQuotaStore
	Cache  *cache.TTLCache[*FunnelQuota]
	Hits   int
	Misses int
}

var _ FunnelQuotaStore = (*CachedFunnelQuotaStore)(nil)

func (c *CachedFunnelQuotaStore) Find(code string) (*FunnelQuota, bool) {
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

func (c *CachedFunnelQuotaStore) Save(item *FunnelQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFunnelQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFunnelQuotaStore) List() []*FunnelQuota {
	return c.Inner.List()
}

func NewCachedFunnelQuotaStore(inner FunnelQuotaStore, ttl int, clockValue clock.Clock) FunnelQuotaStore {
	return &CachedFunnelQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FunnelQuota](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FunnelQuotaQuery selects funnel quotas. Empty fields match all.
type FunnelQuotaQuery struct {
	Label       string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (f *FunnelQuotaQuery) Matches(item *FunnelQuota) bool {
	if f.Label != "" && text.Normalize(item.Label) != text.Normalize(f.Label) {
		return false
	}
	if item.PackSize < f.MinPackSize {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FunnelQuotaQuery) Apply(items []*FunnelQuota) []*FunnelQuota {
	matched := collections.Filter(items, func(candidate *FunnelQuota) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFunnelQuotas(store FunnelQuotaStore, query *FunnelQuotaQuery) []*FunnelQuota {
	return query.Apply(store.List())
}

// FunnelQuotaStep is one step of the funnel quota calculation.
type FunnelQuotaStep interface {
	Describe() string
	Adjust(item *FunnelQuota, value float64) float64
}

type LabelFunnelQuotaAdjuster struct {
	Factors map[string]float64
}

var _ FunnelQuotaStep = (*LabelFunnelQuotaAdjuster)(nil)

func (l *LabelFunnelQuotaAdjuster) Describe() string {
	return "by label"
}

func (l *LabelFunnelQuotaAdjuster) Adjust(item *FunnelQuota, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentFunnelQuotaAdjuster struct {
	Percent float64
}

var _ FunnelQuotaStep = (*PercentFunnelQuotaAdjuster)(nil)

func (p *PercentFunnelQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFunnelQuotaAdjuster) Adjust(item *FunnelQuota, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FunnelQuotaRateOffsetAdjuster struct {
	Weight float64
}

var _ FunnelQuotaStep = (*FunnelQuotaRateOffsetAdjuster)(nil)

func (f *FunnelQuotaRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", f.Weight)
}

func (f *FunnelQuotaRateOffsetAdjuster) Adjust(item *FunnelQuota, value float64) float64 {
	return value + item.Rate*f.Weight
}

// FunnelQuotaEngine runs the funnel quota steps in order and keeps a trace of each.
type FunnelQuotaEngine struct {
	Steps   []FunnelQuotaStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FunnelQuotaEngine) Run(item *FunnelQuota) float64 {
	current := item.WeightedExposure()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FunnelQuotaEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FunnelQuotaEngine) EvaluateAll(items []*FunnelQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Run(item)
	}
	return results
}

func DefaultFunnelQuotaEngine() *FunnelQuotaEngine {
	return &FunnelQuotaEngine{
		Steps: []FunnelQuotaStep{
			&LabelFunnelQuotaAdjuster{Factors: map[string]float64{"north": 1.16}},
			&PercentFunnelQuotaAdjuster{Percent: -15.9},
			&FunnelQuotaRateOffsetAdjuster{Weight: 1.17},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 25447.5,
	}
}

// FunnelQuotaView how screens and exports show a funnel quota.
type FunnelQuotaView struct {
	Code        string
	Label       string
	PackSize    string
	Retries     string
	ExternalRef string
	Archived    string
	Rate        string
	StatusLabel string
}

func ToFunnelQuotaView(item *FunnelQuota) *FunnelQuotaView {
	return &FunnelQuotaView{
		Code:        item.Code,
		Label:       item.Label,
		PackSize:    strconv.Itoa(item.PackSize),
		Retries:     strconv.Itoa(item.Retries),
		ExternalRef: text.Truncate(item.ExternalRef, 40),
		Archived:    fmt.Sprintf("%v", item.Archived),
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToFunnelQuotaViews(items []*FunnelQuota) []*FunnelQuotaView {
	views := []*FunnelQuotaView{}
	for _, item := range items {
		views = append(views, ToFunnelQuotaView(item))
	}
	return views
}

func SumFunnelQuotaView(view *FunnelQuotaView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return float64(parsedPackSize) + float64(parsedRetries) + parsedRate, nil
}

// FunnelQuotaDesk moves funnel quotas through their life cycle and keeps a journal of what it did.
type FunnelQuotaDesk struct {
	Store     FunnelQuotaStore
	Validator *FunnelQuotaValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FunnelQuotaEngine
}

func (f *FunnelQuotaDesk) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FunnelQuotaDesk) Open(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("funnel quota %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FunnelQuotaStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (f *FunnelQuotaDesk) Settle(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("funnel quota %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FunnelQuotaStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (f *FunnelQuotaDesk) Quote(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("funnel quota %v not found", code)
	}
	result := f.Engine.Run(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FunnelQuotaDesk) Scan(cutoff int) int {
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

func NewFunnelQuotaDesk(store FunnelQuotaStore, clockValue clock.Clock) *FunnelQuotaDesk {
	return &FunnelQuotaDesk{
		Store:     store,
		Validator: DefaultFunnelQuotaValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFunnelQuotaEngine(),
	}
}

// FunnelQuotaBudgetFit counts how many amounts fit in a budget of 97966.0, in order.
func FunnelQuotaBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 97966.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeFunnelQuotaCode puts a funnel quota code in its canonical FQ- form.
func NormalizeFunnelQuotaCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FQ-") {
		return clean
	}
	return fmt.Sprintf("FQ-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeFunnelQuotaLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func FunnelQuotaWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.98
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
