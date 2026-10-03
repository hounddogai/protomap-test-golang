package delistingtier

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

// TieredDelistingClaimStatus where a tiered delisting claim is in its life cycle.
type TieredDelistingClaimStatus string

const (
	TieredDelistingClaimStatusOpen     TieredDelistingClaimStatus = "open"
	TieredDelistingClaimStatusInReview TieredDelistingClaimStatus = "in_review"
	TieredDelistingClaimStatusResolved TieredDelistingClaimStatus = "resolved"
	TieredDelistingClaimStatusReopened TieredDelistingClaimStatus = "reopened"
	TieredDelistingClaimStatusArchived TieredDelistingClaimStatus = "archived"
)

// TieredDelistingClaim is a tiered delisting claim. Its code is unique within a tenant.
type TieredDelistingClaim struct {
	Code     string
	Label    string
	Segment  string
	Phone    string
	Discount float64
	Ratio    float64
	Checksum string
	Pinned   bool
	PackSize int
	Status   TieredDelistingClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tdc *TieredDelistingClaim) IsTerminal() bool {
	switch tdc.Status {
	case TieredDelistingClaimStatusArchived:
		return true
	}
	return false
}

func (tdc *TieredDelistingClaim) CanMoveTo(next TieredDelistingClaimStatus) bool {
	switch tdc.Status {
	case TieredDelistingClaimStatusOpen:
		return next == TieredDelistingClaimStatusInReview || next == TieredDelistingClaimStatusReopened
	case TieredDelistingClaimStatusInReview:
		switch next {
		case TieredDelistingClaimStatusResolved, TieredDelistingClaimStatusArchived:
			return true
		}
		return false
	case TieredDelistingClaimStatusResolved:
		switch next {
		case TieredDelistingClaimStatusReopened, TieredDelistingClaimStatusArchived:
			return true
		}
		return false
	case TieredDelistingClaimStatusReopened:
		return next == TieredDelistingClaimStatusArchived
	}
	return false
}

func (tdc *TieredDelistingClaim) MoveTo(next TieredDelistingClaimStatus) error {
	if !tdc.CanMoveTo(next) {
		return fmt.Errorf("tiered delisting claim %v cannot move from %v to %v", tdc.Code, tdc.Status, next)
	}
	tdc.Status = next
	return nil
}

func (tdc *TieredDelistingClaim) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", tdc.Code, tdc.Label)
}

func (tdc *TieredDelistingClaim) AdjustedVolume() float64 {
	return math.Round(tdc.Discount*tdc.Ratio*100) / 100
}

func (tdc *TieredDelistingClaim) Copy() *TieredDelistingClaim {
	return &TieredDelistingClaim{
		Code:     tdc.Code,
		Label:    tdc.Label,
		Segment:  tdc.Segment,
		Phone:    tdc.Phone,
		Discount: tdc.Discount,
		Ratio:    tdc.Ratio,
		Checksum: tdc.Checksum,
		Pinned:   tdc.Pinned,
		PackSize: tdc.PackSize,
		Status:   tdc.Status,
	}
}

func (tdc *TieredDelistingClaim) GroupKey() string {
	return text.Normalize(tdc.Segment)
}

// NewTieredDelistingClaim starts a tiered delisting claim in status open.
func NewTieredDelistingClaim(code string, label string) *TieredDelistingClaim {
	return &TieredDelistingClaim{
		Code:     code,
		Label:    label,
		Segment:  "",
		Phone:    "",
		Discount: 0.0,
		Ratio:    0.0,
		Checksum: "",
		Pinned:   false,
		PackSize: 0,
		Status:   TieredDelistingClaimStatusOpen,
	}
}

// TieredDelistingClaimRule is a rule a tiered delisting claim must pass. Check returns its problems, or none.
type TieredDelistingClaimRule interface {
	Check(item *TieredDelistingClaim) []string
}

type TieredDelistingClaimRequiredSegmentRule struct {
	Message string
}

var _ TieredDelistingClaimRule = (*TieredDelistingClaimRequiredSegmentRule)(nil)

func (tdcrsr *TieredDelistingClaimRequiredSegmentRule) Check(item *TieredDelistingClaim) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{tdcrsr.Message}
	}
	return []string{}
}

type TieredDelistingClaimRequiredCodeRule struct {
	Message string
}

