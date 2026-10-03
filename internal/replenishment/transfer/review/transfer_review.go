// Package review holds the transfer review records of replenishment's transfer work, and the rules, stores,
// and calculations around them.
package review

import (
	"fmt"
	"maps"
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TransferReviewStatus where a transfer review is in its life cycle.
type TransferReviewStatus string

const (
	TransferReviewStatusDraft     TransferReviewStatus = "draft"
	TransferReviewStatusPending   TransferReviewStatus = "pending"
	TransferReviewStatusActive    TransferReviewStatus = "active"
	TransferReviewStatusSuspended TransferReviewStatus = "suspended"
	TransferReviewStatusClosed    TransferReviewStatus = "closed"
)

// TransferReview is a transfer review. Its code is unique within a tenant.
type TransferReview struct {
	Code            string
	Label           string
	Amount          float64
	Approved        bool
	PromoCode       string
	DurationMinutes int
	FloorValue      float64
	Attributes      map[string]string
	Region          string
	MarginRate      float64
	EndsAt          int
	Status          TransferReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tr *TransferReview) IsTerminal() bool {
	switch tr.Status {
	case TransferReviewStatusClosed:
		return true
	}
	return false
}

func (tr *TransferReview) CanMoveTo(next TransferReviewStatus) bool {
	switch tr.Status {
	case TransferReviewStatusDraft:
		switch next {
		case TransferReviewStatusSuspended:
			return true
		}
		return false
	case TransferReviewStatusPending:
		switch next {
		case TransferReviewStatusActive:
			return true
		}
		return false
	case TransferReviewStatusActive:
		switch next {
		case TransferReviewStatusSuspended, TransferReviewStatusClosed:
			return true
		}
		return false
	case TransferReviewStatusSuspended:
		return next == TransferReviewStatusClosed
	}
	return false
}

func (tr *TransferReview) MoveTo(next TransferReviewStatus) error {
	if !tr.CanMoveTo(next) {
		return fmt.Errorf("transfer review %v cannot move from %v to %v", tr.Code, tr.Status, next)
	}
	tr.Status = next
	tr.EndsAt = int(time.Now().Unix())
	return nil
}

func (tr *TransferReview) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", tr.Code, tr.Label)
}

func (tr *TransferReview) Attribute(key string, fallback string) string {
	found, ok := tr.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (tr *TransferReview) WeightedVolume() float64 {
	return math.Round((tr.Amount-float64(tr.DurationMinutes))*100) / 100
}

func (tr *TransferReview) Copy() *TransferReview {
	return &TransferReview{
		Code:            tr.Code,
		Label:           tr.Label,
		Amount:          tr.Amount,
		Approved:        tr.Approved,
		PromoCode:       tr.PromoCode,
		DurationMinutes: tr.DurationMinutes,
		FloorValue:      tr.FloorValue,
		Attributes:      tr.Attributes,
		Region:          tr.Region,
		MarginRate:      tr.MarginRate,
		EndsAt:          tr.EndsAt,
		Status:          tr.Status,
	}
}

func (tr *TransferReview) GroupKey() string {
	return text.Normalize(tr.Region)
}

// NewTransferReview starts a transfer review in status draft.
func NewTransferReview(code string, label string) *TransferReview {
	return &TransferReview{
		Code:            code,
		Label:           label,
		Amount:          0.0,
		Approved:        false,
		PromoCode:       "",
		DurationMinutes: 0,
		FloorValue:      0.0,
		Attributes:      map[string]string{},
		Region:          "",
		MarginRate:      0.0,
		EndsAt:          0,
		Status:          TransferReviewStatusDraft,
	}
}

// TransferReviewRule is a rule a transfer review must pass. Check returns its problems, or none.
type TransferReviewRule interface {
	Check(item *TransferReview) []string
}

type TransferReviewAllowedLabelRule struct {
	Allowed []string
}

var _ TransferReviewRule = (*TransferReviewAllowedLabelRule)(nil)

func (tralr *TransferReviewAllowedLabelRule) Check(item *TransferReview) []string {
	if len(tralr.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(tralr.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is missing", item.Label)}
	}
	return []string{}
}

type TransferReviewApprovedGuardRule struct {
	Limit float64
}

var _ TransferReviewRule = (*TransferReviewApprovedGuardRule)(nil)

func (tragr *TransferReviewApprovedGuardRule) Check(item *TransferReview) []string {
	if item.Approved && item.Amount > tragr.Limit {
		return []string{fmt.Sprintf("amount %v exceeds %v while approved", item.Amount, tragr.Limit)}
	}
	return []string{}
}

type TransferReviewRegionLengthRule struct {
	MaxLength int
}

var _ TransferReviewRule = (*TransferReviewRegionLengthRule)(nil)

func (trrlr *TransferReviewRegionLengthRule) Check(item *TransferReview) []string {
	size := len(item.Region)
	if size > trrlr.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, trrlr.MaxLength)}
	}
	return []string{}
}

// TransferReviewValidator runs every rule of a transfer review.
type TransferReviewValidator struct {
	Rules []TransferReviewRule
}

