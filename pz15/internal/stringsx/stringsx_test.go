package stringsx

import (
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
	"testing/quick"
	"unicode/utf8"
)

func TestClip(t *testing.T) {
	for _, c := range []struct {
		name, s string
		n       int
		want    string
	}{{"empty", "", 3, ""}, {"zero", "abc", 0, ""}, {"negative", "abc", -2, ""}, {"equal", "abc", 3, "abc"}, {"longer", "abc", 7, "abc"}, {"unicode", "Go🙂чай", 3, "Go🙂"}} {
		t.Run(c.name, func(t *testing.T) { require.Equal(t, c.want, Clip(c.s, c.n)) })
	}
}
func TestClipProperties(t *testing.T) {
	require.NoError(t, quick.Check(func(s string, k uint8) bool {
		v := Clip(s, int(k))
		return strings.HasPrefix(s, v) && utf8.RuneCountInString(v) <= int(k) && Clip(v, int(k)) == v && utf8.ValidString(v)
	}, &quick.Config{MaxCount: 1000}))
}
