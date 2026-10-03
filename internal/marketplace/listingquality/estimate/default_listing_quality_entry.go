package estimate

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultListingQualityEntryStatus where a default listing quality entry is in its life cycle.
type DefaultListingQualityEntryStatus string

const (
	DefaultListingQualityEntryStatusNew     DefaultListingQualityEntryStatus = "new"
	DefaultListingQualityEntryStatusQueued  DefaultListingQualityEntryStatus = "queued"
	DefaultListingQualityEntryStatusRunning DefaultListingQualityEntryStatus = "running"
	DefaultListingQualityEntryStatusDone    DefaultListingQualityEntryStatus = "done"
	DefaultListingQualityEntryStatusFailed  DefaultListingQualityEntryStatus = "failed"
)

// DefaultListingQualityEntry is a default listing quality entry as the listing quality team keeps it.
type DefaultListingQualityEntry struct {
	Code    string
	Label   string
	Weight  float64
	Locale  string
	Country string
	Notes   string
	Version int
	Status  DefaultListingQualityEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultListingQualityEntry) IsTerminal() bool {
	switch d.Status {
	case DefaultListingQualityEntryStatusFailed:
		return true
	}
	return false
}

func (d *DefaultListingQualityEntry) CanMoveTo(next DefaultListingQualityEntryStatus) bool {
	switch d.Status {
	case DefaultListingQualityEntryStatusNew:
		return next == DefaultListingQualityEntryStatusRunning || next == DefaultListingQualityEntryStatusFailed
	case DefaultListingQualityEntryStatusQueued:
		return next == DefaultListingQualityEntryStatusFailed
	case DefaultListingQualityEntryStatusRunning:
		return next == DefaultListingQualityEntryStatusFailed
	case DefaultListingQualityEntryStatusDone:
		switch next {
		case DefaultListingQualityEntryStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultListingQualityEntry) MoveTo(next DefaultListingQualityEntryStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default listing quality entry %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.Version += 1
	return nil
}

func (d *DefaultListingQualityEntry) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "default listing quality entry", d.Code)
}

func (d *DefaultListingQualityEntry) EffectiveTotal() float64 {
	return math.Round((float64(d.Version)-d.Weight)*100) / 100
}

func (d *DefaultListingQualityEntry) Copy() *DefaultListingQualityEntry {
	return &DefaultListingQualityEntry{
		Code:    d.Code,
		Label:   d.Label,
		Weight:  d.Weight,
		Locale:  d.Locale,
		Country: d.Country,
		Notes:   d.Notes,
		Version: d.Version,
		Status:  d.Status,
	}
}

func (d *DefaultListingQualityEntry) GroupKey() string {
	return text.Normalize(d.Locale)
}

// NewDefaultListingQualityEntry starts a default listing quality entry in status new.
func NewDefaultListingQualityEntry(code string, label string) *DefaultListingQualityEntry {
	return &DefaultListingQualityEntry{
		Code:    code,
		Label:   label,
		Weight:  0.0,
		Locale:  "",
		Country: "",
		Notes:   "",
		Version: 0,
		Status:  DefaultListingQualityEntryStatusNew,
	}
}

// DefaultListingQualityEntryRule is a rule a default listing quality entry must pass. Check returns its
// problems, or none.
type DefaultListingQualityEntryRule interface {
	Check(item *DefaultListingQualityEntry) []string
}

type DefaultListingQualityEntryRequiredCodeRule struct {
	Message string
}

var _ DefaultListingQualityEntryRule = (*DefaultListingQualityEntryRequiredCodeRule)(nil)

func (d *DefaultListingQualityEntryRequiredCodeRule) Check(item *DefaultListingQualityEntry) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultListingQualityEntryWeightRangeRule struct {
	Min float64
	Max float64
}

var _ DefaultListingQualityEntryRule = (*DefaultListingQualityEntryWeightRangeRule)(nil)

func (d *DefaultListingQualityEntryWeightRangeRule) Check(item *DefaultListingQualityEntry) []string {
	value := item.Weight
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("weight %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("weight %v is above %v", value, d.Max))
	}
	return problems
}

type DefaultListingQualityEntryCountryLengthRule struct {
	MaxLength int
}

var _ DefaultListingQualityEntryRule = (*DefaultListingQualityEntryCountryLengthRule)(nil)

func (d *DefaultListingQualityEntryCountryLengthRule) Check(item *DefaultListingQualityEntry) []string {
	size := len(item.Country)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultListingQualityEntryVersionRangeRule struct {
	Min int
	Max int
}

var _ DefaultListingQualityEntryRule = (*DefaultListingQualityEntryVersionRangeRule)(nil)

func (d *DefaultListingQualityEntryVersionRangeRule) Check(item *DefaultListingQualityEntry) []string {
	value := item.Version
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("version %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("version %v is above %v", value, d.Max))
	}
	return problems
}

// DefaultListingQualityEntryValidator runs every rule of a default listing quality entry.
type DefaultListingQualityEntryValidator struct {
	Rules []DefaultListingQualityEntryRule
}

func (d *DefaultListingQualityEntryValidator) Validate(item *DefaultListingQualityEntry) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DefaultListingQualityEntryValidator) RequireValid(item *DefaultListingQualityEntry) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultListingQualityEntryValidator) ValidateAll(items []*DefaultListingQualityEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultListingQualityEntryValidator() *DefaultListingQualityEntryValidator {
	return &DefaultListingQualityEntryValidator{
		Rules: []DefaultListingQualityEntryRule{
			&DefaultListingQualityEntryRequiredCodeRule{
				Message: "default listing quality entry needs this field",
			},
			&DefaultListingQualityEntryWeightRangeRule{Min: 0.0, Max: 1790.8},
			&DefaultListingQualityEntryCountryLengthRule{MaxLength: 255},
			&DefaultListingQualityEntryVersionRangeRule{Min: 120, Max: 86400},
		},
	}
}

// DefaultListingQualityEntryView how screens and exports show a default listing quality entry.
type DefaultListingQualityEntryView struct {
	CodeText    string
	Label       string
	Weight      string
	LocaleText  string
	CountryText string
	Notes       string
	VersionText string
	StatusLabel string
}

func ToDefaultListingQualityEntryView(item *DefaultListingQualityEntry) *DefaultListingQualityEntryView {
	return &DefaultListingQualityEntryView{
		CodeText:    text.Truncate(item.Code, 80),
		Label:       item.Label,
		Weight:      strconv.FormatFloat(item.Weight, 'f', 2, 64),
		LocaleText:  item.Locale,
		CountryText: item.Country,
		Notes:       text.Truncate(item.Notes, 64),
		VersionText: strconv.Itoa(item.Version),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultListingQualityEntryViews(items []*DefaultListingQualityEntry) []*DefaultListingQualityEntryView {
	views := []*DefaultListingQualityEntryView{}
	for _, item := range items {
		views = append(views, ToDefaultListingQualityEntryView(item))
	}
	return views
}

func SumDefaultListingQualityEntryView(view *DefaultListingQualityEntryView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.VersionText)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	return parsedWeight + float64(parsedVersion), nil
}

func MergeDefaultListingQualityEntryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func DefaultListingQualityEntryBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ProbeDefaultListingQualityEntry runs the default retry policy against a probe that succeeds late.
func ProbeDefaultListingQualityEntry() int {
	policy := retry.DefaultPolicy("default-listing-quality-entry")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
