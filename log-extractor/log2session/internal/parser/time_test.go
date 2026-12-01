package parser

import (
	"testing"
	"time"
)

func TestParseGovloggerTimestamp(t *testing.T) {
	got, err := parseGovloggerTimestamp("1792588083.105064")
	if err != nil {
		t.Fatal(err)
	}

	want := time.Unix(1792588083, 105064000).UTC()
	if !got.Equal(want) {
		t.Fatalf("got %s want %s", got, want)
	}
}

func TestParseASN1TimeUTCTime(t *testing.T) {
	got, err := parseASN1Time("271021225959Z")
	if err != nil {
		t.Fatal(err)
	}

	want := time.Date(2027, 10, 21, 22, 59, 59, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("got %s want %s", got, want)
	}
}

func TestParseASN1TimeGeneralized(t *testing.T) {
	got, err := parseASN1Time("20271021225959Z")
	if err != nil {
		t.Fatal(err)
	}

	want := time.Date(2027, 10, 21, 22, 59, 59, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("got %s want %s", got, want)
	}
}
