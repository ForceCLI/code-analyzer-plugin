package linter

import "testing"

type memoKeyA struct{}
type memoKeyB struct{}

func TestMemo_computes_each_key_once_per_file(t *testing.T) {
	s := &SourceCode{}
	calls := 0
	compute := func() any {
		calls++
		return calls
	}
	if got := s.Memo(memoKeyA{}, compute); got != 1 {
		t.Errorf("first Memo = %v, want 1", got)
	}
	if got := s.Memo(memoKeyA{}, compute); got != 1 {
		t.Errorf("second Memo = %v, want the stored 1", got)
	}
	if got := s.Memo(memoKeyB{}, compute); got != 2 {
		t.Errorf("Memo of another key = %v, want 2", got)
	}
	if calls != 2 {
		t.Errorf("compute ran %d times, want 2", calls)
	}
	if got := (&SourceCode{}).Memo(memoKeyA{}, compute); got != 3 {
		t.Errorf("Memo of another file = %v, want 3", got)
	}
}

func TestMemo_compute_may_call_Memo(t *testing.T) {
	s := &SourceCode{}
	got := s.Memo(memoKeyA{}, func() any {
		return s.Memo(memoKeyB{}, func() any { return "inner" }).(string) + " outer"
	})
	if got != "inner outer" {
		t.Errorf("Memo = %v, want %q", got, "inner outer")
	}
}
