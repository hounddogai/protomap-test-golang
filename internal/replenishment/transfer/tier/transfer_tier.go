// Package tier holds the transfer tier records of replenishment's transfer work, and the rules, stores, and
// calculations around them.
package tier

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TransferTierStatus where a transfer tier is in its life cycle.
type TransferTierStatus string

const (
	TransferTierStatusProposed  TransferTierStatus = "proposed"
	TransferTierStatusApproved  TransferTierStatus = "approved"
	TransferTierStatusRejected  TransferTierStatus = "rejected"
	TransferTierStatusWithdrawn TransferTierStatus = "withdrawn"
)

// TransferTier is the record of a transfer tier and its current status.
type TransferTier struct {
	Code      string
	Name      string
	Locale    string
	BatchSize int
	Reviewer  string
	Status    TransferTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tt *TransferTier) IsTerminal() bool {
	switch tt.Status {
	case TransferTierStatusWithdrawn:
		return true
	}
	return false
}

func (tt *TransferTier) CanMoveTo(next TransferTierStatus) bool {
	switch tt.Status {
	case TransferTierStatusProposed:
		switch next {
		case TransferTierStatusRejected:
			return true
		}
		return false
	case TransferTierStatusApproved:
		return next == TransferTierStatusRejected || next == TransferTierStatusWithdrawn
	case TransferTierStatusRejected:
		return next == TransferTierStatusWithdrawn
	}
	return false
}

func (tt *TransferTier) MoveTo(next TransferTierStatus) error {
	if !tt.CanMoveTo(next) {
		return fmt.Errorf("transfer tier %v cannot move from %v to %v", tt.Code, tt.Status, next)
	}
	tt.Status = next
	return nil
}

func (tt *TransferTier) Label() string {
	return fmt.Sprintf("%v %v", "transfer tier", tt.Code)
}

func (tt *TransferTier) MeasuredValue() float64 {
	return float64(tt.BatchSize)
}

func (tt *TransferTier) Copy() *TransferTier {
	return &TransferTier{
		Code:      tt.Code,
		Name:      tt.Name,
		Locale:    tt.Locale,
		BatchSize: tt.BatchSize,
		Reviewer:  tt.Reviewer,
		Status:    tt.Status,
	}
}

func (tt *TransferTier) GroupKey() string {
	return text.Normalize(tt.Locale)
}

// NewTransferTier starts a transfer tier in status proposed.
func NewTransferTier(code string, name string) *TransferTier {
	return &TransferTier{
		Code:      code,
		Name:      name,
		Locale:    "",
		BatchSize: 0,
		Reviewer:  "",
		Status:    TransferTierStatusProposed,
	}
}

// TransferTierRule is a rule a transfer tier must pass. Check returns its problems, or none.
type TransferTierRule interface {
	Check(item *TransferTier) []string
}

type TransferTierReviewerLengthRule struct {
	MaxLength int
}

var _ TransferTierRule = (*TransferTierReviewerLengthRule)(nil)

func (ttrlr *TransferTierReviewerLengthRule) Check(item *TransferTier) []string {
	size := len(item.Reviewer)
	if size > ttrlr.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, ttrlr.MaxLength)}
	}
	return []string{}
}

type TransferTierNameLengthRule struct {
	MaxLength int
}

var _ TransferTierRule = (*TransferTierNameLengthRule)(nil)

func (ttnlr *TransferTierNameLengthRule) Check(item *TransferTier) []string {
	size := len(item.Name)
	if size > ttnlr.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, ttnlr.MaxLength)}
	}
	return []string{}
}

type TransferTierAllowedCodeRule struct {
	Allowed []string
}

var _ TransferTierRule = (*TransferTierAllowedCodeRule)(nil)

func (ttacr *TransferTierAllowedCodeRule) Check(item *TransferTier) []string {
	if len(ttacr.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(ttacr.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is below minimum", item.Code)}
	}
	return []string{}
}

type TransferTierRequiredLocaleRule struct {
	Message string
}

var _ TransferTierRule = (*TransferTierRequiredLocaleRule)(nil)

func (ttrlr *TransferTierRequiredLocaleRule) Check(item *TransferTier) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{ttrlr.Message}
	}
	return []string{}
}

// TransferTierValidator runs every rule of a transfer tier.
type TransferTierValidator struct {
	Rules []TransferTierRule
}

