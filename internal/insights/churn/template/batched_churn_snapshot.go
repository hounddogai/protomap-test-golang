package template

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BatchedChurnSnapshotStatus where a batched churn snapshot is in its life cycle.
type BatchedChurnSnapshotStatus string

const (
	BatchedChurnSnapshotStatusNew     BatchedChurnSnapshotStatus = "new"
	BatchedChurnSnapshotStatusQueued  BatchedChurnSnapshotStatus = "queued"
	BatchedChurnSnapshotStatusRunning BatchedChurnSnapshotStatus = "running"
	BatchedChurnSnapshotStatusDone    BatchedChurnSnapshotStatus = "done"
	BatchedChurnSnapshotStatusFailed  BatchedChurnSnapshotStatus = "failed"
)

// BatchedChurnSnapshot is the record of a batched churn snapshot and its current status.
type BatchedChurnSnapshot struct {
	Code         string
	Title        string
	StartsAt     int
	EndsAt       int
	SKU          string
	LeadTimeDays int
	BasketSize   int
	Minimum      float64
	Currency     string
	Attributes   map[string]string
	Country      string
	Status       BatchedChurnSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedChurnSnapshot) IsTerminal() bool {
	switch b.Status {
	case BatchedChurnSnapshotStatusFailed:
		return true
	}
	return false
}

