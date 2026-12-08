package model

import "errors"

var ErrNotFound = errors.New("record not found")
var ErrTrackingDisabled = errors.New("project tracking is disabled")
var ErrInvalidProjectCredential = errors.New("invalid or disabled project credential")
var ErrAdminAlreadyInitialized = errors.New("an administrator is already configured")
