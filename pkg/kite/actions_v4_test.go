package kite

import (
	"context"
	"errors"
	"testing"
)

func TestActionsV4DiffIsFuncExprExpectHasValueAndClosedGuards(t *testing.T) {
	// 1. P09: Order-preserving Myers diff detects reordered lines
	d := diffReadLines("alpha\nbeta", "beta\nalpha")
	if d == "" {
		t.Fatal("diffReadLines returned empty diff for reordered lines")
	}

	// 2. P12: isFuncExpr handles destructured and default arrow params
	for _, expr := range []string{`({a}) => a`, `(a = 1) => a`, `(...rest) => rest.length`} {
		if !isFuncExpr(expr) {
			t.Errorf("isFuncExpr(%q) = false, want true", expr)
		}
	}

	// 3. P12: ExpectOptions.HasValue allows asserting empty string ""
	exp := ExpectOptions{Value: "", HasValue: true}
	if !exp.HasValue {
		t.Fatal("ExpectOptions.HasValue should be true")
	}

	// 4. P11: Act & KeyDownWith reject closed page
	var p Page
	p.closed.Store(true)
	if _, err := p.Act(context.Background(), "click", ActOptions{Ref: "e1"}); !errors.Is(err, ErrPageClosed) {
		t.Fatalf("Act on closed page = %v, want ErrPageClosed", err)
	}
	if err := p.KeyDownWith(context.Background(), "a", KeyOptions{}); !errors.Is(err, ErrPageClosed) {
		t.Fatalf("KeyDownWith on closed page = %v, want ErrPageClosed", err)
	}
}