var _ TieredDelistingClaimRule = (*TieredDelistingClaimRequiredCodeRule)(nil)

func (tdcrcr *TieredDelistingClaimRequiredCodeRule) Check(item *TieredDelistingClaim) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tdcrcr.Message}
	}
	return []string{}
}

type TieredDelistingClaimPhoneLengthRule struct {
	MaxLength int
}

var _ TieredDelistingClaimRule = (*TieredDelistingClaimPhoneLengthRule)(nil)

func (tdcplr *TieredDelistingClaimPhoneLengthRule) Check(item *TieredDelistingClaim) []string {
	size := len(item.Phone)
	if size > tdcplr.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, tdcplr.MaxLength)}
	}
	return []string{}
}

// TieredDelistingClaimValidator runs every rule of a tiered delisting claim.
type TieredDelistingClaimValidator struct {
	Rules []TieredDelistingClaimRule
}

func (tdcv *TieredDelistingClaimValidator) Validate(item *TieredDelistingClaim) []string {
	problems := []string{}
	for _, rule := range tdcv.Rules {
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

func (tdcv *TieredDelistingClaimValidator) RequireValid(item *TieredDelistingClaim) error {
	problems := tdcv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (tdcv *TieredDelistingClaimValidator) ValidateAll(items []*TieredDelistingClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tdcv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredDelistingClaimValidator() *TieredDelistingClaimValidator {
	return &TieredDelistingClaimValidator{
		Rules: []TieredDelistingClaimRule{
			&TieredDelistingClaimRequiredSegmentRule{Message: "tiered delisting claim needs a value"},
			&TieredDelistingClaimRequiredCodeRule{Message: "tiered delisting claim needs this field"},
			&TieredDelistingClaimPhoneLengthRule{MaxLength: 80},
		},
	}
}

// TieredDelistingClaimStore keeps tiered delisting claims by code.
type TieredDelistingClaimStore interface {
	Find(code string) (*TieredDelistingClaim, bool)
	Save(item *TieredDelistingClaim)
	Remove(code string) bool
	List() []*TieredDelistingClaim
}

// MemoryTieredDelistingClaimStore keeps records in memory, in the order they were first saved.
type MemoryTieredDelistingClaimStore struct {
	Items map[string]*TieredDelistingClaim
	Order []string
}

var _ TieredDelistingClaimStore = (*MemoryTieredDelistingClaimStore)(nil)

func (m *MemoryTieredDelistingClaimStore) Find(code string) (*TieredDelistingClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredDelistingClaimStore) Save(item *TieredDelistingClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredDelistingClaimStore) Remove(code string) bool {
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

func (m *MemoryTieredDelistingClaimStore) List() []*TieredDelistingClaim {
	out := []*TieredDelistingClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredDelistingClaimStore() TieredDelistingClaimStore {
	return &MemoryTieredDelistingClaimStore{Items: map[string]*TieredDelistingClaim{}, Order: []string{}}
}

// CachedTieredDelistingClaimStore serves reads from a short-lived cache in front of another store.
type CachedTieredDelistingClaimStore struct {
	Inner  TieredDelistingClaimStore
	Cache  *cache.TTLCache[*TieredDelistingClaim]
	Hits   int
	Misses int
}

var _ TieredDelistingClaimStore = (*CachedTieredDelistingClaimStore)(nil)

func (c *CachedTieredDelistingClaimStore) Find(code string) (*TieredDelistingClaim, bool) {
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

func (c *CachedTieredDelistingClaimStore) Save(item *TieredDelistingClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredDelistingClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredDelistingClaimStore) List() []*TieredDelistingClaim {
	return c.Inner.List()
}

func NewCachedTieredDelistingClaimStore(inner TieredDelistingClaimStore, ttl int, clockValue clock.Clock) TieredDelistingClaimStore {
	return &CachedTieredDelistingClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredDelistingClaim](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredDelistingClaimQuery selects tiered delisting claims. Empty fields match all.
type TieredDelistingClaimQuery struct {
	Segment  string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (tdcq *TieredDelistingClaimQuery) Matches(item *TieredDelistingClaim) bool {
	if tdcq.Segment != "" && text.Normalize(item.Segment) != text.Normalize(tdcq.Segment) {
		return false
	}
	if item.Ratio < tdcq.MinRatio {
		return false
	}
	if len(tdcq.Statuses) > 0 && !slices.Contains(tdcq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tdcq *TieredDelistingClaimQuery) Apply(items []*TieredDelistingClaim) []*TieredDelistingClaim {
	matched := collections.Filter(items, func(candidate *TieredDelistingClaim) bool { return tdcq.Matches(candidate) })
	if tdcq.Limit > 0 && len(matched) > tdcq.Limit {
		return collections.Take(matched, tdcq.Limit)
	}
	return matched
}

func FindTieredDelistingClaims(store TieredDelistingClaimStore, query *TieredDelistingClaimQuery) []*TieredDelistingClaim {
	return query.Apply(store.List())
}

// TieredDelistingClaimAdjuster is one step of the tiered delisting claim calculation.
type TieredDelistingClaimAdjuster interface {
	Describe() string
	Adjust(item *TieredDelistingClaim, value float64) float64
}

type TieredDelistingClaimRatioOffsetAdjuster struct {
	Weight float64
}

var _ TieredDelistingClaimAdjuster = (*TieredDelistingClaimRatioOffsetAdjuster)(nil)

func (tdcroa *TieredDelistingClaimRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", tdcroa.Weight)
}

func (tdcroa *TieredDelistingClaimRatioOffsetAdjuster) Adjust(item *TieredDelistingClaim, value float64) float64 {
	return value + item.Ratio*tdcroa.Weight
}

type MinimumTieredDelistingClaimAdjuster struct {
	Minimum float64
}

var _ TieredDelistingClaimAdjuster = (*MinimumTieredDelistingClaimAdjuster)(nil)

func (m *MinimumTieredDelistingClaimAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTieredDelistingClaimAdjuster) Adjust(item *TieredDelistingClaim, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapTieredDelistingClaimAdjuster struct {
	Cap float64
}

var _ TieredDelistingClaimAdjuster = (*CapTieredDelistingClaimAdjuster)(nil)

func (c *CapTieredDelistingClaimAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTieredDelistingClaimAdjuster) Adjust(item *TieredDelistingClaim, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedTieredDelistingClaimAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TieredDelistingClaimAdjuster = (*FlaggedTieredDelistingClaimAdjuster)(nil)

func (f *FlaggedTieredDelistingClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTieredDelistingClaimAdjuster) Adjust(item *TieredDelistingClaim, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingTieredDelistingClaimAdjuster struct {
	Step float64
}

var _ TieredDelistingClaimAdjuster = (*RoundingTieredDelistingClaimAdjuster)(nil)

func (r *RoundingTieredDelistingClaimAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTieredDelistingClaimAdjuster) Adjust(item *TieredDelistingClaim, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredTieredDelistingClaimAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TieredDelistingClaimAdjuster = (*TieredTieredDelistingClaimAdjuster)(nil)

func (ttdca *TieredTieredDelistingClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttdca.Bounds))
}

func (ttdca *TieredTieredDelistingClaimAdjuster) Adjust(item *TieredDelistingClaim, value float64) float64 {
	for index := range len(ttdca.Bounds) {
		if value <= ttdca.Bounds[index] && index < len(ttdca.Rates) {
			return value * ttdca.Rates[index]
		}
	}
	return value
}

// TieredDelistingClaimEngine runs the tiered delisting claim steps in order and keeps a trace of each.
type TieredDelistingClaimEngine struct {
	Steps   []TieredDelistingClaimAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tdce *TieredDelistingClaimEngine) Evaluate(item *TieredDelistingClaim) float64 {
	current := item.AdjustedVolume()
	tdce.Trace = []string{}
	for index := range len(tdce.Steps) {
		step := tdce.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tdce.Trace = append(tdce.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tdce.Floor {
		return tdce.Floor
	}
	if current > tdce.Ceiling {
		return tdce.Ceiling
	}
	return current
}

func (tdce *TieredDelistingClaimEngine) Explain() string {
	return strings.Join(tdce.Trace, "\n")
}

func (tdce *TieredDelistingClaimEngine) EvaluateAll(items []*TieredDelistingClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tdce.Evaluate(item)
	}
	return results
}

func DefaultTieredDelistingClaimEngine(flagsValue *flags.Registry) *TieredDelistingClaimEngine {
	return &TieredDelistingClaimEngine{
		Steps: []TieredDelistingClaimAdjuster{
			&TieredDelistingClaimRatioOffsetAdjuster{Weight: 1.25},
			&MinimumTieredDelistingClaimAdjuster{Minimum: 2.9},
			&CapTieredDelistingClaimAdjuster{Cap: 16453.0},
			&FlaggedTieredDelistingClaimAdjuster{
				Flags:   flagsValue,
				Flag:    "tiered-delisting-claim-regional",
				Percent: -8.4,
			},
			&RoundingTieredDelistingClaimAdjuster{Step: 1.0},
			&TieredTieredDelistingClaimAdjuster{
				Bounds: []float64{702.0, 2186.0, 4193.0, 9154.0},
				Rates:  []float64{1.07, 0.85, 1.07, 1.1},
			},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 29969.6,
	}
}

// TieredDelistingClaimView how screens and exports show a tiered delisting claim.
type TieredDelistingClaimView struct {
	Code         string
	Label        string
	Segment      string
	PhoneText    string
	DiscountText string
	Ratio        string
	Checksum     string
	Pinned       string
	PackSize     string
	StatusLabel  string
}

func ToTieredDelistingClaimView(item *TieredDelistingClaim) *TieredDelistingClaimView {
	return &TieredDelistingClaimView{
		Code:         item.Code,
		Label:        item.Label,
		Segment:      item.Segment,
		PhoneText:    text.Truncate(item.Phone, 64),
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Checksum:     item.Checksum,
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		PackSize:     strconv.Itoa(item.PackSize),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToTieredDelistingClaimViews(items []*TieredDelistingClaim) []*TieredDelistingClaimView {
	views := []*TieredDelistingClaimView{}
	for _, item := range items {
		views = append(views, ToTieredDelistingClaimView(item))
	}
	return views
}

func SumTieredDelistingClaimView(view *TieredDelistingClaimView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return parsedDiscount + parsedRatio + float64(parsedPackSize), nil
}

// TieredDelistingClaimService moves tiered delisting claims through their life cycle and keeps a journal of
// what it did.
type TieredDelistingClaimService struct {
	Store     TieredDelistingClaimStore
	Validator *TieredDelistingClaimValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TieredDelistingClaimEngine
}

func (tdcs *TieredDelistingClaimService) note(message string) {
	tdcs.Journal = append(tdcs.Journal, fmt.Sprintf("%v %v", tdcs.Clock.Now(), message))
}

func (tdcs *TieredDelistingClaimService) Start(code string) error {
	item, ok := tdcs.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered delisting claim %v not found", code)
	}
	if err := tdcs.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TieredDelistingClaimStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tdcs.Store.Save(item)
	tdcs.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (tdcs *TieredDelistingClaimService) Finish(code string, reason string) error {
	item, ok := tdcs.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered delisting claim %v not found", code)
	}
	if item.IsTerminal() {
		tdcs.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TieredDelistingClaimStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tdcs.Store.Save(item)
	tdcs.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (tdcs *TieredDelistingClaimService) Evaluate(code string) (float64, error) {
	item, ok := tdcs.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("tiered delisting claim %v not found", code)
	}
	result := tdcs.Engine.Evaluate(item)
	tdcs.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (tdcs *TieredDelistingClaimService) Audit(cutoff int) int {
	changed := 0
	for _, item := range tdcs.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := tdcs.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tdcs.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTieredDelistingClaimService(store TieredDelistingClaimStore, clockValue clock.Clock, flagsValue *flags.Registry) *TieredDelistingClaimService {
	return &TieredDelistingClaimService{
		Store:     store,
		Validator: DefaultTieredDelistingClaimValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTieredDelistingClaimEngine(flagsValue),
	}
}

func TieredDelistingClaimBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// NormalizeTieredDelistingClaimCode puts a tiered delisting claim code in its canonical TDC- form.
func NormalizeTieredDelistingClaimCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TDC-") {
		return clean
	}
	return fmt.Sprintf("TDC-%v", strings.ReplaceAll(clean, " ", "-"))
}

// TieredDelistingClaimBudgetFit counts how many amounts fit in a budget of 94788.0, in order.
func TieredDelistingClaimBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 94788.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func TieredDelistingClaimSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}
