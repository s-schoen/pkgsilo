package deb

import "strings"

// Relations returns the entries of the relationship field with the given name, such as Depends, in their order: what
// the field's commas separate, each on one line with its whitespace collapsed, such as `libc6 (>= 2.34)` or
// `default-mta | mail-transport-agent`. It returns none if the control file doesn't have the field. Parse doesn't
// validate the relationship fields, so an entry that isn't a valid relationship is returned as the field has it.
func (m Metadata) Relations(name string) []string {
	value, _ := m.Field(name)
	var relations []string
	for entry := range strings.SplitSeq(value, ",") {
		if entry = strings.Join(strings.Fields(entry), " "); entry != "" {
			relations = append(relations, entry)
		}
	}

	return relations
}
