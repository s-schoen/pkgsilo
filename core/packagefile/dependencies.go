package packagefile

import (
	"fmt"
	"slices"
	"strings"

	"pkgsilo/core/packagefile/deb"
	"pkgsilo/core/packagefile/rpm"
)

// DependencyKind is a kind of dependency of a package, named after the deb field or the rpm tag that states it.
type DependencyKind string

// The kinds of dependencies. A format has only some of them.
const (
	DependencyPreDepends  DependencyKind = "preDepends"
	DependencyDepends     DependencyKind = "depends"
	DependencyRequires    DependencyKind = "requires"
	DependencyRecommends  DependencyKind = "recommends"
	DependencySuggests    DependencyKind = "suggests"
	DependencySupplements DependencyKind = "supplements"
	DependencyEnhances    DependencyKind = "enhances"
	DependencyBreaks      DependencyKind = "breaks"
	DependencyConflicts   DependencyKind = "conflicts"
	DependencyReplaces    DependencyKind = "replaces"
	DependencyObsoletes   DependencyKind = "obsoletes"
	DependencyProvides    DependencyKind = "provides"
)

// DependencyKinds are all kinds of dependencies, in the order of Metadata.Dependencies: what the package needs, then
// what it doesn't go with, then what it provides.
var DependencyKinds = []DependencyKind{
	DependencyPreDepends, DependencyDepends, DependencyRequires, DependencyRecommends, DependencySuggests,
	DependencySupplements, DependencyEnhances, DependencyBreaks, DependencyConflicts, DependencyReplaces,
	DependencyObsoletes, DependencyProvides,
}

// debDependencies are the kinds of dependencies of a .deb with their fields, in the order of DependencyKinds.
var debDependencies = []struct {
	kind  DependencyKind
	field string
}{
	{DependencyPreDepends, "Pre-Depends"},
	{DependencyDepends, "Depends"},
	{DependencyRecommends, "Recommends"},
	{DependencySuggests, "Suggests"},
	{DependencyEnhances, "Enhances"},
	{DependencyBreaks, "Breaks"},
	{DependencyConflicts, "Conflicts"},
	{DependencyReplaces, "Replaces"},
	{DependencyProvides, "Provides"},
}

// rpmDependencies are the kinds of dependencies of an .rpm with package rpm's kinds, in the same order.
var rpmDependencies = []struct {
	kind DependencyKind
	rpm  rpm.DependencyKind
}{
	{DependencyRequires, rpm.Requires},
	{DependencyRecommends, rpm.Recommends},
	{DependencySuggests, rpm.Suggests},
	{DependencySupplements, rpm.Supplements},
	{DependencyEnhances, rpm.Enhances},
	{DependencyConflicts, rpm.Conflicts},
	{DependencyObsoletes, rpm.Obsoletes},
	{DependencyProvides, rpm.Provides},
}

// rpmlibPrefix starts the name of a requirement on a feature of rpm itself, which rpmbuild adds to every package.
const rpmlibPrefix = "rpmlib("

// DependencyGroup holds the dependencies of one kind.
type DependencyGroup struct {
	Kind DependencyKind
	// Items are the dependencies as the format writes them, in the package's order, without repetitions: such as
	// `libc6 (>= 2.34)` or `default-mta | mail-transport-agent` for a .deb, and `hello >= 1:2.10` for an .rpm.
	Items []string
}

// Dependencies returns the dependencies that the package states, grouped by kind in the order of
// DependencyKinds. A kind without dependencies is left out, and so are an .rpm's
// requirements on features of rpm itself. An .rpm's requirement that may be missing, Requires(missingok), is a
// recommendation, as in the repository's index. An error wraps the format's ErrInvalid, and never comes for the
// Metadata that Parser.Parse returned.
func (m Metadata) Dependencies() ([]DependencyGroup, error) {
	switch {
	case m.Deb != nil:
		return debGroups(*m.Deb), nil
	case m.RPM != nil:
		return rpmGroups(*m.RPM)
	default:
		return nil, nil
	}
}

func debGroups(m deb.Metadata) []DependencyGroup {
	var groups []DependencyGroup
	for _, d := range debDependencies {
		groups = appendGroup(groups, d.kind, m.Relations(d.field))
	}

	return groups
}

func rpmGroups(m rpm.Metadata) ([]DependencyGroup, error) {
	items := make(map[DependencyKind][]string, len(rpmDependencies))
	for _, d := range rpmDependencies {
		dependencies, err := m.Dependencies(d.rpm)
		if err != nil {
			return nil, fmt.Errorf("read the %s dependencies: %w", d.kind, err)
		}
		for _, dependency := range dependencies {
			if dependency.Name == "" || strings.HasPrefix(dependency.Name, rpmlibPrefix) {
				continue
			}
			kind := d.kind
			if kind == DependencyRequires && dependency.Flags&rpm.SenseMissingOK != 0 {
				kind = DependencyRecommends
			}
			items[kind] = append(items[kind], dependency.String())
		}
	}

	var groups []DependencyGroup
	for _, d := range rpmDependencies {
		groups = appendGroup(groups, d.kind, items[d.kind])
	}

	return groups, nil
}

// appendGroup appends the group of the kind with the items, each once, to groups, unless there are none.
func appendGroup(groups []DependencyGroup, kind DependencyKind, items []string) []DependencyGroup {
	seen := make(map[string]bool, len(items))
	items = slices.DeleteFunc(items, func(item string) bool {
		repeated := seen[item]
		seen[item] = true
		return repeated
	})
	if len(items) == 0 {
		return groups
	}

	return append(groups, DependencyGroup{Kind: kind, Items: items})
}