func (b *BatchedChurnSnapshot) CanMoveTo(next BatchedChurnSnapshotStatus) bool {
	switch b.Status {
	case BatchedChurnSnapshotStatusNew:
		return next == BatchedChurnSnapshotStatusQueued || next == BatchedChurnSnapshotStatusRunning
	case BatchedChurnSnapshotStatusQueued:
		return next == BatchedChurnSnapshotStatusRunning || next == BatchedChurnSnapshotStatusFailed
	case BatchedChurnSnapshotStatusRunning:
		switch next {
		case BatchedChurnSnapshotStatusDone, BatchedChurnSnapshotStatusFailed:
			return true
		}
		return false
	case BatchedChurnSnapshotStatusDone:
		switch next {
		case BatchedChurnSnapshotStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (b *BatchedChurnSnapshot) MoveTo(next BatchedChurnSnapshotStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched churn snapshot %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.StartsAt = int(time.Now().Unix())
	return nil
}

func (b *BatchedChurnSnapshot) Label() string {
	return fmt.Sprintf("%v %v", "batched churn snapshot", b.Code)
}

func (b *BatchedChurnSnapshot) Attribute(key string, fallback string) string {
	found, ok := b.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (b *BatchedChurnSnapshot) AdjustedTotal() float64 {
	return math.Round((float64(b.LeadTimeDays)+float64(b.EndsAt))*100) / 100
}

func (b *BatchedChurnSnapshot) Copy() *BatchedChurnSnapshot {
	return &BatchedChurnSnapshot{
		Code:         b.Code,
		Title:        b.Title,
		StartsAt:     b.StartsAt,
		EndsAt:       b.EndsAt,
		SKU:          b.SKU,
		LeadTimeDays: b.LeadTimeDays,
		BasketSize:   b.BasketSize,
		Minimum:      b.Minimum,
		Currency:     b.Currency,
		Attributes:   b.Attributes,
		Country:      b.Country,
		Status:       b.Status,
	}
}

func (b *BatchedChurnSnapshot) GroupKey() string {
	return text.Normalize(b.Country)
}

// NewBatchedChurnSnapshot starts a batched churn snapshot in status new.
func NewBatchedChurnSnapshot(code string, title string) *BatchedChurnSnapshot {
	return &BatchedChurnSnapshot{
		Code:         code,
		Title:        title,
		StartsAt:     0,
		EndsAt:       0,
		SKU:          "",
		LeadTimeDays: 0,
		BasketSize:   0,
		Minimum:      0.0,
		Currency:     "",
		Attributes:   map[string]string{},
		Country:      "",
		Status:       BatchedChurnSnapshotStatusNew,
	}
}

// BatchedChurnSnapshotRule is a rule a batched churn snapshot must pass. Check returns its problems, or none.
type BatchedChurnSnapshotRule interface {
	Check(item *BatchedChurnSnapshot) []string
}

type BatchedChurnSnapshotSKULengthRule struct {
	MaxLength int
}

var _ BatchedChurnSnapshotRule = (*BatchedChurnSnapshotSKULengthRule)(nil)

func (b *BatchedChurnSnapshotSKULengthRule) Check(item *BatchedChurnSnapshot) []string {
	size := len(item.SKU)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedChurnSnapshotLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ BatchedChurnSnapshotRule = (*BatchedChurnSnapshotLeadTimeDaysRangeRule)(nil)

func (b *BatchedChurnSnapshotLeadTimeDaysRangeRule) Check(item *BatchedChurnSnapshot) []string {
	value := item.LeadTimeDays
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("lead time days %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

type BatchedChurnSnapshotBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ BatchedChurnSnapshotRule = (*BatchedChurnSnapshotBasketSizeRangeRule)(nil)

func (b *BatchedChurnSnapshotBasketSizeRangeRule) Check(item *BatchedChurnSnapshot) []string {
	value := item.BasketSize
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("basket size %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("basket size %v is above %v", value, b.Max))
	}
	return problems
}

type BatchedChurnSnapshotRequiredTitleRule struct {
	Message string
}

var _ BatchedChurnSnapshotRule = (*BatchedChurnSnapshotRequiredTitleRule)(nil)

func (b *BatchedChurnSnapshotRequiredTitleRule) Check(item *BatchedChurnSnapshot) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedChurnSnapshotCurrencyLengthRule struct {
	MaxLength int
}

var _ BatchedChurnSnapshotRule = (*BatchedChurnSnapshotCurrencyLengthRule)(nil)

func (b *BatchedChurnSnapshotCurrencyLengthRule) Check(item *BatchedChurnSnapshot) []string {
	size := len(item.Currency)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedChurnSnapshotCodePrefixRule struct {
	Prefix string
}

var _ BatchedChurnSnapshotRule = (*BatchedChurnSnapshotCodePrefixRule)(nil)

func (b *BatchedChurnSnapshotCodePrefixRule) Check(item *BatchedChurnSnapshot) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

// BatchedChurnSnapshotValidator runs every rule of a batched churn snapshot.
type BatchedChurnSnapshotValidator struct {
	Rules []BatchedChurnSnapshotRule
}

func (b *BatchedChurnSnapshotValidator) Validate(item *BatchedChurnSnapshot) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BatchedChurnSnapshotValidator) RequireValid(item *BatchedChurnSnapshot) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedChurnSnapshotValidator) ValidateAll(items []*BatchedChurnSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedChurnSnapshotValidator() *BatchedChurnSnapshotValidator {
	return &BatchedChurnSnapshotValidator{
		Rules: []BatchedChurnSnapshotRule{
			&BatchedChurnSnapshotSKULengthRule{MaxLength: 80},
			&BatchedChurnSnapshotLeadTimeDaysRangeRule{Min: 255, Max: 3600},
			&BatchedChurnSnapshotBasketSizeRangeRule{Min: 32, Max: 3600},
			&BatchedChurnSnapshotRequiredTitleRule{Message: "batched churn snapshot needs a value"},
			&BatchedChurnSnapshotCurrencyLengthRule{MaxLength: 64},
			&BatchedChurnSnapshotCodePrefixRule{Prefix: "X"},
		},
	}
}

// BatchedChurnSnapshotView how screens and exports show a batched churn snapshot.
type BatchedChurnSnapshotView struct {
	Code           string
	Title          string
	StartsAt       string
	EndsAt         string
	SKUText        string
	LeadTimeDays   string
	BasketSizeText string
	MinimumText    string
	CurrencyText   string
	Country        string
	StatusLabel    string
}

func ToBatchedChurnSnapshotView(item *BatchedChurnSnapshot) *BatchedChurnSnapshotView {
	return &BatchedChurnSnapshotView{
		Code:           text.Truncate(item.Code, 40),
		Title:          item.Title,
		StartsAt:       strconv.Itoa(item.StartsAt),
		EndsAt:         strconv.Itoa(item.EndsAt),
		SKUText:        item.SKU,
		LeadTimeDays:   strconv.Itoa(item.LeadTimeDays),
		BasketSizeText: strconv.Itoa(item.BasketSize),
		MinimumText:    strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		CurrencyText:   item.Currency,
		Country:        item.Country,
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToBatchedChurnSnapshotViews(items []*BatchedChurnSnapshot) []*BatchedChurnSnapshotView {
	views := []*BatchedChurnSnapshotView{}
	for _, item := range items {
		views = append(views, ToBatchedChurnSnapshotView(item))
	}
	return views
}

func SumBatchedChurnSnapshotView(view *BatchedChurnSnapshotView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedStartsAt) + float64(parsedEndsAt) + float64(parsedLeadTimeDays), nil
}

// ClassifyBatchedChurnSnapshot names the band a batched churn snapshot score falls in.
func ClassifyBatchedChurnSnapshot(score float64) string {
	if score < 36.8 {
		return "minimal"
	}
	if score < 66.0 {
		return "elevated"
	}
	return "watch"
}

func BatchedChurnSnapshotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

// BatchedChurnSnapshotBudgetFit counts how many amounts fit in a budget of 22474.0, in order.
func BatchedChurnSnapshotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 22474.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
