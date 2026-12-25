package sourceb

type Item[T any] struct {
	At T `json:"at,omitempty"`
}
