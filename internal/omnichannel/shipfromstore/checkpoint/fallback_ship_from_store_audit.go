package checkpoint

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackShipFromStoreAuditStatus where a fallback ship from store audit is in its life cycle.
type FallbackShipFromStoreAuditStatus string

const (
	FallbackShipFromStoreAuditStatusNew     FallbackShipFromStoreAuditStatus = "new"
	FallbackShipFromStoreAuditStatusQueued  FallbackShipFromStoreAuditStatus = "queued"
	FallbackShipFromStoreAuditStatusRunning FallbackShipFromStoreAuditStatus = "running"
	FallbackShipFromStoreAuditStatusDone    FallbackShipFromStoreAuditStatus = "done"
	FallbackShipFromStoreAuditStatusFailed  FallbackShipFromStoreAuditStatus = "failed"
)

// FallbackShipFromStoreAudit is the record of a fallback ship from store audit and its current status.
type FallbackShipFromStoreAudit struct {
	Code      string
	Label     string
	StoreID   string
	Discount  float64
	Brand     string
	Region    string
	Revision  int
	CreatedAt int
	Ceiling   float64
	Status    FallbackShipFromStoreAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackShipFromStoreAudit) IsTerminal() bool {
	switch f.Status {
	case FallbackShipFromStoreAuditStatusFailed:
		return true
	}
	return false
}

func (f *FallbackShipFromStoreAudit) CanMoveTo(next FallbackShipFromStoreAuditStatus) bool {
	switch f.Status {
	case FallbackShipFromStoreAuditStatusNew:
		return next == FallbackShipFromStoreAuditStatusQueued || next == FallbackShipFromStoreAuditStatusDone
	case FallbackShipFromStoreAuditStatusQueued:
		return next == FallbackShipFromStoreAuditStatusRunning || next == FallbackShipFromStoreAuditStatusFailed
	case FallbackShipFromStoreAuditStatusRunning:
		return next == FallbackShipFromStoreAuditStatusDone || next == FallbackShipFromStoreAuditStatusFailed
	case FallbackShipFromStoreAuditStatusDone:
		return next == FallbackShipFromStoreAuditStatusFailed
	}
	return false
}

func (f *FallbackShipFromStoreAudit) MoveTo(next FallbackShipFromStoreAuditStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback ship from store audit %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.CreatedAt = int(time.Now().Unix())
	f.Revision += 1
	return nil
}

func (f *FallbackShipFromStoreAudit) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "fallback ship from store audit", f.Code)
}

func (f *FallbackShipFromStoreAudit) ProjectedValue() float64 {
	return math.Round((f.Discount-f.Ceiling)*100) / 100
}

func (f *FallbackShipFromStoreAudit) Copy() *FallbackShipFromStoreAudit {
	return &FallbackShipFromStoreAudit{
		Code:      f.Code,
		Label:     f.Label,
		StoreID:   f.StoreID,
		Discount:  f.Discount,
		Brand:     f.Brand,
		Region:    f.Region,
		Revision:  f.Revision,
		CreatedAt: f.CreatedAt,
		Ceiling:   f.Ceiling,
		Status:    f.Status,
	}
}

func (f *FallbackShipFromStoreAudit) GroupKey() string {
	return text.Normalize(f.Region)
}

// NewFallbackShipFromStoreAudit starts a fallback ship from store audit in status new.
func NewFallbackShipFromStoreAudit(code string, label string) *FallbackShipFromStoreAudit {
	return &FallbackShipFromStoreAudit{
		Code:      code,
		Label:     label,
		StoreID:   "",
		Discount:  0.0,
		Brand:     "",
		Region:    "",
		Revision:  0,
		CreatedAt: 0,
		Ceiling:   0.0,
		Status:    FallbackShipFromStoreAuditStatusNew,
	}
}

