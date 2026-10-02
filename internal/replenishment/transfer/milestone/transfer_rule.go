package milestone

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TransferRuleStatus where a transfer rule is in its life cycle.
type TransferRuleStatus string

const (
	TransferRuleStatusRequested TransferRuleStatus = "requested"
	TransferRuleStatusGranted   TransferRuleStatus = "granted"
	TransferRuleStatusRevoked   TransferRuleStatus = "revoked"
	TransferRuleStatusExpired   TransferRuleStatus = "expired"
)

// TransferRule is a transfer rule as the transfer team keeps it.
type TransferRule struct {
	Code       string
	Name       string
	ListPrice  float64
	StartsAt   int
	Phone      string
	MarginRate float64
	Ratio      float64
	Budget     float64
	Status     TransferRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tr *TransferRule) IsTerminal() bool {
	switch tr.Status {
	case TransferRuleStatusExpired:
		return true
	}
	return false
}

func (tr *TransferRule) CanMoveTo(next TransferRuleStatus) bool {
	switch tr.Status {
	case TransferRuleStatusRequested:
		switch next {
		case TransferRuleStatusGranted:
			return true
		}
		return false
	case TransferRuleStatusGranted:
		switch next {
		case TransferRuleStatusRevoked:
			return true
		}
		return false
	case TransferRuleStatusRevoked:
		return next == TransferRuleStatusExpired
	}
	return false
}

func (tr *TransferRule) MoveTo(next TransferRuleStatus) error {
	if !tr.CanMoveTo(next) {
		return fmt.Errorf("transfer rule %v cannot move from %v to %v", tr.Code, tr.Status, next)
	}
	tr.Status = next
	tr.StartsAt = int(time.Now().Unix())
	return nil
}

func (tr *TransferRule) Label() string {
	return fmt.Sprintf("%v %v", "transfer rule", tr.Code)
}

func (tr *TransferRule) WeightedExposure() float64 {
	return math.Round((tr.Ratio-float64(tr.StartsAt))*100) / 100
}

func (tr *TransferRule) Copy() *TransferRule {
	return &TransferRule{
		Code:       tr.Code,
		Name:       tr.Name,
		ListPrice:  tr.ListPrice,
		StartsAt:   tr.StartsAt,
		Phone:      tr.Phone,
		MarginRate: tr.MarginRate,
		Ratio:      tr.Ratio,
		Budget:     tr.Budget,
		Status:     tr.Status,
	}
}

func (tr *TransferRule) GroupKey() string {
	return text.Normalize(tr.Name)
}

// NewTransferRule starts a transfer rule in status requested.
func NewTransferRule(code string, name string) *TransferRule {
	return &TransferRule{
		Code:       code,
		Name:       name,
		ListPrice:  0.0,
		StartsAt:   0,
		Phone:      "",
		MarginRate: 0.0,
		Ratio:      0.0,
		Budget:     0.0,
		Status:     TransferRuleStatusRequested,
	}
}

// TransferRuleRule is a rule a transfer rule must pass. Check returns its problems, or none.
type TransferRuleRule interface {
	Check(item *TransferRule) []string
}

type TransferRulePhoneLengthRule struct {
	MaxLength int
}

var _ TransferRuleRule = (*TransferRulePhoneLengthRule)(nil)

func (trplr *TransferRulePhoneLengthRule) Check(item *TransferRule) []string {
	size := len(item.Phone)
	if size > trplr.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, trplr.MaxLength)}
	}
	return []string{}
}

type TransferRuleStartsAtRangeRule struct {
	Min int
	Max int
}

var _ TransferRuleRule = (*TransferRuleStartsAtRangeRule)(nil)

func (trsarr *TransferRuleStartsAtRangeRule) Check(item *TransferRule) []string {
	value := item.StartsAt
	problems := []string{}
	if value < trsarr.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, trsarr.Min))
	}
	if value > trsarr.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, trsarr.Max))
	}
	return problems
}

type TransferRuleRequiredPhoneRule struct {
	Message string
}

var _ TransferRuleRule = (*TransferRuleRequiredPhoneRule)(nil)

func (trrpr *TransferRuleRequiredPhoneRule) Check(item *TransferRule) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{trrpr.Message}
	}
	return []string{}
}

// TransferRuleValidator runs every rule of a transfer rule.
type TransferRuleValidator struct {
	Rules []TransferRuleRule
}

func (trv *TransferRuleValidator) Validate(item *TransferRule) []string {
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

func (trv *TransferRuleValidator) RequireValid(item *TransferRule) error {
	problems := trv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (trv *TransferRuleValidator) ValidateAll(items []*TransferRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := trv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTransferRuleValidator() *TransferRuleValidator {
	return &TransferRuleValidator{
		Rules: []TransferRuleRule{
			&TransferRulePhoneLengthRule{MaxLength: 255},
			&TransferRuleStartsAtRangeRule{Min: 16, Max: 16},
			&TransferRuleRequiredPhoneRule{Message: "transfer rule needs an entry"},
		},
	}
}

// TransferRuleReport totals of transfer rules by name.
type TransferRuleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (trr *TransferRuleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(trr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return trr.Totals[key] })
	return collections.Take(ranked, count)
}

func (trr *TransferRuleReport) Render() string {
	tableValue := table.NewTable(trr.Title, []string{"name", "count", "total", "share"})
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

func BuildTransferRuleReport(title string, items []*TransferRule, clockValue clock.Clock) *TransferRuleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedExposure()
		counts[key] += 1
	}
	return &TransferRuleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeTransferRuleCode puts a transfer rule code in its canonical TR- form.
func NormalizeTransferRuleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TR-") {
		return clean
	}
	return fmt.Sprintf("TR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyTransferRule names the band a transfer rule score falls in.
func ClassifyTransferRule(score float64) string {
	if score < 43.7 {
		return "medium"
	}
	if score < 47.2 {
		return "watch"
	}
	if score < 74.9 {
		return "high"
	}
	if score < 83.5 {
		return "minimal"
	}
	return "low"
}

func TransferRuleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}
