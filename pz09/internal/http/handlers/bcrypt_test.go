package handlers

import (
	"fmt"
	"golang.org/x/crypto/bcrypt"
	"testing"
)

func TestIndependentSalts(t *testing.T) {
	pw := []byte("course-fixture")
	a, e := bcrypt.GenerateFromPassword(pw, bcrypt.MinCost)
	if e != nil {
		t.Fatal(e)
	}
	b, e := bcrypt.GenerateFromPassword(pw, bcrypt.MinCost)
	if e != nil || string(a) == string(b) || bcrypt.CompareHashAndPassword(a, pw) != nil || bcrypt.CompareHashAndPassword(b, pw) != nil {
		t.Fatal("salt or verification mismatch")
	}
}
func BenchmarkHashCost(b *testing.B) {
	for _, cost := range []int{10, 12, 14} {
		b.Run(fmt.Sprintf("cost%d", cost), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				if _, e := bcrypt.GenerateFromPassword([]byte("benchmark-fixture"), cost); e != nil {
					b.Fatal(e)
				}
			}
		})
	}
}
