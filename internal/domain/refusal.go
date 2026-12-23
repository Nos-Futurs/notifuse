package domain

import "errors"

var ErrExternalMessageMissing = errors.New("message history not found")

// DeliveryInput contains only public guidance about request or workspace settings.
type DeliveryInput string

func (e DeliveryInput) Error() string { return string(e) }

var ErrSessionExpired = errors.New("session expired")
var ErrMissingIdentity = errors.New("user not found")

// Only expose messages constructed from public resource names and states.
type Conflict string

func (e Conflict) Error() string { return string(e) }

type MissingResource string

func (e MissingResource) Error() string { return string(e) }

type InvalidInput struct{ Cause error }

func (e InvalidInput) Error() string { return e.Cause.Error() }
func (e InvalidInput) Unwrap() error { return e.Cause }

// RenderFailure identifies invalid email content separately from provider failures.
type RenderFailure string

func (e RenderFailure) Error() string { return string(e) }

type ManagedResource string

func (e ManagedResource) Error() string { return string(e) }
