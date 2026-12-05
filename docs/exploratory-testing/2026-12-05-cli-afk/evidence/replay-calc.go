package fixture

func Add(a, b int) int {
	return a + b
}

func Classify(n int) string {
	if n < 0 {
		return "neg"
	}
	if n > 10 {
		return "big"
	}
	return "ok"
}

func Pay(price int, member bool) int {
	if member {
		return price * 9 / 10
	}
	return price
}

func Double(n int) int {
	return n * 2
}

func Triple(n int) int {
	return n * 3
}

func Unused(x int) int {
	return x * 100
}
