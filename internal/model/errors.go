package model

import "errors"

var (
	ErrLoginTaken              = errors.New("login already taken")
	ErrInvalidCredentials      = errors.New("invalid login or password")
	ErrInvalidOrderNumber      = errors.New("invalid order number")
	ErrOrderAlreadyUploaded    = errors.New("order already uploaded by this user")
	ErrOrderOwnedByAnotherUser = errors.New("order already uploaded by another user")
	ErrInsufficientFunds       = errors.New("insufficient funds")
	ErrWithdrawalExists        = errors.New("withdrawal for this order already exists")
)
