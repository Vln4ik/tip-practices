package work

import "testing"

func TestEquivalence(t *testing.T) {
	for n := 0; n <= 30; n++ {
		if Fib(n) != FibFast(n) {
			t.Fatal(n)
		}
	}
	if FibFast(38) != 39088169 {
		t.Fatal("F38")
	}
}

var sink int

func BenchmarkFib(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		sink = Fib(30)
	}
}
func BenchmarkFibFast(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		sink = FibFast(30)
	}
}
