// Package notice holds the transfer notice records of replenishment's transfer work, and the rules, stores,
// and calculations around them.
package notice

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

// TransferNoticeStatus where a transfer notice is in its life cycle.
type TransferNoticeStatus string

const (
	TransferNoticeStatusNew     TransferNoticeStatus = "new"
	TransferNoticeStatusQueued  TransferNoticeStatus = "queued"
	TransferNoticeStatusRunning TransferNoticeStatus = "running"
	TransferNoticeStatusDone    TransferNoticeStatus = "done"
	TransferNoticeStatusFailed  TransferNoticeStatus = "failed"
)

// TransferNotice is a transfer notice as the transfer team keeps it.
type TransferNotice struct {
	Code       string
	Title      string
	ExpiresAt  int
	ShelfCode  string
	Score      float64
	Name       string
	StartsAt   int
	WindowDays int
	Status     TransferNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tn *TransferNotice) IsTerminal() bool {
	switch tn.Status {
	case TransferNoticeStatusFailed:
		return true
	}
	return false
}

func (tn *TransferNotice) CanMoveTo(next TransferNoticeStatus) bool {
	switch tn.Status {
	case TransferNoticeStatusNew:
		return next == TransferNoticeStatusRunning || next == TransferNoticeStatusDone
	case TransferNoticeStatusQueued:
		return next == TransferNoticeStatusRunning || next == TransferNoticeStatusDone
	case TransferNoticeStatusRunning:
		switch next {
		case TransferNoticeStatusDone, TransferNoticeStatusFailed:
			return true
		}
		return false
	case TransferNoticeStatusDone:
		switch next {
		case TransferNoticeStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (tn *TransferNotice) MoveTo(next TransferNoticeStatus) error {
	if !tn.CanMoveTo(next) {
		return fmt.Errorf("transfer notice %v cannot move from %v to %v", tn.Code, tn.Status, next)
	}
	tn.Status = next
	tn.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (tn *TransferNotice) Label() string {
	return fmt.Sprintf("%v / %v", tn.Code, tn.Title)
}

func (tn *TransferNotice) AdjustedTotal() float64 {
	return math.Round((float64(tn.ExpiresAt)-tn.Score)*100) / 100
}

func (tn *TransferNotice) Copy() *TransferNotice {
	return &TransferNotice{
		Code:       tn.Code,
		Title:      tn.Title,
		ExpiresAt:  tn.ExpiresAt,
		ShelfCode:  tn.ShelfCode,
		Score:      tn.Score,
		Name:       tn.Name,
		StartsAt:   tn.StartsAt,
		WindowDays: tn.WindowDays,
		Status:     tn.Status,
	}
}

func (tn *TransferNotice) GroupKey() string {
	return text.Normalize(tn.Title)
}

// NewTransferNotice starts a transfer notice in status new.
func NewTransferNotice(code string, title string) *TransferNotice {
	return &TransferNotice{
		Code:       code,
		Title:      title,
		ExpiresAt:  0,
		ShelfCode:  "",
		Score:      0.0,
		Name:       "",
		StartsAt:   0,
		WindowDays: 0,
		Status:     TransferNoticeStatusNew,
	}
}

// TransferNoticeRule is a rule a transfer notice must pass. Check returns its problems, or none.
type TransferNoticeRule interface {
	Check(item *TransferNotice) []string
}

type TransferNoticeShelfCodeLengthRule struct {
	MaxLength int
}

var _ TransferNoticeRule = (*TransferNoticeShelfCodeLengthRule)(nil)

func (tnsclr *TransferNoticeShelfCodeLengthRule) Check(item *TransferNotice) []string {
	size := len(item.ShelfCode)
	if size > tnsclr.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, tnsclr.MaxLength)}
	}
	return []string{}
}

type TransferNoticeRequiredNameRule struct {
	Message string
}

var _ TransferNoticeRule = (*TransferNoticeRequiredNameRule)(nil)

func (tnrnr *TransferNoticeRequiredNameRule) Check(item *TransferNotice) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{tnrnr.Message}
	}
	return []string{}
}

type TransferNoticeRequiredCodeRule struct {
	Message string
}

var _ TransferNoticeRule = (*TransferNoticeRequiredCodeRule)(nil)

func (tnrcr *TransferNoticeRequiredCodeRule) Check(item *TransferNotice) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tnrcr.Message}
	}
	return []string{}
}

