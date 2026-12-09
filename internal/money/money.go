// Package money is how deck tells a sum of money and what the calls of a model spent.
package money

import (
	"fmt"
	"strconv"
)

// Dollars is a sum as the owner reads it, by the rule of the client's money: cents from a cent up, two digits of its
// own below a cent.
func Dollars(f float64) string {
	if f <= 0 || f >= 0.01 {
		return fmt.Sprintf("$%.2f", f)
	}
	r, _ := strconv.ParseFloat(strconv.FormatFloat(f, 'g', 2, 64), 64)
	return "$" + strconv.FormatFloat(r, 'f', -1, 64)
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
