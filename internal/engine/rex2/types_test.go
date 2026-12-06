package rex2

import (
	"math"
	"testing"
)

// TestPCMFloatRoundTripExact guards against asymmetric scaling between
// PCMToFloat32 and Float32ToPCM. A regression here silently drops LSBs on
// every REX2 re-encode (24-bit audio lost 1 LSB on ~50% of samples).
func TestPCMFloatRoundTripExact(t *testing.T) {
	bitDepths := []int{8, 16, 24}
	for _, depth := range bitDepths {
		_, minS, maxS := pcmScale(depth)
		check := func(s int32) {
			f := PCMToFloat32(s, depth)
			back := Float32ToPCM(f, depth)
			if back != s {
				t.Fatalf("bitDepth=%d: %d → %f → %d (want %d)", depth, s, f, back, s)
			}
		}
		check(int32(minS))
		check(int32(maxS))
		check(0)
		check(1)
		check(-1)
		check(int32(maxS) - 1)
		check(int32(minS) + 1)

		// Exhaustive for 8/16-bit; strided sweep for 24-bit to keep the test fast.
		step := int32(1)
		if depth == 24 {
			step = 4099 // prime stride to hit varied mantissas
		}
		for s := int32(minS); s <= int32(maxS); s += step {
			check(s)
		}
	}
}

func TestFloat32ToPCMClamps(t *testing.T) {
	cases := []struct {
		in    float32
		depth int
		want  int32
	}{
		{1.0, 8, 127},
		{-1.0, 8, -128},
		{1.5, 8, 127},
		{-1.5, 8, -128},
		{1.0, 16, 32767},
		{-1.0, 16, -32768},
		{2.0, 16, 32767},
		{-2.0, 16, -32768},
		{1.0, 24, 8388607},
		{-1.0, 24, -8388608},
		{0, 16, 0},
	}
	for _, c := range cases {
		if got := Float32ToPCM(c.in, c.depth); got != c.want {
			t.Errorf("Float32ToPCM(%v, %d) = %d, want %d", c.in, c.depth, got, c.want)
		}
	}
}

func TestFloat32ToPCMRejectsNaN(t *testing.T) {
	nan := float32(math.NaN())
	if got := Float32ToPCM(nan, 16); got != 0 {
		t.Fatalf("Float32ToPCM(NaN, 16) = %d, want 0", got)
	}
}

func TestPCMToFloat32Range(t *testing.T) {
	for _, depth := range []int{8, 16, 24} {
		_, minS, maxS := pcmScale(depth)
		if got := PCMToFloat32(int32(maxS), depth); got <= 0 || got >= 1.0+1e-6 {
			t.Errorf("depth=%d max → %f, want (0,1)", depth, got)
		}
		if got := PCMToFloat32(int32(minS), depth); got != -1.0 {
			t.Errorf("depth=%d min → %f, want -1", depth, got)
		}
	}
}
