package segment

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AdaptiveLookbookTemplateStatus where a adaptive lookbook template is in its life cycle.
type AdaptiveLookbookTemplateStatus string

const (
	AdaptiveLookbookTemplateStatusCreated   AdaptiveLookbookTemplateStatus = "created"
	AdaptiveLookbookTemplateStatusValidated AdaptiveLookbookTemplateStatus = "validated"
	AdaptiveLookbookTemplateStatusPublished AdaptiveLookbookTemplateStatus = "published"
	AdaptiveLookbookTemplateStatusRetired   AdaptiveLookbookTemplateStatus = "retired"
)

// AdaptiveLookbookTemplate is the record of a adaptive lookbook template and its current status.
type AdaptiveLookbookTemplate struct {
	Code        string
	Name        string
	MarginRate  float64
	Reviewer    string
	Title       string
	Description string
	Notes       string
	Status      AdaptiveLookbookTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveLookbookTemplate) IsTerminal() bool {
	switch a.Status {
	case AdaptiveLookbookTemplateStatusRetired:
		return true
	}
	return false
}

func (a *AdaptiveLookbookTemplate) CanMoveTo(next AdaptiveLookbookTemplateStatus) bool {
	switch a.Status {
	case AdaptiveLookbookTemplateStatusCreated:
		return next == AdaptiveLookbookTemplateStatusRetired
	case AdaptiveLookbookTemplateStatusValidated:
		return next == AdaptiveLookbookTemplateStatusPublished || next == AdaptiveLookbookTemplateStatusRetired
	case AdaptiveLookbookTemplateStatusPublished:
		return next == AdaptiveLookbookTemplateStatusRetired
	}
	return false
}

func (a *AdaptiveLookbookTemplate) MoveTo(next AdaptiveLookbookTemplateStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive lookbook template %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveLookbookTemplate) Label() string {
	return fmt.Sprintf("%v (%v)", a.Code, a.Name)
}

func (a *AdaptiveLookbookTemplate) MeasuredValue() float64 {
	return a.MarginRate
}

func (a *AdaptiveLookbookTemplate) Copy() *AdaptiveLookbookTemplate {
	return &AdaptiveLookbookTemplate{
		Code:        a.Code,
		Name:        a.Name,
		MarginRate:  a.MarginRate,
		Reviewer:    a.Reviewer,
		Title:       a.Title,
		Description: a.Description,
		Notes:       a.Notes,
		Status:      a.Status,
	}
}

func (a *AdaptiveLookbookTemplate) GroupKey() string {
	return text.Normalize(a.Name)
}

// NewAdaptiveLookbookTemplate starts a adaptive lookbook template in status created.
func NewAdaptiveLookbookTemplate(code string, name string) *AdaptiveLookbookTemplate {
	return &AdaptiveLookbookTemplate{
		Code:        code,
		Name:        name,
		MarginRate:  0.0,
		Reviewer:    "",
		Title:       "",
		Description: "",
		Notes:       "",
		Status:      AdaptiveLookbookTemplateStatusCreated,
	}
}

// AdaptiveLookbookTemplateRule is a rule a adaptive lookbook template must pass. Check returns its problems,
// or none.
type AdaptiveLookbookTemplateRule interface {
	Check(item *AdaptiveLookbookTemplate) []string
}

type AdaptiveLookbookTemplateRequiredNameRule struct {
	Message string
}

var _ AdaptiveLookbookTemplateRule = (*AdaptiveLookbookTemplateRequiredNameRule)(nil)

func (a *AdaptiveLookbookTemplateRequiredNameRule) Check(item *AdaptiveLookbookTemplate) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveLookbookTemplateAllowedReviewerRule struct {
	Allowed []string
}

var _ AdaptiveLookbookTemplateRule = (*AdaptiveLookbookTemplateAllowedReviewerRule)(nil)

func (a *AdaptiveLookbookTemplateAllowedReviewerRule) Check(item *AdaptiveLookbookTemplate) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Reviewer)) {
		return []string{fmt.Sprintf("reviewer %v is expired", item.Reviewer)}
	}
	return []string{}
}

type AdaptiveLookbookTemplateCodePrefixRule struct {
	Prefix string
}

var _ AdaptiveLookbookTemplateRule = (*AdaptiveLookbookTemplateCodePrefixRule)(nil)

func (a *AdaptiveLookbookTemplateCodePrefixRule) Check(item *AdaptiveLookbookTemplate) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AdaptiveLookbookTemplateNameLengthRule struct {
	MaxLength int
}

var _ AdaptiveLookbookTemplateRule = (*AdaptiveLookbookTemplateNameLengthRule)(nil)

func (a *AdaptiveLookbookTemplateNameLengthRule) Check(item *AdaptiveLookbookTemplate) []string {
	size := len(item.Name)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AdaptiveLookbookTemplateValidator runs every rule of a adaptive lookbook template.
type AdaptiveLookbookTemplateValidator struct {
	Rules []AdaptiveLookbookTemplateRule
}

func (a *AdaptiveLookbookTemplateValidator) Validate(item *AdaptiveLookbookTemplate) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AdaptiveLookbookTemplateValidator) RequireValid(item *AdaptiveLookbookTemplate) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveLookbookTemplateValidator) ValidateAll(items []*AdaptiveLookbookTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveLookbookTemplateValidator() *AdaptiveLookbookTemplateValidator {
	return &AdaptiveLookbookTemplateValidator{
		Rules: []AdaptiveLookbookTemplateRule{
			&AdaptiveLookbookTemplateRequiredNameRule{Message: "adaptive lookbook template needs a value"},
			&AdaptiveLookbookTemplateAllowedReviewerRule{Allowed: []string{"strict", "batched"}},
			&AdaptiveLookbookTemplateCodePrefixRule{Prefix: "X"},
			&AdaptiveLookbookTemplateNameLengthRule{MaxLength: 80},
		},
	}
}

// AdaptiveLookbookTemplateReport totals of adaptive lookbook templates by name.
type AdaptiveLookbookTemplateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AdaptiveLookbookTemplateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AdaptiveLookbookTemplateReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAdaptiveLookbookTemplateReport(title string, items []*AdaptiveLookbookTemplate, clockValue clock.Clock) *AdaptiveLookbookTemplateReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &AdaptiveLookbookTemplateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeAdaptiveLookbookTemplateCode puts a adaptive lookbook template code in its canonical ALT- form.
func NormalizeAdaptiveLookbookTemplateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "ALT-") {
		return clean
	}
	return fmt.Sprintf("ALT-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyAdaptiveLookbookTemplate names the band a adaptive lookbook template score falls in.
func ClassifyAdaptiveLookbookTemplate(score float64) string {
	if score < 20.4 {
		return "high"
	}
	if score < 78.9 {
		return "watch"
	}
	if score < 85.6 {
		return "medium"
	}
	return "critical"
}