func (trv *TransferReviewValidator) Validate(item *TransferReview) []string {
	problems := []string{}
	for _, rule := range trv.Rules {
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

func (trv *TransferReviewValidator) RequireValid(item *TransferReview) error {
	problems := trv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (trv *TransferReviewValidator) ValidateAll(items []*TransferReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := trv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTransferReviewValidator() *TransferReviewValidator {
	return &TransferReviewValidator{
		Rules: []TransferReviewRule{
			&TransferReviewAllowedLabelRule{Allowed: []string{}},
			&TransferReviewApprovedGuardRule{Limit: 3.2},
			&TransferReviewRegionLengthRule{MaxLength: 64},
		},
	}
}

// TransferReviewStore keeps transfer reviews by code.
type TransferReviewStore interface {
	Find(code string) (*TransferReview, bool)
	Save(item *TransferReview)
	Remove(code string) bool
	List() []*TransferReview
}

// MemoryTransferReviewStore keeps records in memory, in the order they were first saved.
type MemoryTransferReviewStore struct {
	Items map[string]*TransferReview
	Order []string
}

var _ TransferReviewStore = (*MemoryTransferReviewStore)(nil)

func (m *MemoryTransferReviewStore) Find(code string) (*TransferReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTransferReviewStore) Save(item *TransferReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTransferReviewStore) Remove(code string) bool {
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

func (m *MemoryTransferReviewStore) List() []*TransferReview {
	out := []*TransferReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTransferReviewStore() TransferReviewStore {
	return &MemoryTransferReviewStore{Items: map[string]*TransferReview{}, Order: []string{}}
}

// CachedTransferReviewStore serves reads from a short-lived cache in front of another store.
type CachedTransferReviewStore struct {
	Inner  TransferReviewStore
	Cache  *cache.TTLCache[*TransferReview]
	Hits   int
	Misses int
}

var _ TransferReviewStore = (*CachedTransferReviewStore)(nil)

func (c *CachedTransferReviewStore) Find(code string) (*TransferReview, bool) {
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

func (c *CachedTransferReviewStore) Save(item *TransferReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTransferReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTransferReviewStore) List() []*TransferReview {
	return c.Inner.List()
}

func NewCachedTransferReviewStore(inner TransferReviewStore, ttl int, clockValue clock.Clock) TransferReviewStore {
	return &CachedTransferReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TransferReview](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TransferReviewQuery selects transfer reviews. Empty fields match all.
type TransferReviewQuery struct {
	Region             string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (trq *TransferReviewQuery) Matches(item *TransferReview) bool {
	if trq.Region != "" && text.Normalize(item.Region) != text.Normalize(trq.Region) {
		return false
	}
	if item.DurationMinutes < trq.MinDurationMinutes {
		return false
	}
	if len(trq.Statuses) > 0 && !slices.Contains(trq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (trq *TransferReviewQuery) Apply(items []*TransferReview) []*TransferReview {
	matched := collections.Filter(items, func(candidate *TransferReview) bool { return trq.Matches(candidate) })
	if trq.Limit > 0 && len(matched) > trq.Limit {
		return collections.Take(matched, trq.Limit)
	}
	return matched
}

func FindTransferReviews(store TransferReviewStore, query *TransferReviewQuery) []*TransferReview {
	return query.Apply(store.List())
}

// TransferReviewStep is one step of the transfer review calculation.
type TransferReviewStep interface {
	Describe() string
	Adjust(item *TransferReview, value float64) float64
}

type TransferReviewFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ TransferReviewStep = (*TransferReviewFloorValueOffsetAdjuster)(nil)

func (trfvoa *TransferReviewFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", trfvoa.Weight)
}

func (trfvoa *TransferReviewFloorValueOffsetAdjuster) Adjust(item *TransferReview, value float64) float64 {
	return value + item.FloorValue*trfvoa.Weight
}

type CapTransferReviewAdjuster struct {
	Cap float64
}

var _ TransferReviewStep = (*CapTransferReviewAdjuster)(nil)

func (c *CapTransferReviewAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTransferReviewAdjuster) Adjust(item *TransferReview, value float64) float64 {
	return min(value, c.Cap)
}

type RegionTransferReviewAdjuster struct {
	Factors map[string]float64
}

var _ TransferReviewStep = (*RegionTransferReviewAdjuster)(nil)

func (r *RegionTransferReviewAdjuster) Describe() string {
	return "by region"
}

func (r *RegionTransferReviewAdjuster) Adjust(item *TransferReview, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedTransferReviewAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TransferReviewStep = (*FlaggedTransferReviewAdjuster)(nil)

func (f *FlaggedTransferReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTransferReviewAdjuster) Adjust(item *TransferReview, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumTransferReviewAdjuster struct {
	Minimum float64
}

var _ TransferReviewStep = (*MinimumTransferReviewAdjuster)(nil)

func (m *MinimumTransferReviewAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTransferReviewAdjuster) Adjust(item *TransferReview, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// TransferReviewEngine runs the transfer review steps in order and keeps a trace of each.
type TransferReviewEngine struct {
	Steps   []TransferReviewStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tre *TransferReviewEngine) Evaluate(item *TransferReview) float64 {
	current := item.WeightedVolume()
	tre.Trace = []string{}
	for _, step := range tre.Steps {
		next := step.Adjust(item, current)
		tre.Trace = append(tre.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tre.Floor, tre.Ceiling)
}

func (tre *TransferReviewEngine) Explain() string {
	return strings.Join(tre.Trace, "\n")
}

func (tre *TransferReviewEngine) EvaluateAll(items []*TransferReview) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tre.Evaluate(item)
	}
	return results
}

func DefaultTransferReviewEngine(flagsValue *flags.Registry) *TransferReviewEngine {
	return &TransferReviewEngine{
		Steps: []TransferReviewStep{
			&TransferReviewFloorValueOffsetAdjuster{Weight: 0.06},
			&CapTransferReviewAdjuster{Cap: 34431.0},
			&RegionTransferReviewAdjuster{
				Factors: map[string]float64{"north": 1.01, "retail": 0.94, "online": 0.73},
			},
			&FlaggedTransferReviewAdjuster{Flags: flagsValue, Flag: "transfer-review-pending", Percent: 8.6},
			&MinimumTransferReviewAdjuster{Minimum: 16.9},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 16160.6,
	}
}

// TransferReviewView how screens and exports show a transfer review.
type TransferReviewView struct {
	CodeText            string
	Label               string
	Amount              string
	Approved            string
	PromoCode           string
	DurationMinutesText string
	FloorValue          string
	Region              string
	MarginRateText      string
	EndsAt              string
	StatusLabel         string
}

func ToTransferReviewView(item *TransferReview) *TransferReviewView {
	return &TransferReviewView{
		CodeText:            item.Code,
		Label:               item.Label,
		Amount:              strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Approved:            fmt.Sprintf("%v", item.Approved),
		PromoCode:           item.PromoCode,
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		FloorValue:          strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Region:              item.Region,
		MarginRateText:      strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		EndsAt:              strconv.Itoa(item.EndsAt),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToTransferReviewViews(items []*TransferReview) []*TransferReviewView {
	views := []*TransferReviewView{}
	for _, item := range items {
		views = append(views, ToTransferReviewView(item))
	}
	return views
}

func SumTransferReviewView(view *TransferReviewView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return parsedAmount + float64(parsedDurationMinutes) + parsedFloorValue, nil
}

// TransferReviewReport totals of transfer reviews by region.
type TransferReviewReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (trr *TransferReviewReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(trr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return trr.Totals[key] })
	return collections.Take(ranked, count)
}

func (trr *TransferReviewReport) Render() string {
	tableValue := table.NewTable(trr.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(trr.Totals)) {
		total := trr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(trr.Totals)) {
		total := trr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(trr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTransferReviewReport(title string, items []*TransferReview, clockValue clock.Clock) *TransferReviewReport {
	groups := collections.GroupBy(items, func(entry *TransferReview) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TransferReview) float64 { return entry.WeightedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &TransferReviewReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// TransferReviewService moves transfer reviews through their life cycle and keeps a journal of what it did.
type TransferReviewService struct {
	Store     TransferReviewStore
	Validator *TransferReviewValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TransferReviewEngine
}

func (trs *TransferReviewService) note(message string) {
	trs.Journal = append(trs.Journal, fmt.Sprintf("%v %v", trs.Clock.Now(), message))
}

func (trs *TransferReviewService) Start(code string) error {
	item, ok := trs.Store.Find(code)
	if !ok {
		return fmt.Errorf("transfer review %v not found", code)
	}
	if err := trs.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TransferReviewStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	trs.Store.Save(item)
	trs.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (trs *TransferReviewService) Finish(code string, reason string) error {
	item, ok := trs.Store.Find(code)
	if !ok {
		return fmt.Errorf("transfer review %v not found", code)
	}
	if item.IsTerminal() {
		trs.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TransferReviewStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	trs.Store.Save(item)
	trs.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (trs *TransferReviewService) Quote(code string) (float64, error) {
	item, ok := trs.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("transfer review %v not found", code)
	}
	result := trs.Engine.Evaluate(item)
	trs.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (trs *TransferReviewService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range trs.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := trs.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		trs.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTransferReviewService(store TransferReviewStore, clockValue clock.Clock, flagsValue *flags.Registry) *TransferReviewService {
	return &TransferReviewService{
		Store:     store,
		Validator: DefaultTransferReviewValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTransferReviewEngine(flagsValue),
	}
}

// TransferReviewBudgetFit counts how many amounts fit in a budget of 32642.0, in order.
func TransferReviewBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 32642.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeTransferReviewCode puts a transfer review code in its canonical TR- form.
func NormalizeTransferReviewCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TR-") {
		return clean
	}
	return fmt.Sprintf("TR-%v", strings.ReplaceAll(clean, " ", "-"))
}
