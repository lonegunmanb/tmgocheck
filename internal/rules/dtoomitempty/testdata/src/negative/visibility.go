package negative

type cachedLabels map[string]string

type cachedItems []string

type EmbeddingResponse struct {
	cachedLabels `json:"cached_labels,omitempty"`
	cachedItems  `json:"cached_items,omitempty"`
}

type EchoCode uint8

type EchoCodeAlias = EchoCode

type ByteAlias = uint8

type RawBytesAlias = []byte

type BinaryResponse struct {
	Echoes      []EchoCode      `json:"echoes,omitempty"`
	EchoAliases []EchoCodeAlias `json:"echo_aliases,omitempty"`
	ByteAliases []ByteAlias     `json:"byte_aliases,omitempty"`
	RawAliases  RawBytesAlias   `json:"raw_aliases,omitempty"`
}
