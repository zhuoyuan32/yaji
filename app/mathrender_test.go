package main

import "testing"

func TestTeXReadsAsTheGuideWrites(t *testing.T) {
	cases := []struct{ tex, want string }{
		{`\phi = \frac{1 + \sqrt{5}}{2} \approx 1.618`, "ϕ = (1 + √5)/2 ≈ 1.618"},
		{`Beauty = \lim_{time \to \infty} \frac{inner\_beauty}{outer\_beauty} = constant`, "Beauty = lim(time → ∞) inner_beauty/outer_beauty = constant"},
		{`\sum_{n=1}^{\infty} \frac{element_n}{time^n} = eternal\_beauty`, "∑ₙ₌₁^(∞) elementₙ/timeⁿ = eternal_beauty"},
	}
	for _, c := range cases {
		if got := texToUnicode(c.tex); got != c.want {
			t.Fatalf("texToUnicode(%q)\n got %q\nwant %q", c.tex, got, c.want)
		}
	}
}
