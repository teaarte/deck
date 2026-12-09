// Package money is how deck tells a sum of money and what the calls of a model spent.
package money

import (
	"fmt"
	"math"
	"strconv"
)

// Dollars is a sum as the owner reads it: cents from a dollar up, else to a millionth.
func Dollars(f float64) string {
	if f >= 1 {
		return fmt.Sprintf("$%.2f", f)
	}
	return "$" + strconv.FormatFloat(math.Round(f*1e6)/1e6, 'f', -1, 64)
}

// Spent is what the calls of a model spent over a period: Unpriced are those deck knows no cost of.
type Spent struct {
	Model                   string
	Calls, Unpriced, Tokens int64
	CostUSD                 float64
	// Refused are the calls it refused for a limit, RefusedAt the last of them.
	Refused   int64
	RefusedAt string
}
