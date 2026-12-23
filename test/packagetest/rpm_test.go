package packagetest

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"pkgsilo/core/packagefile/rpm"
)

func TestRpm_Build(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		rpm  Rpm
		want func(t *testing.T, m rpm.Metadata)
	}{
		{
			name: "minimal",
			rpm:  NewRpm("foo", "1.0", "1", "x86_64"),
			want: func(t *testing.T, m rpm.Metadata) {
				t.Helper()
				assert.Equal(t, "foo", m.Name)
				assert.Equal(t, "1.0-1", m.Version)
				assert.Equal(t, "x86_64", m.Architecture)
				assert.Equal(t, "foo-1.0-1.x86_64.rpm", m.Filename)
				assert.Empty(t, m.Summary)
				assert.Empty(t, m.Description)
				assert.Empty(t, m.Maintainer)
				assert.Empty(t, m.Homepage)
				sourceRPM, ok := m.Tag(rpm.TagSourceRPM)
				require.True(t, ok)
				assert.Equal(t, []string{"foo-1.0-1.src.rpm"}, sourceRPM.Strings())
			},
		},
		{
			name: "with an epoch and texts",
			rpm: Rpm{
				Name: "bar-utils", Epoch: new(uint32(2)), Version: "3.1~rc1", Release: "4.fc43", Architecture: "noarch",
				Summary: "bar tools", Description: "More about them.\nAnd more.",
				Packager: "Jane Doe <jane@example.org>", URL: "https://example.org",
			},
			want: func(t *testing.T, m rpm.Metadata) {
				t.Helper()
				assert.Equal(t, "2:3.1~rc1-4.fc43", m.Version)
				assert.Equal(t, "bar-utils-3.1~rc1-4.fc43.noarch.rpm", m.Filename)
				assert.Equal(t, "bar tools", m.Summary)
				assert.Equal(t, "More about them.\nAnd more.", m.Description)
				assert.Equal(t, "Jane Doe <jane@example.org>", m.Maintainer)
				assert.Equal(t, "https://example.org", m.Homepage)
			},
		},
		{
			name: "with dependencies",
			rpm: Rpm{
				Name: "foo", Version: "1.0", Release: "1", Architecture: "noarch",
				Requires: []RpmDependency{
					{Name: "/bin/sh"}, {Name: "bar", Version: "2", Flags: uint32(rpm.SenseGreater | rpm.SenseEqual)},
				},
				Recommends: []RpmDependency{{Name: "foo-doc"}},
			},
			want: func(t *testing.T, m rpm.Metadata) {
				t.Helper()
				requires, err := m.Dependencies(rpm.Requires)
				require.NoError(t, err)
				assert.Equal(t, []rpm.Dependency{
					{Name: "/bin/sh"}, {Name: "bar", Flags: rpm.SenseGreater | rpm.SenseEqual, Version: "2"},
				}, requires)
				recommends, err := m.Dependencies(rpm.Recommends)
				require.NoError(t, err)
				assert.Equal(t, []rpm.Dependency{{Name: "foo-doc"}}, recommends)
			},
		},
		{
			name: "epoch 0 left out",
			rpm:  Rpm{Name: "foo", Epoch: new(uint32(0)), Version: "1.0", Release: "1", Architecture: "noarch"},
			want: func(t *testing.T, m rpm.Metadata) {
				t.Helper()
				assert.Equal(t, "1.0-1", m.Version)
				epoch, ok := m.Tag(rpm.TagEpoch)
				require.True(t, ok)
				assert.Equal(t, []uint64{0}, epoch.Integers())
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			data := tt.rpm.Build(t)
			got, err := rpm.Parse(bytes.NewReader(data), int64(len(data)))

			require.NoError(t, err)
			tt.want(t, got)
		})
	}
}

func TestRpm_Build_Source(t *testing.T) {
	t.Parallel()
	r := NewRpm("foo", "1.0", "1", "noarch")
	r.Source = true
	data := r.Build(t)
	_, err := rpm.Parse(bytes.NewReader(data), int64(len(data)))

	require.ErrorIs(t, err, rpm.ErrInvalid)
	assert.ErrorContains(t, err, "source package")
}

func TestRpm_Build_Deterministic(t *testing.T) {
	t.Parallel()
	r := NewRpm("foo", "1.0", "1", "x86_64")
	first := r.Build(t)

	assert.Equal(t, first, r.Build(t))
}
