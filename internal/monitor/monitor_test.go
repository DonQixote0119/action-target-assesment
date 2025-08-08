package monitor

import "testing"

func TestLoss(t *testing.T) {
    cases := []struct{ sent, recv int64; want float64 }{
        {0, 0, 0},
        {10, 10, 0},
        {10, 9, 10},
        {10, 0, 100},
    }
    for _, c := range cases {
        got := loss(c.sent, c.recv)
        if (got-c.want) > 0.0001 || (c.want-got) > 0.0001 {
            t.Fatalf("loss(%d,%d)=%f want %f", c.sent, c.recv, got, c.want)
        }
    }
}


