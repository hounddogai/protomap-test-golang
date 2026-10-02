// Package flags holds feature flags with rollout strategies.
package flags

import (
	"hash/crc32"
	"maps"
	"slices"
	"strings"
)

// Strategy decides whether a flag is on for a subject.
type Strategy interface {
	Allows(subject string) bool
}

type PercentStrategy struct {
	Rollout int
	Salt    string
}

var _ Strategy = (*PercentStrategy)(nil)

func (p *PercentStrategy) Allows(subject string) bool {
	bucket := int(crc32.ChecksumIEEE([]byte(p.Salt+subject))) % 100
	return bucket < p.Rollout
}

type AllowListStrategy struct {
	Subjects []string
}

var _ Strategy = (*AllowListStrategy)(nil)

func (a *AllowListStrategy) Allows(subject string) bool {
	return slices.Contains(a.Subjects, subject)
}

type PrefixStrategy struct {
	Prefix string
}

var _ Strategy = (*PrefixStrategy)(nil)

func (p *PrefixStrategy) Allows(subject string) bool {
	return strings.HasPrefix(subject, p.Prefix)
}

type AllOf struct {
	Parts []Strategy
}

var _ Strategy = (*AllOf)(nil)

func (a *AllOf) Allows(subject string) bool {
	for _, part := range a.Parts {
		if !part.Allows(subject) {
			return false
		}
	}
	return true
}

type AnyOf struct {
	Parts []Strategy
}

var _ Strategy = (*AnyOf)(nil)

func (a *AnyOf) Allows(subject string) bool {
	for _, part := range a.Parts {
		if part.Allows(subject) {
			return true
		}
	}
	return false
}

type Flag struct {
	Name     string
	Enabled  bool
	Strategy Strategy
}

// Registry holds the flags of a process by name.
type Registry struct {
	Flags map[string]*Flag
}

func (r *Registry) Register(flag *Flag) {
	r.Flags[flag.Name] = flag
}

func (r *Registry) Enabled(name string, subject string) bool {
	found, ok := r.Flags[name]
	if !ok {
		return false
	}
	if !found.Enabled {
		return false
	}
	return found.Strategy.Allows(subject)
}

func (r *Registry) Names() []string {
	return slices.Sorted(maps.Keys(r.Flags))
}

func NewRegistry() *Registry {
	return &Registry{Flags: map[string]*Flag{}}
}
