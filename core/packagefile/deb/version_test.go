package deb

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// versionComparisons are cases of dpkg's own version tests (scripts/t/Dpkg_Version.t and lib/dpkg/t/t-version.c),
// each checked with dpkg --compare-versions: a compared with b gives want.
var versionComparisons = []struct {
	a, b string
	want int
}{
	{"1.0-1", "2.0-2", -1},
	{"2.2~rc-4", "2.2-1", -1},
	{"2.2-1", "2.2~rc-4", 1},
	{"1.0000-1", "1.0-1", 0},
	{"1", "0:1", 0},
	{"0", "0:0-0", 0},
	{"2:2.5", "1:7.5", 1},
	{"1:0foo", "0foo", 1},
	{"0:0foo", "0foo", 0},
	{"0foo", "0foo", 0},
	{"0foo-0", "0foo", 0},
	{"0foo", "0foo-0", 0},
	{"0foo", "0fo", 1},
	{"0foo-0", "0foo+", -1},
	{"0foo~1", "0foo", -1},
	{"0foo~foo+Bar", "0foo~foo+bar", -1},
	{"0foo~~", "0foo~", -1},
	{"1~", "1", -1},
	{"12345+that-really-is-some-ver-0", "12345+that-really-is-some-ver-10", -1},
	{"0foo-0", "0foo-01", -1},
	{"0foo.bar", "0foobar", 1},
	{"0foo.bar", "0foo1bar", 1},
	{"0foo.bar", "0foo0bar", 1},
	{"0foo1bar-1", "0foobar-1", -1},
	{"0foo2.0", "0foo2", 1},
	{"0foo2.0.0", "0foo2.10.0", -1},
	{"0foo2.0", "0foo2.0.0", -1},
	{"0foo2.0", "0foo2.10", -1},
	{"0foo2.1", "0foo2.10", -1},
	{"1.09", "1.9", 0},
	{"1.0.8+nmu1", "1.0.8", 1},
	{"3.11", "3.10+nmu1", 1},
	{"0.9j-20080306-4", "0.9i-20070324-2", 1},
	{"1.2.0~b7-1", "1.2.0~b6-1", 1},
	{"1.011-1", "1.06-2", 1},
	{"0.0.9+dfsg1-1", "0.0.8+dfsg1-3", 1},
	{"4.6.99+svn6582-1", "4.6.99+svn6496-1", 1},
	{"53", "52", 1},
	{"0.9.9~pre122-1", "0.9.9~pre111-1", 1},
	{"2:2.3.2-2+lenny2", "2:2.3.2-2", 1},
	{"1:3.8.1-1", "3.8.GA-1", 1},
	{"1.0.1+gpl-1", "1:1.0.1+gpl-1", -1},
	{"1.1.0~a1-0ubuntu1", "1.1.0-0ubuntu1", -1},
	{"0:1.0-1", "0:1.0-1", 0},
	{"1:1.0-1", "2:1.0-1", -1},
	{"0:1.0-1", "0:2.0-1", -1},
	{"0:1.0-1", "0:1.0-2", -1},
	{"0:a", "0:b", -1},
	{"0:a", "0:+", -1},
	{"0:~", "0:a", -1},
	{"0:~~", "0:~", -1},
	{"0:1.0~rc1-1", "0:1.0-1", -1},
	{"0:1.0", "0:1.0-0", 0},
	{"0:10", "0:9", 1},
	{"0:1.002", "0:1.2", 0},
}

func TestVersionCompare(t *testing.T) {
	t.Parallel()
	for _, tt := range versionComparisons {
		t.Run(tt.a+" vs "+tt.b, func(t *testing.T) {
			t.Parallel()
			a, err := ParseVersion(tt.a)
			require.NoError(t, err)
			b, err := ParseVersion(tt.b)
			require.NoError(t, err)

			assert.Equal(t, tt.want, a.Compare(b))
			assert.Equal(t, -tt.want, b.Compare(a))
		})
	}
}

func TestParseVersion(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in        string
		want      Version
		canonical string
	}{
		{in: "1.0", want: Version{Upstream: "1.0"}, canonical: "1.0"},
		{in: "1.0-1", want: Version{Upstream: "1.0", Revision: "1"}, canonical: "1.0-1"},
		{in: "0:1.0-1", want: Version{Upstream: "1.0", Revision: "1"}, canonical: "1.0-1"},
		{in: "00:1.0", want: Version{Upstream: "1.0"}, canonical: "1.0"},
		{in: "01:1.0", want: Version{Epoch: 1, Upstream: "1.0"}, canonical: "1:1.0"},
		{in: "+1:1.0", want: Version{Epoch: 1, Upstream: "1.0"}, canonical: "1:1.0"},
		{
			in: "2:1.0-rc1-3ubuntu1", want: Version{Epoch: 2, Upstream: "1.0-rc1", Revision: "3ubuntu1"},
			canonical: "2:1.0-rc1-3ubuntu1",
		},
		{in: "1:2:3", want: Version{Epoch: 1, Upstream: "2:3"}, canonical: "1:2:3"},
		// Without the epoch, the upstream version's colon would end one.
		{in: "0:1.0:beta-1", want: Version{Upstream: "1.0:beta", Revision: "1"}, canonical: "0:1.0:beta-1"},
		{in: "00:2:1.0-1", want: Version{Upstream: "2:1.0", Revision: "1"}, canonical: "0:2:1.0-1"},
		{in: "1.0~rc1+dfsg", want: Version{Upstream: "1.0~rc1+dfsg"}, canonical: "1.0~rc1+dfsg"},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			t.Parallel()
			got, err := ParseVersion(tt.in)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.canonical, got.String())
			again, err := ParseVersion(got.String())
			require.NoError(t, err, "the canonical form doesn't parse")
			assert.Equal(t, got, again, "the canonical form is another version")
		})
	}
}

func TestParseVersion_Invalid(t *testing.T) {
	t.Parallel()
	for _, in := range []string{
		"",
		"1.0 1",
		"1.0/../x",
		"1.0_1",
		"1.0\n",
		"ä1.0",
		":1.0",
		"a:1.0",
		"-1:1.0",
		"99999999999:1.0",
		"1:",
		"-1",
		"1.0-",
		"1:-1",
		"1.0-1:2",
	} {
		t.Run(in, func(t *testing.T) {
			t.Parallel()
			_, err := ParseVersion(in)
			assert.ErrorIs(t, err, ErrInvalid)
		})
	}
}
