package profile

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BuyBoxPreferenceStatus where a buy box preference is in its life cycle.
type BuyBoxPreferenceStatus string

const (
	BuyBoxPreferenceStatusPlanned    BuyBoxPreferenceStatus = "planned"
	BuyBoxPreferenceStatusScheduled  BuyBoxPreferenceStatus = "scheduled"
	BuyBoxPreferenceStatusInProgress BuyBoxPreferenceStatus = "in_progress"
	BuyBoxPreferenceStatusCompleted  BuyBoxPreferenceStatus = "completed"
	BuyBoxPreferenceStatusCancelled  BuyBoxPreferenceStatus = "cancelled"
)

// BuyBoxPreference is the record of a buy box preference and its current status.
type BuyBoxPreference struct {
	Code         string
	Title        string
	ContactEmail string
	ExpiresAt    int
	Discount     float64
	ShelfCode    string
	CreatedAt    int
	Unit         string
	Attempts     int
	WindowDays   int
	Status       BuyBoxPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BuyBoxPreference) IsTerminal() bool {
	switch b.Status {
	case BuyBoxPreferenceStatusCancelled:
		return true
	}
	return false
}

func (b *BuyBoxPreference) CanMoveTo(next BuyBoxPreferenceStatus) bool {
	switch b.Status {
	case BuyBoxPreferenceStatusPlanned:
		return next == BuyBoxPreferenceStatusScheduled || next == BuyBoxPreferenceStatusCancelled
	case BuyBoxPreferenceStatusScheduled:
		switch next {
		case BuyBoxPreferenceStatusInProgress:
			return true
		}
		return false
	case BuyBoxPreferenceStatusInProgress:
		switch next {
		case BuyBoxPreferenceStatusCompleted:
			return true
		}
		return false
	case BuyBoxPreferenceStatusCompleted:
		return next == BuyBoxPreferenceStatusCancelled
	}
	return false
}

