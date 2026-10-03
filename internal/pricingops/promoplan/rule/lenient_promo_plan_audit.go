package rule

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

// LenientPromoPlanAuditStatus where a lenient promo plan audit is in its life cycle.
type LenientPromoPlanAuditStatus string

const (
	LenientPromoPlanAuditStatusIdle     LenientPromoPlanAuditStatus = "idle"
	LenientPromoPlanAuditStatusWarming  LenientPromoPlanAuditStatus = "warming"
	LenientPromoPlanAuditStatusReady    LenientPromoPlanAuditStatus = "ready"
	LenientPromoPlanAuditStatusDraining LenientPromoPlanAuditStatus = "draining"
	LenientPromoPlanAuditStatusStopped  LenientPromoPlanAuditStatus = "stopped"
)

// LenientPromoPlanAudit is the record of a lenient promo plan audit and its current status.
type LenientPromoPlanAudit struct {
	Code         string
	Label        string
	MarginRate   float64
	Amount       float64
	EndsAt       int
	ContactEmail string
	PromoCode    string
	StartsAt     int
	Timezone     string
	Status       LenientPromoPlanAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientPromoPlanAudit) IsTerminal() bool {
	switch l.Status {
	case LenientPromoPlanAuditStatusStopped:
		return true
	}
	return false
}

func (l *LenientPromoPlanAudit) CanMoveTo(next LenientPromoPlanAuditStatus) bool {
	switch l.Status {
	case LenientPromoPlanAuditStatusIdle:
		switch next {
		case LenientPromoPlanAuditStatusDraining, LenientPromoPlanAuditStatusStopped:
			return true
		}
		return false
	case LenientPromoPlanAuditStatusWarming:
		switch next {
		case LenientPromoPlanAuditStatusStopped:
			return true
		}
		return false
	case LenientPromoPlanAuditStatusReady:
		return next == LenientPromoPlanAuditStatusDraining || next == LenientPromoPlanAuditStatusStopped
	case LenientPromoPlanAuditStatusDraining:
		return next == LenientPromoPlanAuditStatusStopped
	}
	return false
}

func (l *LenientPromoPlanAudit) MoveTo(next LenientPromoPlanAuditStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient promo plan audit %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.EndsAt = int(time.Now().Unix())
	return nil
}

func (l *LenientPromoPlanAudit) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "lenient promo plan audit", l.Code)
}

func (l *LenientPromoPlanAudit) NetExposure() float64 {
	return math.Round((l.MarginRate-float64(l.StartsAt))*100) / 100
}

func (l *LenientPromoPlanAudit) Copy() *LenientPromoPlanAudit {
	return &LenientPromoPlanAudit{
		Code:         l.Code,
		Label:        l.Label,
		MarginRate:   l.MarginRate,
		Amount:       l.Amount,
		EndsAt:       l.EndsAt,
		ContactEmail: l.ContactEmail,
		PromoCode:    l.PromoCode,
		StartsAt:     l.StartsAt,
		Timezone:     l.Timezone,
		Status:       l.Status,
	}
}

func (l *LenientPromoPlanAudit) GroupKey() string {
	return text.Normalize(l.Label)
}

// NewLenientPromoPlanAudit starts a lenient promo plan audit in status idle.
func NewLenientPromoPlanAudit(code string, label string) *LenientPromoPlanAudit {
	return &LenientPromoPlanAudit{
		Code:         code,
		Label:        label,
		MarginRate:   0.0,
		Amount:       0.0,
		EndsAt:       0,
		ContactEmail: "",
		PromoCode:    "",
		StartsAt:     0,
		Timezone:     "",
		Status:       LenientPromoPlanAuditStatusIdle,
	}
}

// LenientPromoPlanAuditStore keeps lenient promo plan audits by code.
type LenientPromoPlanAuditStore interface {
	Find(code string) (*LenientPromoPlanAudit, bool)
	Save(item *LenientPromoPlanAudit)
	Remove(code string) bool
	List() []*LenientPromoPlanAudit
}

// MemoryLenientPromoPlanAuditStore keeps records in memory, in the order they were first saved.
type MemoryLenientPromoPlanAuditStore struct {
	Items map[string]*LenientPromoPlanAudit
	Order []string
}

