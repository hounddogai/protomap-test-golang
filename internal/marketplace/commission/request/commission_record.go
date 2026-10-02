package request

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CommissionRecordStatus where a commission record is in its life cycle.
type CommissionRecordStatus string

const (
	CommissionRecordStatusIdle     CommissionRecordStatus = "idle"
	CommissionRecordStatusWarming  CommissionRecordStatus = "warming"
	CommissionRecordStatusReady    CommissionRecordStatus = "ready"
	CommissionRecordStatusDraining CommissionRecordStatus = "draining"
	CommissionRecordStatusStopped  CommissionRecordStatus = "stopped"
)

// CommissionRecord is one commission record, with what the planners need to act on it.
type CommissionRecord struct {
	Code       string
	Name       string
	BasketSize int
	GraceDays  int
	BatchSize  int
	Status     CommissionRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CommissionRecord) IsTerminal() bool {
	switch c.Status {
	case CommissionRecordStatusStopped:
		return true
	}
	return false
}

func (c *CommissionRecord) CanMoveTo(next CommissionRecordStatus) bool {
	switch c.Status {
	case CommissionRecordStatusIdle:
		switch next {
		case CommissionRecordStatusWarming:
			return true
		}
		return false
	case CommissionRecordStatusWarming:
		switch next {
		case CommissionRecordStatusReady, CommissionRecordStatusDraining:
			return true
		}
		return false
	case CommissionRecordStatusReady:
		switch next {
		case CommissionRecordStatusDraining, CommissionRecordStatusStopped:
			return true
		}
		return false
	case CommissionRecordStatusDraining:
		switch next {
		case CommissionRecordStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (c *CommissionRecord) MoveTo(next CommissionRecordStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("commission record %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CommissionRecord) Label() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Name)
}

func (c *CommissionRecord) AdjustedLoad() float64 {
	return math.Round(float64(c.GraceDays)*float64(c.BasketSize)*100) / 100
}

func (c *CommissionRecord) Copy() *CommissionRecord {
	return &CommissionRecord{
		Code:       c.Code,
		Name:       c.Name,
		BasketSize: c.BasketSize,
		GraceDays:  c.GraceDays,
		BatchSize:  c.BatchSize,
		Status:     c.Status,
	}
}

func (c *CommissionRecord) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCommissionRecord starts a commission record in status idle.
func NewCommissionRecord(code string, name string) *CommissionRecord {
	return &CommissionRecord{
		Code:       code,
		Name:       name,
		BasketSize: 0,
		GraceDays:  0,
		BatchSize:  0,
		Status:     CommissionRecordStatusIdle,
	}
}

// CommissionRecordRule is a rule a commission record must pass. Check returns its problems, or none.
type CommissionRecordRule interface {
	Check(item *CommissionRecord) []string
}

type CommissionRecordRequiredCodeRule struct {
	Message string
}

var _ CommissionRecordRule = (*CommissionRecordRequiredCodeRule)(nil)

func (c *CommissionRecordRequiredCodeRule) Check(item *CommissionRecord) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CommissionRecordRequiredNameRule struct {
	Message string
}

var _ CommissionRecordRule = (*CommissionRecordRequiredNameRule)(nil)

func (c *CommissionRecordRequiredNameRule) Check(item *CommissionRecord) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CommissionRecordBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ CommissionRecordRule = (*CommissionRecordBasketSizeRangeRule)(nil)

func (c *CommissionRecordBasketSizeRangeRule) Check(item *CommissionRecord) []string {
	value := item.BasketSize
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("basket size %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("basket size %v is above %v", value, c.Max))
	}
	return problems
}

type CommissionRecordBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ CommissionRecordRule = (*CommissionRecordBatchSizeRangeRule)(nil)

func (c *CommissionRecordBatchSizeRangeRule) Check(item *CommissionRecord) []string {
	value := item.BatchSize
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("batch size %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("batch size %v is above %v", value, c.Max))
	}
	return problems
}

type CommissionRecordNameLengthRule struct {
	MaxLength int
}

var _ CommissionRecordRule = (*CommissionRecordNameLengthRule)(nil)

func (c *CommissionRecordNameLengthRule) Check(item *CommissionRecord) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CommissionRecordValidator runs every rule of a commission record.
type CommissionRecordValidator struct {
	Rules []CommissionRecordRule
}

func (c *CommissionRecordValidator) Validate(item *CommissionRecord) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CommissionRecordValidator) RequireValid(item *CommissionRecord) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CommissionRecordValidator) ValidateAll(items []*CommissionRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCommissionRecordValidator() *CommissionRecordValidator {
	return &CommissionRecordValidator{
		Rules: []CommissionRecordRule{
			&CommissionRecordRequiredCodeRule{Message: "commission record needs an entry"},
			&CommissionRecordRequiredNameRule{Message: "commission record needs an entry"},
			&CommissionRecordBasketSizeRangeRule{Min: 3600, Max: 86400},
			&CommissionRecordBatchSizeRangeRule{Min: 3600, Max: 3600},
			&CommissionRecordNameLengthRule{MaxLength: 3600},
		},
	}
}

// CommissionRecordView how screens and exports show a commission record.
type CommissionRecordView struct {
	Code           string
	Name           string
	BasketSizeText string
	GraceDays      string
	BatchSize      string
	StatusLabel    string
}

func ToCommissionRecordView(item *CommissionRecord) *CommissionRecordView {
	return &CommissionRecordView{
		Code:           text.Truncate(item.Code, 120),
		Name:           item.Name,
		BasketSizeText: strconv.Itoa(item.BasketSize),
		GraceDays:      strconv.Itoa(item.GraceDays),
		BatchSize:      strconv.Itoa(item.BatchSize),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToCommissionRecordViews(items []*CommissionRecord) []*CommissionRecordView {
	views := []*CommissionRecordView{}
	for _, item := range items {
		views = append(views, ToCommissionRecordView(item))
	}
	return views
}

func SumCommissionRecordView(view *CommissionRecordView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return float64(parsedBasketSize) + float64(parsedGraceDays) + float64(parsedBatchSize), nil
}

// CommissionRecordReport totals of commission records by name.
type CommissionRecordReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CommissionRecordReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CommissionRecordReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCommissionRecordReport(title string, items []*CommissionRecord, clockValue clock.Clock) *CommissionRecordReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedLoad()
		counts[key] += 1
	}
	return &CommissionRecordReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeCommissionRecordLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeCommissionRecord runs the default retry policy against a probe that succeeds late.
func ProbeCommissionRecord() int {
	policy := retry.DefaultPolicy("commission-record")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
