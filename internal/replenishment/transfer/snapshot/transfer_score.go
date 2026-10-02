package snapshot

import (
	"fmt"
	"maps"
	"math"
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

// TransferScoreStatus where a transfer score is in its life cycle.
type TransferScoreStatus string

const (
	TransferScoreStatusProposed  TransferScoreStatus = "proposed"
	TransferScoreStatusApproved  TransferScoreStatus = "approved"
	TransferScoreStatusRejected  TransferScoreStatus = "rejected"
	TransferScoreStatusWithdrawn TransferScoreStatus = "withdrawn"
)

// TransferScore is the record of a transfer score and its current status.
type TransferScore struct {
	Code         string
	Title        string
	DiscountRate float64
	StoreID      string
	ContactEmail string
	Status       TransferScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (ts *TransferScore) IsTerminal() bool {
	switch ts.Status {
	case TransferScoreStatusWithdrawn:
		return true
	}
	return false
}

func (ts *TransferScore) CanMoveTo(next TransferScoreStatus) bool {
	switch ts.Status {
	case TransferScoreStatusProposed:
		switch next {
		case TransferScoreStatusWithdrawn:
			return true
		}
		return false
	case TransferScoreStatusApproved:
		switch next {
		case TransferScoreStatusWithdrawn:
			return true
		}
		return false
	case TransferScoreStatusRejected:
		switch next {
		case TransferScoreStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (ts *TransferScore) MoveTo(next TransferScoreStatus) error {
	if !ts.CanMoveTo(next) {
		return fmt.Errorf("transfer score %v cannot move from %v to %v", ts.Code, ts.Status, next)
	}
	ts.Status = next
	return nil
}

func (ts *TransferScore) Label() string {
	return fmt.Sprintf("%v [%v]", ts.Code, ts.Title)
}

func (ts *TransferScore) MeasuredValue() float64 {
	return ts.DiscountRate
}

func (ts *TransferScore) Copy() *TransferScore {
	return &TransferScore{
		Code:         ts.Code,
		Title:        ts.Title,
		DiscountRate: ts.DiscountRate,
		StoreID:      ts.StoreID,
		ContactEmail: ts.ContactEmail,
		Status:       ts.Status,
	}
}

func (ts *TransferScore) GroupKey() string {
	return text.Normalize(ts.Title)
}

// NewTransferScore starts a transfer score in status proposed.
func NewTransferScore(code string, title string) *TransferScore {
	return &TransferScore{
		Code:         code,
		Title:        title,
		DiscountRate: 0.0,
		StoreID:      "",
		ContactEmail: "",
		Status:       TransferScoreStatusProposed,
	}
}

// TransferScoreRule is a rule a transfer score must pass. Check returns its problems, or none.
type TransferScoreRule interface {
	Check(item *TransferScore) []string
}

type TransferScoreAllowedTitleRule struct {
	Allowed []string
}

var _ TransferScoreRule = (*TransferScoreAllowedTitleRule)(nil)

func (tsatr *TransferScoreAllowedTitleRule) Check(item *TransferScore) []string {
	if len(tsatr.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(tsatr.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is missing", item.Title)}
	}
	return []string{}
}

type TransferScoreTitleLengthRule struct {
	MaxLength int
}

var _ TransferScoreRule = (*TransferScoreTitleLengthRule)(nil)

func (tstlr *TransferScoreTitleLengthRule) Check(item *TransferScore) []string {
	size := len(item.Title)
	if size > tstlr.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, tstlr.MaxLength)}
	}
	return []string{}
}

type TransferScoreCodePrefixRule struct {
	Prefix string
}

var _ TransferScoreRule = (*TransferScoreCodePrefixRule)(nil)

func (tscpr *TransferScoreCodePrefixRule) Check(item *TransferScore) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(tscpr.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", tscpr.Prefix)}
	}
	return []string{}
}

type TransferScoreRequiredTitleRule struct {
	Message string
}

var _ TransferScoreRule = (*TransferScoreRequiredTitleRule)(nil)

func (tsrtr *TransferScoreRequiredTitleRule) Check(item *TransferScore) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{tsrtr.Message}
	}
	return []string{}
}

type TransferScoreCodeLengthRule struct {
	MaxLength int
}

var _ TransferScoreRule = (*TransferScoreCodeLengthRule)(nil)

func (tsclr *TransferScoreCodeLengthRule) Check(item *TransferScore) []string {
	size := len(item.Code)
	if size > tsclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, tsclr.MaxLength)}
	}
	return []string{}
}

type TransferScoreRequiredCodeRule struct {
	Message string
}

var _ TransferScoreRule = (*TransferScoreRequiredCodeRule)(nil)

func (tsrcr *TransferScoreRequiredCodeRule) Check(item *TransferScore) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tsrcr.Message}
	}
	return []string{}
}

// TransferScoreValidator runs every rule of a transfer score.
type TransferScoreValidator struct {
	Rules []TransferScoreRule
}