var _ LenientPromoPlanAuditStore = (*MemoryLenientPromoPlanAuditStore)(nil)

func (m *MemoryLenientPromoPlanAuditStore) Find(code string) (*LenientPromoPlanAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientPromoPlanAuditStore) Save(item *LenientPromoPlanAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientPromoPlanAuditStore) Remove(code string) bool {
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

func (m *MemoryLenientPromoPlanAuditStore) List() []*LenientPromoPlanAudit {
	out := []*LenientPromoPlanAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientPromoPlanAuditStore() LenientPromoPlanAuditStore {
	return &MemoryLenientPromoPlanAuditStore{Items: map[string]*LenientPromoPlanAudit{}, Order: []string{}}
}

// CachedLenientPromoPlanAuditStore serves reads from a short-lived cache in front of another store.
type CachedLenientPromoPlanAuditStore struct {
	Inner  LenientPromoPlanAuditStore
	Cache  *cache.TTLCache[*LenientPromoPlanAudit]
	Hits   int
	Misses int
}

var _ LenientPromoPlanAuditStore = (*CachedLenientPromoPlanAuditStore)(nil)

func (c *CachedLenientPromoPlanAuditStore) Find(code string) (*LenientPromoPlanAudit, bool) {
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

func (c *CachedLenientPromoPlanAuditStore) Save(item *LenientPromoPlanAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientPromoPlanAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientPromoPlanAuditStore) List() []*LenientPromoPlanAudit {
	return c.Inner.List()
}

func NewCachedLenientPromoPlanAuditStore(inner LenientPromoPlanAuditStore, ttl int, clockValue clock.Clock) LenientPromoPlanAuditStore {
	return &CachedLenientPromoPlanAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientPromoPlanAudit](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientPromoPlanAuditQuery selects lenient promo plan audits. Empty fields match all.
type LenientPromoPlanAuditQuery struct {
	Label     string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (l *LenientPromoPlanAuditQuery) Matches(item *LenientPromoPlanAudit) bool {
	if l.Label != "" && text.Normalize(item.Label) != text.Normalize(l.Label) {
		return false
	}
	if item.EndsAt < l.MinEndsAt {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientPromoPlanAuditQuery) Apply(items []*LenientPromoPlanAudit) []*LenientPromoPlanAudit {
	matched := collections.Filter(items, func(candidate *LenientPromoPlanAudit) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientPromoPlanAudits(store LenientPromoPlanAuditStore, query *LenientPromoPlanAuditQuery) []*LenientPromoPlanAudit {
	return query.Apply(store.List())
}

// LenientPromoPlanAuditFactor is one step of the lenient promo plan audit calculation.
type LenientPromoPlanAuditFactor interface {
	Describe() string
	Adjust(item *LenientPromoPlanAudit, value float64) float64
}

type RoundingLenientPromoPlanAuditAdjuster struct {
	Step float64
}

var _ LenientPromoPlanAuditFactor = (*RoundingLenientPromoPlanAuditAdjuster)(nil)

func (r *RoundingLenientPromoPlanAuditAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLenientPromoPlanAuditAdjuster) Adjust(item *LenientPromoPlanAudit, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentLenientPromoPlanAuditAdjuster struct {
	Percent float64
}

var _ LenientPromoPlanAuditFactor = (*PercentLenientPromoPlanAuditAdjuster)(nil)

func (p *PercentLenientPromoPlanAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLenientPromoPlanAuditAdjuster) Adjust(item *LenientPromoPlanAudit, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredLenientPromoPlanAuditAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LenientPromoPlanAuditFactor = (*TieredLenientPromoPlanAuditAdjuster)(nil)

func (tlppaa *TieredLenientPromoPlanAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlppaa.Bounds))
}

func (tlppaa *TieredLenientPromoPlanAuditAdjuster) Adjust(item *LenientPromoPlanAudit, value float64) float64 {
	for index := range len(tlppaa.Bounds) {
		if value <= tlppaa.Bounds[index] && index < len(tlppaa.Rates) {
			return value * tlppaa.Rates[index]
		}
	}
	return value
}

type FlaggedLenientPromoPlanAuditAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LenientPromoPlanAuditFactor = (*FlaggedLenientPromoPlanAuditAdjuster)(nil)

func (f *FlaggedLenientPromoPlanAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLenientPromoPlanAuditAdjuster) Adjust(item *LenientPromoPlanAudit, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapLenientPromoPlanAuditAdjuster struct {
	Cap float64
}

var _ LenientPromoPlanAuditFactor = (*CapLenientPromoPlanAuditAdjuster)(nil)

func (c *CapLenientPromoPlanAuditAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLenientPromoPlanAuditAdjuster) Adjust(item *LenientPromoPlanAudit, value float64) float64 {
	return min(value, c.Cap)
}

// LenientPromoPlanAuditEngine runs the lenient promo plan audit steps in order and keeps a trace of each.
type LenientPromoPlanAuditEngine struct {
	Steps   []LenientPromoPlanAuditFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LenientPromoPlanAuditEngine) Compute(item *LenientPromoPlanAudit) float64 {
	current := item.NetExposure()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *LenientPromoPlanAuditEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LenientPromoPlanAuditEngine) EvaluateAll(items []*LenientPromoPlanAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Compute(item)
	}
	return results
}

func DefaultLenientPromoPlanAuditEngine(flagsValue *flags.Registry) *LenientPromoPlanAuditEngine {
	return &LenientPromoPlanAuditEngine{
		Steps: []LenientPromoPlanAuditFactor{
			&RoundingLenientPromoPlanAuditAdjuster{Step: 1.0},
			&PercentLenientPromoPlanAuditAdjuster{Percent: 20.0},
			&TieredLenientPromoPlanAuditAdjuster{
				Bounds: []float64{7167.0, 8196.0},
				Rates:  []float64{1.11, 0.81},
			},
			&FlaggedLenientPromoPlanAuditAdjuster{
				Flags:   flagsValue,
				Flag:    "lenient-promo-plan-audit-tiered",
				Percent: -1.4,
			},
			&CapLenientPromoPlanAuditAdjuster{Cap: 24855.0},
		},
		Trace:   []string{},
		Floor:   1.6,
		Ceiling: 78968.8,
	}
}

// LenientPromoPlanAuditView how screens and exports show a lenient promo plan audit.
type LenientPromoPlanAuditView struct {
	Code          string
	Label         string
	MarginRate    string
	Amount        string
	EndsAtText    string
	ContactEmail  string
	PromoCodeText string
	StartsAt      string
	Timezone      string
	StatusLabel   string
}

func ToLenientPromoPlanAuditView(item *LenientPromoPlanAudit) *LenientPromoPlanAuditView {
	return &LenientPromoPlanAuditView{
		Code:          item.Code,
		Label:         item.Label,
		MarginRate:    strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Amount:        strconv.FormatFloat(item.Amount, 'f', 2, 64),
		EndsAtText:    strconv.Itoa(item.EndsAt),
		ContactEmail:  item.ContactEmail,
		PromoCodeText: item.PromoCode,
		StartsAt:      strconv.Itoa(item.StartsAt),
		Timezone:      item.Timezone,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToLenientPromoPlanAuditViews(items []*LenientPromoPlanAudit) []*LenientPromoPlanAuditView {
	views := []*LenientPromoPlanAuditView{}
	for _, item := range items {
		views = append(views, ToLenientPromoPlanAuditView(item))
	}
	return views
}

func SumLenientPromoPlanAuditView(view *LenientPromoPlanAuditView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return parsedMarginRate + parsedAmount + float64(parsedEndsAt), nil
}

// LenientPromoPlanAuditBudgetFit counts how many amounts fit in a budget of 67462.0, in order.
func LenientPromoPlanAuditBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 67462.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeLenientPromoPlanAuditCode puts a lenient promo plan audit code in its canonical LPPA- form.
func NormalizeLenientPromoPlanAuditCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LPPA-") {
		return clean
	}
	return fmt.Sprintf("LPPA-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeLenientPromoPlanAuditLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func LenientPromoPlanAuditBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
