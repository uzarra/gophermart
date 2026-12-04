package model

import "errors"

// Ошибки бизнес-логики.
var (
	// ErrLoginTaken — логин уже занят другим пользователем.
	ErrLoginTaken = errors.New("login already taken")
	// ErrInvalidCredentials — неверная пара логин/пароль.
	ErrInvalidCredentials = errors.New("invalid login or password")
	// ErrInvalidOrderNumber — номер заказа не прошёл проверку (алгоритм Луна).
	ErrInvalidOrderNumber = errors.New("invalid order number")
	// ErrOrderAlreadyUploaded — заказ уже загружен этим же пользователем.
	ErrOrderAlreadyUploaded = errors.New("order already uploaded by this user")
	// ErrOrderOwnedByAnotherUser — заказ уже загружен другим пользователем.
	ErrOrderOwnedByAnotherUser = errors.New("order already uploaded by another user")
	// ErrInsufficientFunds — на счёте недостаточно баллов для списания.
	ErrInsufficientFunds = errors.New("insufficient funds")
	// ErrWithdrawalExists — списание в счёт этого заказа уже было.
	ErrWithdrawalExists = errors.New("withdrawal for this order already exists")
)