func (tsv *TransferScoreValidator) Validate(item *TransferScore) []string {
	problems := []string{}
	for _, rule := range tsv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tsv *TransferScoreValidator) RequireValid(item *TransferScore) error {
	problems := tsv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tsv *TransferScoreValidator) ValidateAll(items []*TransferScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tsv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTransferScoreValidator() *TransferScoreValidator {
	return &TransferScoreValidator{
		Rules: []TransferScoreRule{
			&TransferScoreAllowedTitleRule{Allowed: []string{}},
			&TransferScoreTitleLengthRule{MaxLength: 255},
			&TransferScoreCodePrefixRule{Prefix: "ACM"},
			&TransferScoreRequiredTitleRule{Message: "transfer score needs a value"},
			&TransferScoreCodeLengthRule{MaxLength: 32},
			&TransferScoreRequiredCodeRule{Message: "transfer score needs this field"},
		},
	}
}

// TransferScoreStore keeps transfer scores by code.
type TransferScoreStore interface {
	Find(code string) (*TransferScore, bool)
	Save(item *TransferScore)
	Remove(code string) bool
	List() []*TransferScore
}

// MemoryTransferScoreStore keeps records in memory, in the order they were first saved.
type MemoryTransferScoreStore struct {
	Items map[string]*TransferScore
	Order []string
}

var _ TransferScoreStore = (*MemoryTransferScoreStore)(nil)

func (m *MemoryTransferScoreStore) Find(code string) (*TransferScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTransferScoreStore) Save(item *TransferScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTransferScoreStore) Remove(code string) bool {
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

func (m *MemoryTransferScoreStore) List() []*TransferScore {
	out := []*TransferScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTransferScoreStore() TransferScoreStore {
	return &MemoryTransferScoreStore{Items: map[string]*TransferScore{}, Order: []string{}}
}

// CachedTransferScoreStore serves reads from a short-lived cache in front of another store.
type CachedTransferScoreStore struct {
	Inner  TransferScoreStore
	Cache  *cache.TTLCache[*TransferScore]
	Hits   int
	Misses int
}

var _ TransferScoreStore = (*CachedTransferScoreStore)(nil)

func (c *CachedTransferScoreStore) Find(code string) (*TransferScore, bool) {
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

func (c *CachedTransferScoreStore) Save(item *TransferScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTransferScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTransferScoreStore) List() []*TransferScore {
	return c.Inner.List()
}

func NewCachedTransferScoreStore(inner TransferScoreStore, ttl int, clockValue clock.Clock) TransferScoreStore {
	return &CachedTransferScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TransferScore](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TransferScoreQuery selects transfer scores. Empty fields match all.
type TransferScoreQuery struct {
	Title           string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (tsq *TransferScoreQuery) Matches(item *TransferScore) bool {
	if tsq.Title != "" && text.Normalize(item.Title) != text.Normalize(tsq.Title) {
		return false
	}
	if item.DiscountRate < tsq.MinDiscountRate {
		return false
	}
	if len(tsq.Statuses) > 0 && !slices.Contains(tsq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tsq *TransferScoreQuery) Apply(items []*TransferScore) []*TransferScore {
	matched := collections.Filter(items, func(candidate *TransferScore) bool { return tsq.Matches(candidate) })
	if tsq.Limit > 0 && len(matched) > tsq.Limit {
		return collections.Take(matched, tsq.Limit)
	}
	return matched
}

func FindTransferScores(store TransferScoreStore, query *TransferScoreQuery) []*TransferScore {
	return query.Apply(store.List())
}

// TransferScoreModifier is one step of the transfer score calculation.
type TransferScoreModifier interface {
	Describe() string
	Adjust(item *TransferScore, value float64) float64
}

type FlaggedTransferScoreAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TransferScoreModifier = (*FlaggedTransferScoreAdjuster)(nil)

func (f *FlaggedTransferScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTransferScoreAdjuster) Adjust(item *TransferScore, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TitleTransferScoreAdjuster struct {
	Factors map[string]float64
}

var _ TransferScoreModifier = (*TitleTransferScoreAdjuster)(nil)

func (ttsa *TitleTransferScoreAdjuster) Describe() string {
	return "by title"
}

func (ttsa *TitleTransferScoreAdjuster) Adjust(item *TransferScore, value float64) float64 {
	factor, ok := ttsa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentTransferScoreAdjuster struct {
	Percent float64
}

var _ TransferScoreModifier = (*PercentTransferScoreAdjuster)(nil)

func (p *PercentTransferScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTransferScoreAdjuster) Adjust(item *TransferScore, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// TransferScoreEngine runs the transfer score steps in order and keeps a trace of each.
type TransferScoreEngine struct {
	Steps   []TransferScoreModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tse *TransferScoreEngine) Run(item *TransferScore) float64 {
	current := item.MeasuredValue()
	tse.Trace = []string{}
	for _, step := range tse.Steps {
		next := step.Adjust(item, current)
		tse.Trace = append(tse.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tse.Floor, tse.Ceiling)
}

func (tse *TransferScoreEngine) Explain() string {
	return strings.Join(tse.Trace, "\n")
}

func (tse *TransferScoreEngine) EvaluateAll(items []*TransferScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tse.Run(item)
	}
	return results
}

func DefaultTransferScoreEngine(flagsValue *flags.Registry) *TransferScoreEngine {
	return &TransferScoreEngine{
		Steps: []TransferScoreModifier{
			&FlaggedTransferScoreAdjuster{Flags: flagsValue, Flag: "transfer-score-pending", Percent: 6.6},
			&TitleTransferScoreAdjuster{Factors: map[string]float64{"south": 1.38, "east": 0.75}},
			&PercentTransferScoreAdjuster{Percent: -8.6},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 6210.5,
	}
}

// TransferScoreReport totals of transfer scores by title.
type TransferScoreReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tsr *TransferScoreReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tsr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tsr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tsr *TransferScoreReport) Render() string {
	tableValue := table.NewTable(tsr.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tsr.Totals)) {
		total := tsr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tsr.Totals)) {
		total := tsr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tsr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTransferScoreReport(title string, items []*TransferScore, clockValue clock.Clock) *TransferScoreReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &TransferScoreReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func TransferScoreWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.39
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeTransferScore runs the default retry policy against a probe that succeeds late.
func ProbeTransferScore() int {
	policy := retry.DefaultPolicy("transfer-score")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
