package jsvalue

import (
	"slices"
	"testing"
)

func TestOwnKeys_puts_array_indices_first_in_numeric_order(t *testing.T) {
	got := OwnKeys([]string{"b", "10", "2", "a", "01", "4294967295", "4294967294", "-1"})
	want := []string{"2", "10", "4294967294", "b", "a", "01", "4294967295", "-1"}
	if !slices.Equal(got, want) {
		t.Errorf("keys %v, want %v", got, want)
	}
}

func TestObject_Set_keeps_the_position_of_an_existing_key(t *testing.T) {
	o := Object{{Key: "a", Value: 1}, {Key: "b", Value: 2}}
	o.Set("a", 3)
	o.Set("c", 4)
	if !slices.Equal(o.Keys(), []string{"a", "b", "c"}) {
		t.Errorf("keys %v", o.Keys())
	}
	if v, _ := o.Get("a"); v != 3 {
		t.Errorf("a = %v", v)
	}
}
