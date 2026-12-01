package reactcompiler

// This file is Utils/Stack.ts.

// Stack is an immutable stack: push and pop return a new stack and leave
// the receiver unchanged. The empty stack is nil.
type Stack[T comparable] struct {
	value T
	next  *Stack[T]
}

// EmptyStack returns the empty stack.
func EmptyStack[T comparable]() *Stack[T] {
	return nil
}

// CreateStack returns a stack holding value.
func CreateStack[T comparable](value T) *Stack[T] {
	return &Stack[T]{value: value}
}

func (s *Stack[T]) Push(value T) *Stack[T] {
	return &Stack[T]{value: value, next: s}
}

// Pop returns the stack without its top; the empty stack pops to itself.
func (s *Stack[T]) Pop() *Stack[T] {
	if s == nil {
		return nil
	}
	return s.next
}

// Find reports whether fn holds for a value, from the top down.
func (s *Stack[T]) Find(fn func(T) bool) bool {
	for n := s; n != nil; n = n.next {
		if fn(n.value) {
			return true
		}
	}
	return false
}

func (s *Stack[T]) Contains(value T) bool {
	return s.Find(func(v T) bool { return v == value })
}

// Each calls fn for each value from the top down.
func (s *Stack[T]) Each(fn func(T)) {
	for n := s; n != nil; n = n.next {
		fn(n.value)
	}
}

// Value is the top value; ok is false for the empty stack (null).
func (s *Stack[T]) Value() (value T, ok bool) {
	if s == nil {
		return value, false
	}
	return s.value, true
}

func (s *Stack[T]) Print(fn func(T) string) string {
	out := ""
	s.Each(func(v T) { out += fn(v) })
	return out
}
