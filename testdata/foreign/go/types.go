package shop

type Order struct {
	ID    string
	Lines []Line
}

type Line struct {
	SKU      string
	Quantity int32
}
