package positive

type ColorCode uint8

func (c ColorCode) MarshalText() ([]byte, error) {
	return []byte("color"), nil
}

type ColorCodeAlias = ColorCode

type StateCode uint8

func (s *StateCode) MarshalJSON() ([]byte, error) {
	return []byte(`"state"`), nil
}

type PaletteResponse struct {
	Colors []ColorCode      `json:"colors,omitempty"` // want "PaletteResponse.Colors .* must not use json .omitempty. on slice/map"
	States []StateCode      `json:"states,omitempty"` // want "PaletteResponse.States .* must not use json .omitempty. on slice/map"
	Alias  []ColorCodeAlias `json:"alias,omitempty"`  // want "PaletteResponse.Alias .* must not use json .omitempty. on slice/map"
}
