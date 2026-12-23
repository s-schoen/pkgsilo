package deb

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMetadata_Relations(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		value string
		want  []string
	}{
		"one": {
			value: "libc6 (>= 2.34)",
			want:  []string{"libc6 (>= 2.34)"},
		},
		"alternatives": {
			value: "default-mta | mail-transport-agent, adduser",
			want:  []string{"default-mta | mail-transport-agent", "adduser"},
		},
		"architecture": {
			value: "python3:any (>= 3.9~)",
			want:  []string{"python3:any (>= 3.9~)"},
		},
		"folded": {
			value: "libc6 (>= 2.34),\n libssl3   (>= 3.0.0),\n\tzlib1g",
			want:  []string{"libc6 (>= 2.34)", "libssl3 (>= 3.0.0)", "zlib1g"},
		},
		"empty entries": {
			value: "\n libc6,, zlib1g,", want: []string{"libc6", "zlib1g"},
		},
		"not a relationship": {
			value: "libc6 >= (2.34",
			want:  []string{"libc6 >= (2.34"},
		},
		"empty": {
			value: "",
			want:  nil,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := Metadata{Fields: []Field{{Name: "Package", Value: "hello"}, {Name: "Depends", Value: tt.value}}}

			assert.Equal(t, tt.want, m.Relations("depends"))
		})
	}
}

func TestMetadata_Relations_Fixture(t *testing.T) {
	t.Parallel()
	m, err := parseFile(t, "hello_xz.deb")
	require.NoError(t, err)

	assert.Equal(t, []string{"libc6 (>= 2.34)"}, m.Relations("Depends"))
	assert.Empty(t, m.Relations("Recommends"))
}
