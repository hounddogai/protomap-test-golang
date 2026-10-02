package segment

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

// LookbookTemplateStatus where a lookbook template is in its life cycle.
type LookbookTemplateStatus string

const (
	LookbookTemplateStatusCreated   LookbookTemplateStatus = "created"
	LookbookTemplateStatusValidated LookbookTemplateStatus = "validated"
	LookbookTemplateStatusPublished LookbookTemplateStatus = "published"
	LookbookTemplateStatusRetired   LookbookTemplateStatus = "retired"
)

// LookbookTemplate is a lookbook template. Its code is unique within a tenant.
type LookbookTemplate struct {
	Code         string
	Label        string
	ContactEmail string
	Ceiling      float64
	Budget       float64
	Rate         float64
	Threshold    float64
	Channel      string
	Status       LookbookTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LookbookTemplate) IsTerminal() bool {
	switch l.Status {
	case LookbookTemplateStatusRetired:
		return true
	}
	return false
}

func (l *LookbookTemplate) CanMoveTo(next LookbookTemplateStatus) bool {
	switch l.Status {
	case LookbookTemplateStatusCreated:
		switch next {
		case LookbookTemplateStatusPublished:
			return true
		}
		return false
	case LookbookTemplateStatusValidated:
		switch next {
		case LookbookTemplateStatusRetired:
			return true
		}
		return false
	case LookbookTemplateStatusPublished:
		return next == LookbookTemplateStatusRetired
	}
	return false
}

func (l *LookbookTemplate) MoveTo(next LookbookTemplateStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lookbook template %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LookbookTemplate) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "lookbook template", l.Code)
}

func (l *LookbookTemplate) WeightedTotal() float64 {
	return math.Round((l.Rate-l.Ceiling)*100) / 100
}

func (l *LookbookTemplate) Copy() *LookbookTemplate {
	return &LookbookTemplate{
		Code:         l.Code,
		Label:        l.Label,
		ContactEmail: l.ContactEmail,
		Ceiling:      l.Ceiling,
		Budget:       l.Budget,
		Rate:         l.Rate,
		Threshold:    l.Threshold,
		Channel:      l.Channel,
		Status:       l.Status,
	}
}

func (l *LookbookTemplate) GroupKey() string {
	return text.Normalize(l.Channel)
}

// NewLookbookTemplate starts a lookbook template in status created.
func NewLookbookTemplate(code string, label string) *LookbookTemplate {
	return &LookbookTemplate{
		Code:         code,
		Label:        label,
		ContactEmail: "",
		Ceiling:      0.0,
		Budget:       0.0,
		Rate:         0.0,
		Threshold:    0.0,
		Channel:      "",
		Status:       LookbookTemplateStatusCreated,
	}
}

// LookbookTemplateRule is a rule a lookbook template must pass. Check returns its problems, or none.
type LookbookTemplateRule interface {
	Check(item *LookbookTemplate) []string
}

type LookbookTemplateRequiredContactEmailRule struct {
	Message string
}

var _ LookbookTemplateRule = (*LookbookTemplateRequiredContactEmailRule)(nil)

func (l *LookbookTemplateRequiredContactEmailRule) Check(item *LookbookTemplate) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LookbookTemplateCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ LookbookTemplateRule = (*LookbookTemplateCeilingRangeRule)(nil)

func (l *LookbookTemplateCeilingRangeRule) Check(item *LookbookTemplate) []string {
	value := item.Ceiling
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("ceiling %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LookbookTemplateChannelLengthRule struct {
	MaxLength int
}

var _ LookbookTemplateRule = (*LookbookTemplateChannelLengthRule)(nil)

func (l *LookbookTemplateChannelLengthRule) Check(item *LookbookTemplate) []string {
	size := len(item.Channel)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookTemplateCodeLengthRule struct {
	MaxLength int
}

var _ LookbookTemplateRule = (*LookbookTemplateCodeLengthRule)(nil)

func (l *LookbookTemplateCodeLengthRule) Check(item *LookbookTemplate) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookTemplateBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ LookbookTemplateRule = (*LookbookTemplateBudgetRangeRule)(nil)

func (l *LookbookTemplateBudgetRangeRule) Check(item *LookbookTemplate) []string {
	value := item.Budget
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("budget %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

// LookbookTemplateValidator runs every rule of a lookbook template.
type LookbookTemplateValidator struct {
	Rules []LookbookTemplateRule
}

func (l *LookbookTemplateValidator) Validate(item *LookbookTemplate) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LookbookTemplateValidator) RequireValid(item *LookbookTemplate) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LookbookTemplateValidator) ValidateAll(items []*LookbookTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLookbookTemplateValidator() *LookbookTemplateValidator {
	return &LookbookTemplateValidator{
		Rules: []LookbookTemplateRule{
			&LookbookTemplateRequiredContactEmailRule{Message: "lookbook template needs a value"},
			&LookbookTemplateCeilingRangeRule{Min: 1.2, Max: 2651.6},
			&LookbookTemplateChannelLengthRule{MaxLength: 80},
			&LookbookTemplateCodeLengthRule{MaxLength: 3600},
			&LookbookTemplateBudgetRangeRule{Min: 2.0, Max: 4188.6},
		},
	}
}

// LookbookTemplateReport totals of lookbook templates by channel.
type LookbookTemplateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LookbookTemplateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LookbookTemplateReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLookbookTemplateReport(title string, items []*LookbookTemplate, clockValue clock.Clock) *LookbookTemplateReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedTotal()
		counts[key] += 1
	}
	return &LookbookTemplateReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func LookbookTemplateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.3
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func LookbookTemplateSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}
