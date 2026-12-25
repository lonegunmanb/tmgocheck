package sourcea

type Item[T any] struct {
	At T `json:"at,omitempty"`
}
