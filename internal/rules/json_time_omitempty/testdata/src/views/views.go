package views

type Current[T any] = struct {
	At    T      `json:"at,omitempty"`
	Label string `json:"label"`
}

type Archived[T any] = struct {
	At     T      `json:"at,omitempty"`
	Reason string `json:"reason"`
}

func Build[T any](at T) ([]Current[T], []Archived[T]) {
	return nil, nil
}
