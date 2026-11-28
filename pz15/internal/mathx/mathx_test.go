package mathx

import (
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"testing"
	"testing/quick"
)

func TestSum_Table(t *testing.T) {
	for _, c := range []struct {
		name       string
		a, b, want int
	}{{"positive", 2, 3, 5}, {"signed", 10, -5, 5}, {"zero", 0, 0, 0}, {"negative", -5, -7, -12}} {
		t.Run(c.name, func(t *testing.T) {
			if got := Sum(c.a, c.b); got != c.want {
				t.Fatalf("got %d want %d", got, c.want)
			}
		})
	}
}
func TestDivide_OkAndError(t *testing.T) {
	for _, c := range []struct{ a, b, w int }{{10, 2, 5}, {-7, 2, -3}, {0, 2, 0}, {-6, -3, 2}} {
		v, e := Divide(c.a, c.b)
		require.NoError(t, e)
		assert.Equal(t, c.w, v)
	}
	_, e := Divide(9, 0)
	require.ErrorIs(t, e, ErrZeroDivisor)
}
func TestMustDivide(t *testing.T) {
	assert.Equal(t, 3, MustDivide(6, 2))
	require.PanicsWithError(t, ErrZeroDivisor.Error(), func() { MustDivide(1, 0) })
}
func TestSumCommutative(t *testing.T) {
	require.NoError(t, quick.Check(func(a, b int) bool { return Sum(a, b) == Sum(b, a) }, &quick.Config{MaxCount: 1000}))
}

var result int

func BenchmarkSum(b *testing.B) {
	b.ReportAllocs()
	v := 0
	for i := 0; i < b.N; i++ {
		v = Sum(v, i&7)
	}
	result = v
}
