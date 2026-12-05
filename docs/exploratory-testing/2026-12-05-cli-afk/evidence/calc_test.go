package fixture

import "testing"

func TestAdd(t *testing.T) {
	if Add(2, 3) != 5 {
		t.Fatal("want 5")
	}
}

func TestClassify(t *testing.T) {
	if Classify(-1) != "neg" {
		t.Fatal("want neg")
	}
	if Classify(5) != "ok" {
		t.Fatal("want ok")
	}
	if Classify(20) != "big" {
		t.Fatal("want big")
	}
}

func TestPay(t *testing.T) {
	if Pay(100, true) != 90 {
		t.Fatal("want 90")
	}
	if Pay(100, false) != 100 {
		t.Fatal("want 100")
	}
}
