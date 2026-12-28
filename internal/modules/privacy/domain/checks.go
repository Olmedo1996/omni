package domain

import (
	"regexp"
	"strings"
)

var (
	// A run of digits with at most one space or dash between them.
	digitRunRE = regexp.MustCompile(`\d(?:[ -]?\d)*`)
	cuitRE     = regexp.MustCompile(`\d{2}-?\d{8}-?\d`)
	cbuRE      = regexp.MustCompile(`\d{22}`)
	cpfRE      = regexp.MustCompile(`\d{3}\.?\d{3}\.?\d{3}-?\d{2}`)
	// A secret word, ':' or '=', and the value up to a space or a tag. The word is not part
	// of a longer word (a letter before it).
	secretRE = regexp.MustCompile(`(?i)(contrase(?:ñ|n)a|clave|password|passwd|pin|cvv|cvc|c(?:ó|o)digo de seguridad|token)\s*[:=]\s*([^\s<]+)`)
)

// findCards finds card numbers: 13 to 19 digits, groups split by one space or dash, a known
// brand's prefix and length, and Luhn. A run that is longer than a card is tried group by
// group, so «pedido 123 4509 9535 6623 3704» still finds the card.
func findCards(text string) []span {
	var out []span
	for _, m := range digitRunRE.FindAllStringIndex(text, -1) {
		// A number after '+' is a phone: its first group never starts a card.
		plus := m[0] > 0 && text[m[0]-1] == '+'
		run := text[m[0]:m[1]]
		best := cardsInRun(run, groupBounds(run), plus)
		for _, b := range best {
			out = append(out, span{start: m[0] + b[0], end: m[0] + b[1], repl: starDigits(run[b[0]:b[1]], 4)})
		}
	}
	return out
}

// groupBounds returns the [start, end) of each group of digits of run.
func groupBounds(run string) [][2]int {
	var out [][2]int
	start := 0
	for i := 0; i < len(run); i++ {
		if !isDigit(run[i]) {
			out = append(out, [2]int{start, i})
			start = i + 1
		}
	}
	return append(out, [2]int{start, len(run)})
}

// cardsInRun picks the card numbers made of whole groups of run, longest first, without
// overlapping.
func cardsInRun(run string, groups [][2]int, plus bool) [][2]int {
	type cand struct{ a, b, n int }
	var cands []cand
	for i := range groups {
		if i == 0 && plus {
			continue
		}
		for j := i; j < len(groups); j++ {
			a, b := groups[i][0], groups[j][1]
			d := digitsOf(run[a:b])
			if len(d) > 19 {
				break
			}
			if len(d) >= 13 && validCard(d) {
				cands = append(cands, cand{a, b, len(d)})
			}
		}
	}
	var picked [][2]int
	for len(cands) > 0 {
		bi := 0
		for i, c := range cands {
			if c.n > cands[bi].n {
				bi = i
			}
		}
		c := cands[bi]
		picked = append(picked, [2]int{c.a, c.b})
		rest := cands[:0]
		for _, o := range cands {
			if o.b <= c.a || o.a >= c.b {
				rest = append(rest, o)
			}
		}
		cands = rest
	}
	return picked
}

// validCard checks a brand's prefix and length, and Luhn.
func validCard(d []int) bool {
	n := len(d)
	p := func(k int) int {
		v := 0
		for i := 0; i < k && i < n; i++ {
			v = v*10 + d[i]
		}
		return v
	}
	brand := false
	switch {
	case d[0] == 4: // Visa
		brand = n == 13 || n == 16 || n == 19
	case p(2) == 34 || p(2) == 37: // American Express
		brand = n == 15
	case p(2) >= 51 && p(2) <= 55, p(4) >= 2221 && p(4) <= 2720: // Mastercard
		brand = n == 16
	case p(4) >= 3528 && p(4) <= 3589: // JCB
		brand = n >= 16
	case p(2) == 36 || p(2) == 38 || p(2) == 39 || (p(3) >= 300 && p(3) <= 305): // Diners
		brand = n >= 14
	case p(2) == 50 || (p(2) >= 56 && p(2) <= 69): // Maestro, Discover, Cabal, Naranja
		brand = true
	}
	return brand && luhn(d)
}

func luhn(d []int) bool {
	sum := 0
	double := false
	for i := len(d) - 1; i >= 0; i-- {
		v := d[i]
		if double {
			v *= 2
			if v > 9 {
				v -= 9
			}
		}
		sum += v
		double = !double
	}
	return sum%10 == 0
}

// findSecrets hides the value after a secret word; the word itself stays.
func findSecrets(text string) []span {
	var out []span
	for _, m := range secretRE.FindAllStringSubmatchIndex(text, -1) {
		if m[0] > 0 && isWordByte(text[m[0]-1]) {
			continue
		}
		if strings.Trim(text[m[4]:m[5]], "*") == "" {
			continue // already hidden
		}
		out = append(out, span{start: m[4], end: m[5], repl: SecretMask})
	}
	return out
}

func isWordByte(c byte) bool {
	return c == '_' || isDigit(c) || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c >= 0x80
}

// validCUIT checks a CUIT or CUIL: a known type and its check digit (mod 11).
func validCUIT(d []int) bool {
	switch d[0]*10 + d[1] {
	case 20, 23, 24, 27, 30, 33, 34:
	default:
		return false
	}
	w := []int{5, 4, 3, 2, 7, 6, 5, 4, 3, 2}
	sum := 0
	for i, x := range w {
		sum += d[i] * x
	}
	r := 11 - sum%11
	if r == 11 {
		r = 0
	}
	return r < 10 && r == d[10]
}

// validCBU checks the two check digits of a CBU or CVU.
func validCBU(d []int) bool {
	check := func(part []int, weights []int, digit int) bool {
		sum := 0
		for i, x := range part {
			sum += x * weights[i%len(weights)]
		}
		return (10-sum%10)%10 == digit
	}
	return check(d[0:7], []int{7, 1, 3, 9}, d[7]) && check(d[8:21], []int{3, 9, 7, 1}, d[21])
}

// validCPF checks the two check digits of a CPF; eleven equal digits are not one.
func validCPF(d []int) bool {
	same := true
	for _, x := range d[1:] {
		if x != d[0] {
			same = false
			break
		}
	}
	if same {
		return false
	}
	digit := func(n int) int {
		sum := 0
		for i := 0; i < n; i++ {
			sum += d[i] * (n + 1 - i)
		}
		r := sum * 10 % 11
		if r == 10 {
			r = 0
		}
		return r
	}
	return digit(9) == d[9] && digit(10) == d[10]
}
