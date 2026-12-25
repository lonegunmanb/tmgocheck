package dto

import (
	"io"
	"time"
)

type Response[T any] struct {
	Next T `json:"next,omitempty"`
	Zero T `json:"zero,omitempty,omitzero"`
	Dash T `json:"-"`
}

type Entry[T any] struct {
	At   T `json:"at,omitempty"`
	Zero T `json:"zero,omitempty,omitzero"`
	Dash T `json:"-"`
}

func Write[T any](w io.Writer, at T, entries ...Entry[T]) error {
	return nil
}

func Factory[T any](at T) func() Entry[T] {
	return func() Entry[T] { return Entry[T]{At: at} }
}

type State struct {
	UpdatedAt time.Time  `json:"updated_at,omitempty"`
	Safe      *time.Time `json:"safe,omitempty"`
}

type Request struct {
	Previous State `json:"previous"`
}

func Refresh[T any](request Request, patch T) State {
	return request.Previous
}

func RefreshControl[T any](patch T) State {
	return State{}
}

type Callback func() State

type Settings struct {
	Override Callback `json:"override"`
}

func Make[T any](settings Settings, patch T) Callback {
	return settings.Override
}

func MakeControl[T any](patch T) Callback {
	return func() State { return State{} }
}