// FallbackShipFromStoreAuditRule is a rule a fallback ship from store audit must pass. Check returns its
// problems, or none.
type FallbackShipFromStoreAuditRule interface {
	Check(item *FallbackShipFromStoreAudit) []string
}

type FallbackShipFromStoreAuditBrandLengthRule struct {
	MaxLength int
}

var _ FallbackShipFromStoreAuditRule = (*FallbackShipFromStoreAuditBrandLengthRule)(nil)

func (f *FallbackShipFromStoreAuditBrandLengthRule) Check(item *FallbackShipFromStoreAudit) []string {
	size := len(item.Brand)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackShipFromStoreAuditCodePrefixRule struct {
	Prefix string
}

var _ FallbackShipFromStoreAuditRule = (*FallbackShipFromStoreAuditCodePrefixRule)(nil)

func (f *FallbackShipFromStoreAuditCodePrefixRule) Check(item *FallbackShipFromStoreAudit) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FallbackShipFromStoreAuditRequiredStoreIDRule struct {
	Message string
}

var _ FallbackShipFromStoreAuditRule = (*FallbackShipFromStoreAuditRequiredStoreIDRule)(nil)

func (f *FallbackShipFromStoreAuditRequiredStoreIDRule) Check(item *FallbackShipFromStoreAudit) []string {
	if strings.TrimSpace(item.StoreID) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackShipFromStoreAuditLabelLengthRule struct {
	MaxLength int
}

var _ FallbackShipFromStoreAuditRule = (*FallbackShipFromStoreAuditLabelLengthRule)(nil)

func (f *FallbackShipFromStoreAuditLabelLengthRule) Check(item *FallbackShipFromStoreAudit) []string {
	size := len(item.Label)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackShipFromStoreAuditCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ FallbackShipFromStoreAuditRule = (*FallbackShipFromStoreAuditCeilingRangeRule)(nil)

func (f *FallbackShipFromStoreAuditCeilingRangeRule) Check(item *FallbackShipFromStoreAudit) []string {
	value := item.Ceiling
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("ceiling %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

// FallbackShipFromStoreAuditValidator runs every rule of a fallback ship from store audit.
type FallbackShipFromStoreAuditValidator struct {
	Rules []FallbackShipFromStoreAuditRule
}

func (f *FallbackShipFromStoreAuditValidator) Validate(item *FallbackShipFromStoreAudit) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FallbackShipFromStoreAuditValidator) RequireValid(item *FallbackShipFromStoreAudit) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackShipFromStoreAuditValidator) ValidateAll(items []*FallbackShipFromStoreAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackShipFromStoreAuditValidator() *FallbackShipFromStoreAuditValidator {
	return &FallbackShipFromStoreAuditValidator{
		Rules: []FallbackShipFromStoreAuditRule{
			&FallbackShipFromStoreAuditBrandLengthRule{MaxLength: 86400},
			&FallbackShipFromStoreAuditCodePrefixRule{Prefix: "OPS"},
			&FallbackShipFromStoreAuditRequiredStoreIDRule{
				Message: "fallback ship from store audit needs a value",
			},
			&FallbackShipFromStoreAuditLabelLengthRule{MaxLength: 3600},
			&FallbackShipFromStoreAuditCeilingRangeRule{Min: 8.3, Max: 2437.2},
		},
	}
}

// FallbackShipFromStoreAuditStore keeps fallback ship from store audits by code.
type FallbackShipFromStoreAuditStore interface {
	Find(code string) (*FallbackShipFromStoreAudit, bool)
	Save(item *FallbackShipFromStoreAudit)
	Remove(code string) bool
	List() []*FallbackShipFromStoreAudit
}

// MemoryFallbackShipFromStoreAuditStore keeps records in memory, in the order they were first saved.
type MemoryFallbackShipFromStoreAuditStore struct {
	Items map[string]*FallbackShipFromStoreAudit
	Order []string
}

var _ FallbackShipFromStoreAuditStore = (*MemoryFallbackShipFromStoreAuditStore)(nil)

func (m *MemoryFallbackShipFromStoreAuditStore) Find(code string) (*FallbackShipFromStoreAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackShipFromStoreAuditStore) Save(item *FallbackShipFromStoreAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackShipFromStoreAuditStore) Remove(code string) bool {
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

func (m *MemoryFallbackShipFromStoreAuditStore) List() []*FallbackShipFromStoreAudit {
	out := []*FallbackShipFromStoreAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackShipFromStoreAuditStore() FallbackShipFromStoreAuditStore {
	return &MemoryFallbackShipFromStoreAuditStore{
		Items: map[string]*FallbackShipFromStoreAudit{},
		Order: []string{},
	}
}

// CachedFallbackShipFromStoreAuditStore serves reads from a short-lived cache in front of another store.
type CachedFallbackShipFromStoreAuditStore struct {
	Inner  FallbackShipFromStoreAuditStore
	Cache  *cache.TTLCache[*FallbackShipFromStoreAudit]
	Hits   int
	Misses int
}

var _ FallbackShipFromStoreAuditStore = (*CachedFallbackShipFromStoreAuditStore)(nil)

func (c *CachedFallbackShipFromStoreAuditStore) Find(code string) (*FallbackShipFromStoreAudit, bool) {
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

func (c *CachedFallbackShipFromStoreAuditStore) Save(item *FallbackShipFromStoreAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackShipFromStoreAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackShipFromStoreAuditStore) List() []*FallbackShipFromStoreAudit {
	return c.Inner.List()
}

func NewCachedFallbackShipFromStoreAuditStore(inner FallbackShipFromStoreAuditStore, ttl int, clockValue clock.Clock) FallbackShipFromStoreAuditStore {
	return &CachedFallbackShipFromStoreAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackShipFromStoreAudit](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackShipFromStoreAuditQuery selects fallback ship from store audits. Empty fields match all.
type FallbackShipFromStoreAuditQuery struct {
	Region      string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (f *FallbackShipFromStoreAuditQuery) Matches(item *FallbackShipFromStoreAudit) bool {
	if f.Region != "" && text.Normalize(item.Region) != text.Normalize(f.Region) {
		return false
	}
	if item.Discount < f.MinDiscount {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackShipFromStoreAuditQuery) Apply(items []*FallbackShipFromStoreAudit) []*FallbackShipFromStoreAudit {
	matched := collections.Filter(items, func(candidate *FallbackShipFromStoreAudit) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackShipFromStoreAudits(store FallbackShipFromStoreAuditStore, query *FallbackShipFromStoreAuditQuery) []*FallbackShipFromStoreAudit {
	return query.Apply(store.List())
}

// FallbackShipFromStoreAuditAdjuster is one step of the fallback ship from store audit calculation.
type FallbackShipFromStoreAuditAdjuster interface {
	Describe() string
	Adjust(item *FallbackShipFromStoreAudit, value float64) float64
}

type CapFallbackShipFromStoreAuditAdjuster struct {
	Cap float64
}

var _ FallbackShipFromStoreAuditAdjuster = (*CapFallbackShipFromStoreAuditAdjuster)(nil)

func (c *CapFallbackShipFromStoreAuditAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFallbackShipFromStoreAuditAdjuster) Adjust(item *FallbackShipFromStoreAudit, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingFallbackShipFromStoreAuditAdjuster struct {
	Step float64
}

var _ FallbackShipFromStoreAuditAdjuster = (*RoundingFallbackShipFromStoreAuditAdjuster)(nil)

func (r *RoundingFallbackShipFromStoreAuditAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFallbackShipFromStoreAuditAdjuster) Adjust(item *FallbackShipFromStoreAudit, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FallbackShipFromStoreAuditDiscountOffsetAdjuster struct {
	Weight float64
}

var _ FallbackShipFromStoreAuditAdjuster = (*FallbackShipFromStoreAuditDiscountOffsetAdjuster)(nil)

func (f *FallbackShipFromStoreAuditDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", f.Weight)
}

func (f *FallbackShipFromStoreAuditDiscountOffsetAdjuster) Adjust(item *FallbackShipFromStoreAudit, value float64) float64 {
	return value + item.Discount*f.Weight
}

type FlaggedFallbackShipFromStoreAuditAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FallbackShipFromStoreAuditAdjuster = (*FlaggedFallbackShipFromStoreAuditAdjuster)(nil)

func (f *FlaggedFallbackShipFromStoreAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFallbackShipFromStoreAuditAdjuster) Adjust(item *FallbackShipFromStoreAudit, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// FallbackShipFromStoreAuditEngine runs the fallback ship from store audit steps in order and keeps a trace
// of each.
type FallbackShipFromStoreAuditEngine struct {
	Steps   []FallbackShipFromStoreAuditAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackShipFromStoreAuditEngine) Price(item *FallbackShipFromStoreAudit) float64 {
	current := item.ProjectedValue()
	f.Trace = []string{}
	for index := range len(f.Steps) {
		step := f.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			f.Trace = append(f.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < f.Floor {
		return f.Floor
	}
	if current > f.Ceiling {
		return f.Ceiling
	}
	return current
}

func (f *FallbackShipFromStoreAuditEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackShipFromStoreAuditEngine) EvaluateAll(items []*FallbackShipFromStoreAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultFallbackShipFromStoreAuditEngine(flagsValue *flags.Registry) *FallbackShipFromStoreAuditEngine {
	return &FallbackShipFromStoreAuditEngine{
		Steps: []FallbackShipFromStoreAuditAdjuster{
			&CapFallbackShipFromStoreAuditAdjuster{Cap: 12119.0},
			&RoundingFallbackShipFromStoreAuditAdjuster{Step: 0.05},
			&FallbackShipFromStoreAuditDiscountOffsetAdjuster{Weight: 1.84},
			&FlaggedFallbackShipFromStoreAuditAdjuster{
				Flags:   flagsValue,
				Flag:    "fallback-ship-from-store-audit-default",
				Percent: -9.2,
			},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 31987.4,
	}
}

// FallbackShipFromStoreAuditView how screens and exports show a fallback ship from store audit.
type FallbackShipFromStoreAuditView struct {
	CodeText    string
	Label       string
	StoreID     string
	Discount    string
	Brand       string
	Region      string
	Revision    string
	CreatedAt   string
	CeilingText string
	StatusLabel string
}

func ToFallbackShipFromStoreAuditView(item *FallbackShipFromStoreAudit) *FallbackShipFromStoreAuditView {
	return &FallbackShipFromStoreAuditView{
		CodeText:    item.Code,
		Label:       text.Truncate(item.Label, 120),
		StoreID:     item.StoreID,
		Discount:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Brand:       item.Brand,
		Region:      text.Truncate(item.Region, 64),
		Revision:    strconv.Itoa(item.Revision),
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		CeilingText: strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToFallbackShipFromStoreAuditViews(items []*FallbackShipFromStoreAudit) []*FallbackShipFromStoreAuditView {
	views := []*FallbackShipFromStoreAuditView{}
	for _, item := range items {
		views = append(views, ToFallbackShipFromStoreAuditView(item))
	}
	return views
}

func SumFallbackShipFromStoreAuditView(view *FallbackShipFromStoreAuditView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return parsedDiscount + float64(parsedRevision) + float64(parsedCreatedAt), nil
}

func MergeFallbackShipFromStoreAuditLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeFallbackShipFromStoreAuditCode puts a fallback ship from store audit code in its canonical FSFSA-
// form.
func NormalizeFallbackShipFromStoreAuditCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FSFSA-") {
		return clean
	}
	return fmt.Sprintf("FSFSA-%v", strings.ReplaceAll(clean, " ", "-"))
}

func FallbackShipFromStoreAuditSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}
