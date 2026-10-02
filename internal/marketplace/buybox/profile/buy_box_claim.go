package profile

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

// BuyBoxClaimStatus where a buy box claim is in its life cycle.
type BuyBoxClaimStatus string

const (
	BuyBoxClaimStatusNew     BuyBoxClaimStatus = "new"
	BuyBoxClaimStatusQueued  BuyBoxClaimStatus = "queued"
	BuyBoxClaimStatusRunning BuyBoxClaimStatus = "running"
	BuyBoxClaimStatusDone    BuyBoxClaimStatus = "done"
	BuyBoxClaimStatusFailed  BuyBoxClaimStatus = "failed"
)

// BuyBoxClaim is one buy box claim, with what the planners need to act on it.
type BuyBoxClaim struct {
	Code       string
	Label      string
	GraceDays  int
	StartsAt   int
	Amount     float64
	Retries    int
	FloorValue float64
	Name       string
	UnitPrice  float64
	Status     BuyBoxClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BuyBoxClaim) IsTerminal() bool {
	switch b.Status {
	case BuyBoxClaimStatusFailed:
		return true
	}
	return false
}

func (b *BuyBoxClaim) CanMoveTo(next BuyBoxClaimStatus) bool {
	switch b.Status {
	case BuyBoxClaimStatusNew:
		switch next {
		case BuyBoxClaimStatusDone:
			return true
		}
		return false
	case BuyBoxClaimStatusQueued:
		switch next {
		case BuyBoxClaimStatusDone, BuyBoxClaimStatusFailed:
			return true
		}
		return false
	case BuyBoxClaimStatusRunning:
		return next == BuyBoxClaimStatusDone
	case BuyBoxClaimStatusDone:
		switch next {
		case BuyBoxClaimStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (b *BuyBoxClaim) MoveTo(next BuyBoxClaimStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("buy box claim %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.StartsAt = int(time.Now().Unix())
	return nil
}

func (b *BuyBoxClaim) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", b.Code, b.Label)
}

func (b *BuyBoxClaim) EffectiveTotal() float64 {
	return math.Round((float64(b.GraceDays)+float64(b.StartsAt))*100) / 100
}

func (b *BuyBoxClaim) Copy() *BuyBoxClaim {
	return &BuyBoxClaim{
		Code:       b.Code,
		Label:      b.Label,
		GraceDays:  b.GraceDays,
		StartsAt:   b.StartsAt,
		Amount:     b.Amount,
		Retries:    b.Retries,
		FloorValue: b.FloorValue,
		Name:       b.Name,
		UnitPrice:  b.UnitPrice,
		Status:     b.Status,
	}
}

func (b *BuyBoxClaim) GroupKey() string {
	return text.Normalize(b.Label)
}

// NewBuyBoxClaim starts a buy box claim in status new.
func NewBuyBoxClaim(code string, label string) *BuyBoxClaim {
	return &BuyBoxClaim{
		Code:       code,
		Label:      label,
		GraceDays:  0,
		StartsAt:   0,
		Amount:     0.0,
		Retries:    0,
		FloorValue: 0.0,
		Name:       "",
		UnitPrice:  0.0,
		Status:     BuyBoxClaimStatusNew,
	}
}

// BuyBoxClaimStore keeps buy box claims by code.
type BuyBoxClaimStore interface {
	Find(code string) (*BuyBoxClaim, bool)
	Save(item *BuyBoxClaim)
	Remove(code string) bool
	List() []*BuyBoxClaim
}

// MemoryBuyBoxClaimStore keeps records in memory, in the order they were first saved.
type MemoryBuyBoxClaimStore struct {
	Items map[string]*BuyBoxClaim
	Order []string
}

var _ BuyBoxClaimStore = (*MemoryBuyBoxClaimStore)(nil)

func (m *MemoryBuyBoxClaimStore) Find(code string) (*BuyBoxClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBuyBoxClaimStore) Save(item *BuyBoxClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBuyBoxClaimStore) Remove(code string) bool {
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

func (m *MemoryBuyBoxClaimStore) List() []*BuyBoxClaim {
	out := []*BuyBoxClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBuyBoxClaimStore() BuyBoxClaimStore {
	return &MemoryBuyBoxClaimStore{Items: map[string]*BuyBoxClaim{}, Order: []string{}}
}

// CachedBuyBoxClaimStore serves reads from a short-lived cache in front of another store.
type CachedBuyBoxClaimStore struct {
	Inner  BuyBoxClaimStore
	Cache  *cache.TTLCache[*BuyBoxClaim]
	Hits   int
	Misses int
}

var _ BuyBoxClaimStore = (*CachedBuyBoxClaimStore)(nil)

func (c *CachedBuyBoxClaimStore) Find(code string) (*BuyBoxClaim, bool) {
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

func (c *CachedBuyBoxClaimStore) Save(item *BuyBoxClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBuyBoxClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBuyBoxClaimStore) List() []*BuyBoxClaim {
	return c.Inner.List()
}

func NewCachedBuyBoxClaimStore(inner BuyBoxClaimStore, ttl int, clockValue clock.Clock) BuyBoxClaimStore {
	return &CachedBuyBoxClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BuyBoxClaim](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BuyBoxClaimQuery selects buy box claims. Empty fields match all.
type BuyBoxClaimQuery struct {
	Label       string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (b *BuyBoxClaimQuery) Matches(item *BuyBoxClaim) bool {
	if b.Label != "" && text.Normalize(item.Label) != text.Normalize(b.Label) {
		return false
	}
	if item.StartsAt < b.MinStartsAt {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BuyBoxClaimQuery) Apply(items []*BuyBoxClaim) []*BuyBoxClaim {
	matched := collections.Filter(items, func(candidate *BuyBoxClaim) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBuyBoxClaims(store BuyBoxClaimStore, query *BuyBoxClaimQuery) []*BuyBoxClaim {
	return query.Apply(store.List())
}

// BuyBoxClaimFactor is one step of the buy box claim calculation.
type BuyBoxClaimFactor interface {
	Describe() string
	Adjust(item *BuyBoxClaim, value float64) float64
}

type TieredBuyBoxClaimAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BuyBoxClaimFactor = (*TieredBuyBoxClaimAdjuster)(nil)

func (tbbca *TieredBuyBoxClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbbca.Bounds))
}

func (tbbca *TieredBuyBoxClaimAdjuster) Adjust(item *BuyBoxClaim, value float64) float64 {
	for index := range len(tbbca.Bounds) {
		if value <= tbbca.Bounds[index] && index < len(tbbca.Rates) {
			return value * tbbca.Rates[index]
		}
	}
	return value
}

type MinimumBuyBoxClaimAdjuster struct {
	Minimum float64
}

var _ BuyBoxClaimFactor = (*MinimumBuyBoxClaimAdjuster)(nil)

func (m *MinimumBuyBoxClaimAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBuyBoxClaimAdjuster) Adjust(item *BuyBoxClaim, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentBuyBoxClaimAdjuster struct {
	Percent float64
}

var _ BuyBoxClaimFactor = (*PercentBuyBoxClaimAdjuster)(nil)

func (p *PercentBuyBoxClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBuyBoxClaimAdjuster) Adjust(item *BuyBoxClaim, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingBuyBoxClaimAdjuster struct {
	Step float64
}

var _ BuyBoxClaimFactor = (*RoundingBuyBoxClaimAdjuster)(nil)

func (r *RoundingBuyBoxClaimAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBuyBoxClaimAdjuster) Adjust(item *BuyBoxClaim, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedBuyBoxClaimAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ BuyBoxClaimFactor = (*FlaggedBuyBoxClaimAdjuster)(nil)

func (f *FlaggedBuyBoxClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedBuyBoxClaimAdjuster) Adjust(item *BuyBoxClaim, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// BuyBoxClaimEngine runs the buy box claim steps in order and keeps a trace of each.
type BuyBoxClaimEngine struct {
	Steps   []BuyBoxClaimFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BuyBoxClaimEngine) Price(item *BuyBoxClaim) float64 {
	current := item.EffectiveTotal()
	b.Trace = []string{}
	for index := range len(b.Steps) {
		step := b.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			b.Trace = append(b.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < b.Floor {
		return b.Floor
	}
	if current > b.Ceiling {
		return b.Ceiling
	}
	return current
}

func (b *BuyBoxClaimEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BuyBoxClaimEngine) EvaluateAll(items []*BuyBoxClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Price(item)
	}
	return results
}

func DefaultBuyBoxClaimEngine(flagsValue *flags.Registry) *BuyBoxClaimEngine {
	return &BuyBoxClaimEngine{
		Steps: []BuyBoxClaimFactor{
			&TieredBuyBoxClaimAdjuster{
				Bounds: []float64{2038.0, 3721.0, 7965.0},
				Rates:  []float64{1.03, 0.81, 1.03},
			},
			&MinimumBuyBoxClaimAdjuster{Minimum: 21.9},
			&PercentBuyBoxClaimAdjuster{Percent: 22.5},
			&RoundingBuyBoxClaimAdjuster{Step: 5.0},
			&FlaggedBuyBoxClaimAdjuster{Flags: flagsValue, Flag: "buy-box-claim-adaptive", Percent: -7.9},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 39355.8,
	}
}

// BuyBoxClaimView how screens and exports show a buy box claim.
type BuyBoxClaimView struct {
	CodeText      string
	LabelText     string
	GraceDaysText string
	StartsAt      string
	AmountText    string
	RetriesText   string
	FloorValue    string
	NameText      string
	UnitPriceText string
	StatusLabel   string
}

func ToBuyBoxClaimView(item *BuyBoxClaim) *BuyBoxClaimView {
	return &BuyBoxClaimView{
		CodeText:      item.Code,
		LabelText:     item.Label,
		GraceDaysText: strconv.Itoa(item.GraceDays),
		StartsAt:      strconv.Itoa(item.StartsAt),
		AmountText:    strconv.FormatFloat(item.Amount, 'f', 2, 64),
		RetriesText:   strconv.Itoa(item.Retries),
		FloorValue:    strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		NameText:      text.Truncate(item.Name, 80),
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToBuyBoxClaimViews(items []*BuyBoxClaim) []*BuyBoxClaimView {
	views := []*BuyBoxClaimView{}
	for _, item := range items {
		views = append(views, ToBuyBoxClaimView(item))
	}
	return views
}

func SumBuyBoxClaimView(view *BuyBoxClaimView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.AmountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return float64(parsedGraceDays) + float64(parsedStartsAt) + parsedAmount, nil
}

// ClassifyBuyBoxClaim names the band a buy box claim score falls in.
func ClassifyBuyBoxClaim(score float64) string {
	if score < 41.5 {
		return "medium"
	}
	if score < 89.5 {
		return "high"
	}
	if score < 92.5 {
		return "elevated"
	}
	if score < 93.5 {
		return "ok"
	}
	return "minimal"
}

func BuyBoxClaimWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.81
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeBuyBoxClaimCode puts a buy box claim code in its canonical BBC- form.
func NormalizeBuyBoxClaimCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BBC-") {
		return clean
	}
	return fmt.Sprintf("BBC-%v", strings.ReplaceAll(clean, " ", "-"))
}
