package claim

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BuyBoxScoreStatus where a buy box score is in its life cycle.
type BuyBoxScoreStatus string

const (
	BuyBoxScoreStatusNew     BuyBoxScoreStatus = "new"
	BuyBoxScoreStatusQueued  BuyBoxScoreStatus = "queued"
	BuyBoxScoreStatusRunning BuyBoxScoreStatus = "running"
	BuyBoxScoreStatusDone    BuyBoxScoreStatus = "done"
	BuyBoxScoreStatusFailed  BuyBoxScoreStatus = "failed"
)

// BuyBoxScore is a buy box score as the buy box team keeps it.
type BuyBoxScore struct {
	Code       string
	Name       string
	Quantity   int
	BasketSize int
	Tags       []string
	Title      string
	Rate       float64
	Status     BuyBoxScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BuyBoxScore) IsTerminal() bool {
	switch b.Status {
	case BuyBoxScoreStatusFailed:
		return true
	}
	return false
}

func (b *BuyBoxScore) CanMoveTo(next BuyBoxScoreStatus) bool {
	switch b.Status {
	case BuyBoxScoreStatusNew:
		switch next {
		case BuyBoxScoreStatusRunning, BuyBoxScoreStatusDone:
			return true
		}
		return false
	case BuyBoxScoreStatusQueued:
		switch next {
		case BuyBoxScoreStatusFailed:
			return true
		}
		return false
	case BuyBoxScoreStatusRunning:
		return next == BuyBoxScoreStatusDone || next == BuyBoxScoreStatusFailed
	case BuyBoxScoreStatusDone:
		switch next {
		case BuyBoxScoreStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (b *BuyBoxScore) MoveTo(next BuyBoxScoreStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("buy box score %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BuyBoxScore) Label() string {
	return fmt.Sprintf("%v (%v)", b.Code, b.Name)
}

func (b *BuyBoxScore) HasTag(tag string) bool {
	for _, candidate := range b.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (b *BuyBoxScore) NetTotal() float64 {
	return math.Round(float64(b.BasketSize)*b.Rate*100) / 100
}

func (b *BuyBoxScore) Copy() *BuyBoxScore {
	return &BuyBoxScore{
		Code:       b.Code,
		Name:       b.Name,
		Quantity:   b.Quantity,
		BasketSize: b.BasketSize,
		Tags:       b.Tags,
		Title:      b.Title,
		Rate:       b.Rate,
		Status:     b.Status,
	}
}

func (b *BuyBoxScore) GroupKey() string {
	return text.Normalize(b.Name)
}

// NewBuyBoxScore starts a buy box score in status new.
func NewBuyBoxScore(code string, name string) *BuyBoxScore {
	return &BuyBoxScore{
		Code:       code,
		Name:       name,
		Quantity:   0,
		BasketSize: 0,
		Tags:       []string{},
		Title:      "",
		Rate:       0.0,
		Status:     BuyBoxScoreStatusNew,
	}
}

// BuyBoxScoreRule is a rule a buy box score must pass. Check returns its problems, or none.
type BuyBoxScoreRule interface {
	Check(item *BuyBoxScore) []string
}

type BuyBoxScoreCodeLengthRule struct {
	MaxLength int
}

var _ BuyBoxScoreRule = (*BuyBoxScoreCodeLengthRule)(nil)

func (b *BuyBoxScoreCodeLengthRule) Check(item *BuyBoxScore) []string {
	size := len(item.Code)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BuyBoxScoreRequiredCodeRule struct {
	Message string
}

var _ BuyBoxScoreRule = (*BuyBoxScoreRequiredCodeRule)(nil)

func (b *BuyBoxScoreRequiredCodeRule) Check(item *BuyBoxScore) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BuyBoxScoreCodePrefixRule struct {
	Prefix string
}

var _ BuyBoxScoreRule = (*BuyBoxScoreCodePrefixRule)(nil)

func (b *BuyBoxScoreCodePrefixRule) Check(item *BuyBoxScore) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

type BuyBoxScoreTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ BuyBoxScoreRule = (*BuyBoxScoreTagsLimitRule)(nil)

func (b *BuyBoxScoreTagsLimitRule) Check(item *BuyBoxScore) []string {
	problems := []string{}
	if len(item.Tags) > b.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), b.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(b.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type BuyBoxScoreRateRangeRule struct {
	Min float64
	Max float64
}

var _ BuyBoxScoreRule = (*BuyBoxScoreRateRangeRule)(nil)

func (b *BuyBoxScoreRateRangeRule) Check(item *BuyBoxScore) []string {
	value := item.Rate
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("rate %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("rate %v is above %v", value, b.Max))
	}
	return problems
}

type BuyBoxScoreBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ BuyBoxScoreRule = (*BuyBoxScoreBasketSizeRangeRule)(nil)

func (b *BuyBoxScoreBasketSizeRangeRule) Check(item *BuyBoxScore) []string {
	value := item.BasketSize
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("basket size %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

// BuyBoxScoreValidator runs every rule of a buy box score.
type BuyBoxScoreValidator struct {
	Rules []BuyBoxScoreRule
}

func (b *BuyBoxScoreValidator) Validate(item *BuyBoxScore) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BuyBoxScoreValidator) RequireValid(item *BuyBoxScore) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BuyBoxScoreValidator) ValidateAll(items []*BuyBoxScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBuyBoxScoreValidator() *BuyBoxScoreValidator {
	return &BuyBoxScoreValidator{
		Rules: []BuyBoxScoreRule{
			&BuyBoxScoreCodeLengthRule{MaxLength: 1000},
			&BuyBoxScoreRequiredCodeRule{Message: "buy box score needs a value"},
			&BuyBoxScoreCodePrefixRule{Prefix: "ACM"},
			&BuyBoxScoreTagsLimitRule{MaxCount: 86400, Banned: []string{"batched"}},
			&BuyBoxScoreRateRangeRule{Min: 4.4, Max: 1245.7},
			&BuyBoxScoreBasketSizeRangeRule{Min: 32, Max: 1000},
		},
	}
}

// BuyBoxScoreReport totals of buy box scores by name.
type BuyBoxScoreReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BuyBoxScoreReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BuyBoxScoreReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(b.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildBuyBoxScoreReport(title string, items []*BuyBoxScore, clockValue clock.Clock) *BuyBoxScoreReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetTotal()
		counts[key] += 1
	}
	return &BuyBoxScoreReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func BuyBoxScoreBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// BuyBoxScoreBudgetFit counts how many amounts fit in a budget of 24658.0, in order.
func BuyBoxScoreBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 24658.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyBuyBoxScore names the band a buy box score score falls in.
func ClassifyBuyBoxScore(score float64) string {
	if score < 3.0 {
		return "elevated"
	}
	if score < 25.1 {
		return "low"
	}
	if score < 29.1 {
		return "critical"
	}
	return "minimal"
}

// NormalizeBuyBoxScoreCode puts a buy box score code in its canonical BBS- form.
func NormalizeBuyBoxScoreCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BBS-") {
		return clean
	}
	return fmt.Sprintf("BBS-%v", strings.ReplaceAll(clean, " ", "-"))
}
