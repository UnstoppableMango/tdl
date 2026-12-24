package shop

import "example.com/shop/money"

type Order struct {
	ID    string
	Total money.Amount
}