func (b *BuyBoxPreference) MoveTo(next BuyBoxPreferenceStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("buy box preference %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (b *BuyBoxPreference) Label() string {
	return fmt.Sprintf("%v [%v]", b.Code, b.Title)
}

func (b *BuyBoxPreference) AdjustedLoad() float64 {
	return math.Round(float64(b.WindowDays)*float64(b.CreatedAt)*100) / 100
}

func (b *BuyBoxPreference) Copy() *BuyBoxPreference {
	return &BuyBoxPreference{
		Code:         b.Code,
		Title:        b.Title,
		ContactEmail: b.ContactEmail,
		ExpiresAt:    b.ExpiresAt,
		Discount:     b.Discount,
		ShelfCode:    b.ShelfCode,
		CreatedAt:    b.CreatedAt,
		Unit:         b.Unit,
		Attempts:     b.Attempts,
		WindowDays:   b.WindowDays,
		Status:       b.Status,
	}
}

func (b *BuyBoxPreference) GroupKey() string {
	return text.Normalize(b.Unit)
}

// NewBuyBoxPreference starts a buy box preference in status planned.
func NewBuyBoxPreference(code string, title string) *BuyBoxPreference {
	return &BuyBoxPreference{
		Code:         code,
		Title:        title,
		ContactEmail: "",
		ExpiresAt:    0,
		Discount:     0.0,
		ShelfCode:    "",
		CreatedAt:    0,
		Unit:         "",
		Attempts:     0,
		WindowDays:   0,
		Status:       BuyBoxPreferenceStatusPlanned,
	}
}

// BuyBoxPreferenceRule is a rule a buy box preference must pass. Check returns its problems, or none.
type BuyBoxPreferenceRule interface {
	Check(item *BuyBoxPreference) []string
}

type BuyBoxPreferenceRequiredTitleRule struct {
	Message string
}

var _ BuyBoxPreferenceRule = (*BuyBoxPreferenceRequiredTitleRule)(nil)

func (b *BuyBoxPreferenceRequiredTitleRule) Check(item *BuyBoxPreference) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BuyBoxPreferenceRequiredCodeRule struct {
	Message string
}

var _ BuyBoxPreferenceRule = (*BuyBoxPreferenceRequiredCodeRule)(nil)

func (b *BuyBoxPreferenceRequiredCodeRule) Check(item *BuyBoxPreference) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BuyBoxPreferenceContactEmailLengthRule struct {
	MaxLength int
}

var _ BuyBoxPreferenceRule = (*BuyBoxPreferenceContactEmailLengthRule)(nil)

func (b *BuyBoxPreferenceContactEmailLengthRule) Check(item *BuyBoxPreference) []string {
	size := len(item.ContactEmail)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BuyBoxPreferenceCodePrefixRule struct {
	Prefix string
}

var _ BuyBoxPreferenceRule = (*BuyBoxPreferenceCodePrefixRule)(nil)

func (b *BuyBoxPreferenceCodePrefixRule) Check(item *BuyBoxPreference) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

// BuyBoxPreferenceValidator runs every rule of a buy box preference.
type BuyBoxPreferenceValidator struct {
	Rules []BuyBoxPreferenceRule
}

func (b *BuyBoxPreferenceValidator) Validate(item *BuyBoxPreference) []string {
	problems := []string{}
	for _, rule := range b.Rules {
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

func (b *BuyBoxPreferenceValidator) RequireValid(item *BuyBoxPreference) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BuyBoxPreferenceValidator) ValidateAll(items []*BuyBoxPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBuyBoxPreferenceValidator() *BuyBoxPreferenceValidator {
	return &BuyBoxPreferenceValidator{
		Rules: []BuyBoxPreferenceRule{
			&BuyBoxPreferenceRequiredTitleRule{Message: "buy box preference needs a value"},
			&BuyBoxPreferenceRequiredCodeRule{Message: "buy box preference needs this field"},
			&BuyBoxPreferenceContactEmailLengthRule{MaxLength: 120},
			&BuyBoxPreferenceCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// BuyBoxPreferenceView how screens and exports show a buy box preference.
type BuyBoxPreferenceView struct {
	Code          string
	TitleText     string
	ContactEmail  string
	ExpiresAtText string
	DiscountText  string
	ShelfCode     string
	CreatedAt     string
	Unit          string
	AttemptsText  string
	WindowDays    string
	StatusLabel   string
}

func ToBuyBoxPreferenceView(item *BuyBoxPreference) *BuyBoxPreferenceView {
	return &BuyBoxPreferenceView{
		Code:          text.Truncate(item.Code, 40),
		TitleText:     item.Title,
		ContactEmail:  text.Truncate(item.ContactEmail, 64),
		ExpiresAtText: strconv.Itoa(item.ExpiresAt),
		DiscountText:  strconv.FormatFloat(item.Discount, 'f', 2, 64),
		ShelfCode:     item.ShelfCode,
		CreatedAt:     strconv.Itoa(item.CreatedAt),
		Unit:          text.Truncate(item.Unit, 120),
		AttemptsText:  strconv.Itoa(item.Attempts),
		WindowDays:    strconv.Itoa(item.WindowDays),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToBuyBoxPreferenceViews(items []*BuyBoxPreference) []*BuyBoxPreferenceView {
	views := []*BuyBoxPreferenceView{}
	for _, item := range items {
		views = append(views, ToBuyBoxPreferenceView(item))
	}
	return views
}

func SumBuyBoxPreferenceView(view *BuyBoxPreferenceView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAtText)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return float64(parsedExpiresAt) + parsedDiscount + float64(parsedCreatedAt), nil
}

// BuyBoxPreferenceReport totals of buy box preferences by unit.
type BuyBoxPreferenceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BuyBoxPreferenceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BuyBoxPreferenceReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"unit", "count", "total", "share"})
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

func BuildBuyBoxPreferenceReport(title string, items []*BuyBoxPreference, clockValue clock.Clock) *BuyBoxPreferenceReport {
	groups := collections.GroupBy(items, func(entry *BuyBoxPreference) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *BuyBoxPreference) float64 { return entry.AdjustedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &BuyBoxPreferenceReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyBuyBoxPreference names the band a buy box preference score falls in.
func ClassifyBuyBoxPreference(score float64) string {
	if score < 6.0 {
		return "minimal"
	}
	if score < 23.2 {
		return "critical"
	}
	if score < 83.5 {
		return "low"
	}
	if score < 95.8 {
		return "ok"
	}
	return "medium"
}

func MergeBuyBoxPreferenceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeBuyBoxPreference runs the default retry policy against a probe that succeeds late.
func ProbeBuyBoxPreference() int {
	policy := retry.DefaultPolicy("buy-box-preference")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func BuyBoxPreferenceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}