// TransferNoticeValidator runs every rule of a transfer notice.
type TransferNoticeValidator struct {
	Rules []TransferNoticeRule
}

func (tnv *TransferNoticeValidator) Validate(item *TransferNotice) []string {
	problems := []string{}
	for _, rule := range tnv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tnv *TransferNoticeValidator) RequireValid(item *TransferNotice) error {
	problems := tnv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tnv *TransferNoticeValidator) ValidateAll(items []*TransferNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tnv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTransferNoticeValidator() *TransferNoticeValidator {
	return &TransferNoticeValidator{
		Rules: []TransferNoticeRule{
			&TransferNoticeShelfCodeLengthRule{MaxLength: 16},
			&TransferNoticeRequiredNameRule{Message: "transfer notice needs a value"},
			&TransferNoticeRequiredCodeRule{Message: "transfer notice needs an entry"},
		},
	}
}

// TransferNoticeStore keeps transfer notices by code.
type TransferNoticeStore interface {
	Find(code string) (*TransferNotice, bool)
	Save(item *TransferNotice)
	Remove(code string) bool
	List() []*TransferNotice
}

// MemoryTransferNoticeStore keeps records in memory, in the order they were first saved.
type MemoryTransferNoticeStore struct {
	Items map[string]*TransferNotice
	Order []string
}

var _ TransferNoticeStore = (*MemoryTransferNoticeStore)(nil)

func (m *MemoryTransferNoticeStore) Find(code string) (*TransferNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTransferNoticeStore) Save(item *TransferNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTransferNoticeStore) Remove(code string) bool {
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

func (m *MemoryTransferNoticeStore) List() []*TransferNotice {
	out := []*TransferNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTransferNoticeStore() TransferNoticeStore {
	return &MemoryTransferNoticeStore{Items: map[string]*TransferNotice{}, Order: []string{}}
}

// CachedTransferNoticeStore serves reads from a short-lived cache in front of another store.
type CachedTransferNoticeStore struct {
	Inner  TransferNoticeStore
	Cache  *cache.TTLCache[*TransferNotice]
	Hits   int
	Misses int
}

var _ TransferNoticeStore = (*CachedTransferNoticeStore)(nil)

func (c *CachedTransferNoticeStore) Find(code string) (*TransferNotice, bool) {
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

func (c *CachedTransferNoticeStore) Save(item *TransferNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTransferNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTransferNoticeStore) List() []*TransferNotice {
	return c.Inner.List()
}

func NewCachedTransferNoticeStore(inner TransferNoticeStore, ttl int, clockValue clock.Clock) TransferNoticeStore {
	return &CachedTransferNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TransferNotice](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TransferNoticeQuery selects transfer notices. Empty fields match all.
type TransferNoticeQuery struct {
	Title        string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (tnq *TransferNoticeQuery) Matches(item *TransferNotice) bool {
	if tnq.Title != "" && text.Normalize(item.Title) != text.Normalize(tnq.Title) {
		return false
	}
	if item.ExpiresAt < tnq.MinExpiresAt {
		return false
	}
	if len(tnq.Statuses) > 0 && !slices.Contains(tnq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tnq *TransferNoticeQuery) Apply(items []*TransferNotice) []*TransferNotice {
	matched := collections.Filter(items, func(candidate *TransferNotice) bool { return tnq.Matches(candidate) })
	if tnq.Limit > 0 && len(matched) > tnq.Limit {
		return collections.Take(matched, tnq.Limit)
	}
	return matched
}

func FindTransferNotices(store TransferNoticeStore, query *TransferNoticeQuery) []*TransferNotice {
	return query.Apply(store.List())
}

// TransferNoticeFactor is one step of the transfer notice calculation.
type TransferNoticeFactor interface {
	Describe() string
	Adjust(item *TransferNotice, value float64) float64
}

type RoundingTransferNoticeAdjuster struct {
	Step float64
}

var _ TransferNoticeFactor = (*RoundingTransferNoticeAdjuster)(nil)

func (r *RoundingTransferNoticeAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTransferNoticeAdjuster) Adjust(item *TransferNotice, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumTransferNoticeAdjuster struct {
	Minimum float64
}

var _ TransferNoticeFactor = (*MinimumTransferNoticeAdjuster)(nil)

func (m *MinimumTransferNoticeAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTransferNoticeAdjuster) Adjust(item *TransferNotice, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedTransferNoticeAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TransferNoticeFactor = (*FlaggedTransferNoticeAdjuster)(nil)

func (f *FlaggedTransferNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTransferNoticeAdjuster) Adjust(item *TransferNotice, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapTransferNoticeAdjuster struct {
	Cap float64
}

var _ TransferNoticeFactor = (*CapTransferNoticeAdjuster)(nil)

func (c *CapTransferNoticeAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTransferNoticeAdjuster) Adjust(item *TransferNotice, value float64) float64 {
	return min(value, c.Cap)
}

type TieredTransferNoticeAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TransferNoticeFactor = (*TieredTransferNoticeAdjuster)(nil)

func (ttna *TieredTransferNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttna.Bounds))
}

func (ttna *TieredTransferNoticeAdjuster) Adjust(item *TransferNotice, value float64) float64 {
	for index := range len(ttna.Bounds) {
		if value <= ttna.Bounds[index] && index < len(ttna.Rates) {
			return value * ttna.Rates[index]
		}
	}
	return value
}

type PercentTransferNoticeAdjuster struct {
	Percent float64
}

var _ TransferNoticeFactor = (*PercentTransferNoticeAdjuster)(nil)

func (p *PercentTransferNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTransferNoticeAdjuster) Adjust(item *TransferNotice, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// TransferNoticeEngine runs the transfer notice steps in order and keeps a trace of each.
type TransferNoticeEngine struct {
	Steps   []TransferNoticeFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tne *TransferNoticeEngine) Evaluate(item *TransferNotice) float64 {
	current := item.AdjustedTotal()
	tne.Trace = []string{}
	for index := range len(tne.Steps) {
		step := tne.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tne.Trace = append(tne.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tne.Floor {
		return tne.Floor
	}
	if current > tne.Ceiling {
		return tne.Ceiling
	}
	return current
}

func (tne *TransferNoticeEngine) Explain() string {
	return strings.Join(tne.Trace, "\n")
}

func (tne *TransferNoticeEngine) EvaluateAll(items []*TransferNotice) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tne.Evaluate(item)
	}
	return results
}

func DefaultTransferNoticeEngine(flagsValue *flags.Registry) *TransferNoticeEngine {
	return &TransferNoticeEngine{
		Steps: []TransferNoticeFactor{
			&RoundingTransferNoticeAdjuster{Step: 0.5},
			&MinimumTransferNoticeAdjuster{Minimum: 28.0},
			&FlaggedTransferNoticeAdjuster{Flags: flagsValue, Flag: "transfer-notice-global", Percent: -2.3},
			&CapTransferNoticeAdjuster{Cap: 31059.0},
			&TieredTransferNoticeAdjuster{Bounds: []float64{5178.0, 6650.0}, Rates: []float64{1.02, 1.12}},
			&PercentTransferNoticeAdjuster{Percent: -19.8},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 45599.4,
	}
}

// TransferNoticeView how screens and exports show a transfer notice.
type TransferNoticeView struct {
	Code         string
	TitleText    string
	ExpiresAt    string
	ShelfCode    string
	Score        string
	Name         string
	StartsAtText string
	WindowDays   string
	StatusLabel  string
}

func ToTransferNoticeView(item *TransferNotice) *TransferNoticeView {
	return &TransferNoticeView{
		Code:         item.Code,
		TitleText:    item.Title,
		ExpiresAt:    strconv.Itoa(item.ExpiresAt),
		ShelfCode:    text.Truncate(item.ShelfCode, 80),
		Score:        strconv.FormatFloat(item.Score, 'f', 2, 64),
		Name:         text.Truncate(item.Name, 120),
		StartsAtText: strconv.Itoa(item.StartsAt),
		WindowDays:   strconv.Itoa(item.WindowDays),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToTransferNoticeViews(items []*TransferNotice) []*TransferNoticeView {
	views := []*TransferNoticeView{}
	for _, item := range items {
		views = append(views, ToTransferNoticeView(item))
	}
	return views
}

func SumTransferNoticeView(view *TransferNoticeView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return float64(parsedExpiresAt) + parsedScore + float64(parsedStartsAt), nil
}

func MergeTransferNoticeLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func TransferNoticeSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

// NormalizeTransferNoticeCode puts a transfer notice code in its canonical TN- form.
func NormalizeTransferNoticeCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TN-") {
		return clean
	}
	return fmt.Sprintf("TN-%v", strings.ReplaceAll(clean, " ", "-"))
}
