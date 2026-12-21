package main

import (
	"math"
	"strings"
	"testing"
)

func TestFrameStats(t *testing.T) {
	s := "Application,ProcessID,SwapChainAddress,MsBetweenPresents\n"
	for i := 0; i < 100; i++ {
		s += "cs2.exe,1,a,10\n"
	}
	s += "cs2.exe,1,a,40\ncs2.exe,1,b,1\nwrong.exe,1,c,1\ncs2.exe,1,a,NaN\n"
	v, e := frameStats(strings.NewReader(s), "cs2.exe")
	if e != nil || v.Frames != 101 || math.Abs(v.FPS-97.11538) > .01 || v.Low != 40 || v.P95 != 10 {
		t.Fatalf("%+v %v", v, e)
	}
}
func TestQosBounds(t *testing.T) {
	for _, v := range []string{"0", "101", "1; whoami", "-1"} {
		if _, e := qosScript("apply", "sync", v); e == nil {
			t.Fatal(v)
		}
	}
	s, e := qosScript("apply", "sync", "5")
	if e != nil || !strings.Contains(s, "5000000") || strings.Contains(s, "cs2.exe") {
		t.Fatal(s, e)
	}
	if _, e := qosScript("apply", "game", "5"); e == nil {
		t.Fatal("unexpected group")
	}
}

func TestFrameTailAndSlowFrames(t *testing.T) {
	s := "Application,ProcessID,SwapChainAddress,MsBetweenPresents\n" + strings.Repeat("cs2.exe,1,a,10\n", 97) + "cs2.exe,1,a,50\ncs2.exe,1,a,80\ncs2.exe,1,a,100\n"
	v, e := frameStats(strings.NewReader(s), "cs2.exe")
	if e != nil || v.Frames != 100 || v.P95 != 10 || v.P99 != 80 || v.SlowFrames != 2 || v.SlowPercent != 2 {
		t.Fatal(v, e)
	}
}
