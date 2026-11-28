package mathx

import "errors"

var ErrZeroDivisor = errors.New("divide by zero")

func Sum(a, b int) int { return a + b }
func Divide(a, b int) (int, error) {
	if b == 0 {
		return 0, ErrZeroDivisor
	}
	return a / b, nil
}

// MustDivide is intended for callers whose divisor is known to be nonzero.
func MustDivide(a, b int) int {
	v, err := Divide(a, b)
	if err != nil {
		panic(err)
	}
	return v
}