func (ttv *TransferTierValidator) Validate(item *TransferTier) []string {
	problems := []string{}
	for _, rule := range ttv.Rules {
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

func (ttv *TransferTierValidator) RequireValid(item *TransferTier) error {
	problems := ttv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (ttv *TransferTierValidator) ValidateAll(items []*TransferTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := ttv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTransferTierValidator() *TransferTierValidator {
	return &TransferTierValidator{
		Rules: []TransferTierRule{
			&TransferTierReviewerLengthRule{MaxLength: 32},
			&TransferTierNameLengthRule{MaxLength: 255},
			&TransferTierAllowedCodeRule{Allowed: []string{}},
			&TransferTierRequiredLocaleRule{Message: "transfer tier needs a value"},
		},
	}
}

// TransferTierStore keeps transfer tiers by code.
type TransferTierStore interface {
	Find(code string) (*TransferTier, bool)
	Save(item *TransferTier)
	Remove(code string) bool
	List() []*TransferTier
}

// MemoryTransferTierStore keeps records in memory, in the order they were first saved.
type MemoryTransferTierStore struct {
	Items map[string]*TransferTier
	Order []string
}

var _ TransferTierStore = (*MemoryTransferTierStore)(nil)

func (m *MemoryTransferTierStore) Find(code string) (*TransferTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTransferTierStore) Save(item *TransferTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTransferTierStore) Remove(code string) bool {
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

func (m *MemoryTransferTierStore) List() []*TransferTier {
	out := []*TransferTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTransferTierStore() TransferTierStore {
	return &MemoryTransferTierStore{Items: map[string]*TransferTier{}, Order: []string{}}
}

// CachedTransferTierStore serves reads from a short-lived cache in front of another store.
type CachedTransferTierStore struct {
	Inner  TransferTierStore
	Cache  *cache.TTLCache[*TransferTier]
	Hits   int
	Misses int
}

var _ TransferTierStore = (*CachedTransferTierStore)(nil)

func (c *CachedTransferTierStore) Find(code string) (*TransferTier, bool) {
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

func (c *CachedTransferTierStore) Save(item *TransferTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTransferTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTransferTierStore) List() []*TransferTier {
	return c.Inner.List()
}

func NewCachedTransferTierStore(inner TransferTierStore, ttl int, clockValue clock.Clock) TransferTierStore {
	return &CachedTransferTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TransferTier](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TransferTierQuery selects transfer tiers. Empty fields match all.
type TransferTierQuery struct {
	Locale       string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (ttq *TransferTierQuery) Matches(item *TransferTier) bool {
	if ttq.Locale != "" && text.Normalize(item.Locale) != text.Normalize(ttq.Locale) {
		return false
	}
	if item.BatchSize < ttq.MinBatchSize {
		return false
	}
	if len(ttq.Statuses) > 0 && !slices.Contains(ttq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (ttq *TransferTierQuery) Apply(items []*TransferTier) []*TransferTier {
	matched := collections.Filter(items, func(candidate *TransferTier) bool { return ttq.Matches(candidate) })
	if ttq.Limit > 0 && len(matched) > ttq.Limit {
		return collections.Take(matched, ttq.Limit)
	}
	return matched
}

func FindTransferTiers(store TransferTierStore, query *TransferTierQuery) []*TransferTier {
	return query.Apply(store.List())
}

// TransferTierModifier is one step of the transfer tier calculation.
type TransferTierModifier interface {
	Describe() string
	Adjust(item *TransferTier, value float64) float64
}

type LocaleTransferTierAdjuster struct {
	Factors map[string]float64
}

var _ TransferTierModifier = (*LocaleTransferTierAdjuster)(nil)

func (l *LocaleTransferTierAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleTransferTierAdjuster) Adjust(item *TransferTier, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TransferTierBatchSizeOffsetAdjuster struct {
	Weight float64
}

var _ TransferTierModifier = (*TransferTierBatchSizeOffsetAdjuster)(nil)

func (ttbsoa *TransferTierBatchSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus batch size times %v", ttbsoa.Weight)
}

func (ttbsoa *TransferTierBatchSizeOffsetAdjuster) Adjust(item *TransferTier, value float64) float64 {
	return value + float64(item.BatchSize)*ttbsoa.Weight
}

type MinimumTransferTierAdjuster struct {
	Minimum float64
}

var _ TransferTierModifier = (*MinimumTransferTierAdjuster)(nil)

func (m *MinimumTransferTierAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTransferTierAdjuster) Adjust(item *TransferTier, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingTransferTierAdjuster struct {
	Step float64
}

var _ TransferTierModifier = (*RoundingTransferTierAdjuster)(nil)

func (r *RoundingTransferTierAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTransferTierAdjuster) Adjust(item *TransferTier, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapTransferTierAdjuster struct {
	Cap float64
}

var _ TransferTierModifier = (*CapTransferTierAdjuster)(nil)

func (c *CapTransferTierAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTransferTierAdjuster) Adjust(item *TransferTier, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedTransferTierAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TransferTierModifier = (*FlaggedTransferTierAdjuster)(nil)

func (f *FlaggedTransferTierAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTransferTierAdjuster) Adjust(item *TransferTier, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// TransferTierEngine runs the transfer tier steps in order and keeps a trace of each.
type TransferTierEngine struct {
	Steps   []TransferTierModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tte *TransferTierEngine) Run(item *TransferTier) float64 {
	current := item.MeasuredValue()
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

func (tte *TransferTierEngine) Explain() string {
	return strings.Join(tte.Trace, "\n")
}

func (tte *TransferTierEngine) EvaluateAll(items []*TransferTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tte.Run(item)
	}
	return results
}

func DefaultTransferTierEngine(flagsValue *flags.Registry) *TransferTierEngine {
	return &TransferTierEngine{
		Steps: []TransferTierModifier{
			&LocaleTransferTierAdjuster{
				Factors: map[string]float64{"east": 1.35, "central": 0.83, "west": 1.37},
			},
			&TransferTierBatchSizeOffsetAdjuster{Weight: 0.71},
			&MinimumTransferTierAdjuster{Minimum: 14.9},
			&RoundingTransferTierAdjuster{Step: 0.1},
			&CapTransferTierAdjuster{Cap: 49747.0},
			&FlaggedTransferTierAdjuster{Flags: flagsValue, Flag: "transfer-tier-scheduled", Percent: 1.7},
		},
		Trace:   []string{},
		Floor:   0.0,
		Ceiling: 35377.1,
	}
}

// TransferTierReport totals of transfer tiers by locale.
type TransferTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (ttr *TransferTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(ttr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return ttr.Totals[key] })
	return collections.Take(ranked, count)
}

func (ttr *TransferTierReport) Render() string {
	tableValue := table.NewTable(ttr.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(ttr.Totals)) {
		total := ttr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(ttr.Totals)) {
		total := ttr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(ttr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTransferTierReport(title string, items []*TransferTier, clockValue clock.Clock) *TransferTierReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &TransferTierReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// TransferTierWorkflow moves transfer tiers through their life cycle and keeps a journal of what it did.
type TransferTierWorkflow struct {
	Store     TransferTierStore
	Validator *TransferTierValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TransferTierEngine
}

func (ttw *TransferTierWorkflow) note(message string) {
	ttw.Journal = append(ttw.Journal, fmt.Sprintf("%v %v", ttw.Clock.Now(), message))
}

func (ttw *TransferTierWorkflow) Submit(code string) error {
	item, ok := ttw.Store.Find(code)
	if !ok {
		return fmt.Errorf("transfer tier %v not found", code)
	}
	if err := ttw.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TransferTierStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	ttw.Store.Save(item)
	ttw.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (ttw *TransferTierWorkflow) Finish(code string, reason string) error {
	item, ok := ttw.Store.Find(code)
	if !ok {
		return fmt.Errorf("transfer tier %v not found", code)
	}
	if item.IsTerminal() {
		ttw.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TransferTierStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	ttw.Store.Save(item)
	ttw.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (ttw *TransferTierWorkflow) Quote(code string) (float64, error) {
	item, ok := ttw.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("transfer tier %v not found", code)
	}
	result := ttw.Engine.Run(item)
	ttw.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (ttw *TransferTierWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range ttw.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := ttw.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		ttw.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTransferTierWorkflow(store TransferTierStore, clockValue clock.Clock, flagsValue *flags.Registry) *TransferTierWorkflow {
	return &TransferTierWorkflow{
		Store:     store,
		Validator: DefaultTransferTierValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTransferTierEngine(flagsValue),
	}
}

func MergeTransferTierLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyTransferTier names the band a transfer tier score falls in.
func ClassifyTransferTier(score float64) string {
	if score < 37.2 {
		return "elevated"
	}
	if score < 43.6 {
		return "high"
	}
	if score < 65.8 {
		return "medium"
	}
	return "watch"
}

// ProbeTransferTier runs the default retry policy against a probe that succeeds late.
func ProbeTransferTier() int {
	policy := retry.DefaultPolicy("transfer-tier")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
