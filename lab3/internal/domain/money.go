package domain

import "errors"

var ErrInvalidAmount = errors.New("amount must be positive")

type Money struct{ kopecks int64 }

func NewMoney(kopecks int64) (Money, error) {
	m := Money{kopecks: kopecks}
	if !m.IsPositive() {
		return Money{}, ErrInvalidAmount
	}
	return m, nil
}

func (m Money) Kopecks() int64 { return m.kopecks }

func (m Money) IsPositive() bool { return m.kopecks > 0 }

func (m Money) Exceeds(price Money) bool { return m.kopecks > price.kopecks }
