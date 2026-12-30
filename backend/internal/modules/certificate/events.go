package certificate

import (
	"time"

	"github.com/google/uuid"
)

// Names of the events published by this module.
const (
	EventTemplateUpdated       = "certificate.template_updated"
	EventCertificateIssued     = "certificate.issued"
	EventCertificateRevoked    = "certificate.revoked"
	EventCertificateReinstated = "certificate.reinstated"
)

// TemplateUpdated is published after a template or its background was changed.
type TemplateUpdated struct {
	CourseID   uuid.UUID
	ActorID    uuid.UUID
	OccurredAt time.Time
}

// EventName implements eventbus.Event.
func (TemplateUpdated) EventName() string { return EventTemplateUpdated }

// CertificateIssued is published once per certificate, when it is created.
type CertificateIssued struct {
	CertificateID uuid.UUID
	CourseID      uuid.UUID
	UserID        uuid.UUID
	RecipientName string
	Code          string
	CourseTitle   string
	// ActorID is nil when completing the course issued the certificate.
	ActorID    *uuid.UUID
	OccurredAt time.Time
}

// EventName implements eventbus.Event.
func (CertificateIssued) EventName() string { return EventCertificateIssued }

// CertificateRevoked is published after a certificate was revoked.
type CertificateRevoked struct {
	CertificateID uuid.UUID
	CourseID      uuid.UUID
	UserID        uuid.UUID
	RecipientName string
	Code          string
	CourseTitle   string
	ActorID       uuid.UUID
	Reason        string
	OccurredAt    time.Time
}

// EventName implements eventbus.Event.
func (CertificateRevoked) EventName() string { return EventCertificateRevoked }

// CertificateReinstated is published after a revoked certificate became valid again.
type CertificateReinstated struct {
	CertificateID uuid.UUID
	CourseID      uuid.UUID
	UserID        uuid.UUID
	RecipientName string
	Code          string
	CourseTitle   string
	ActorID       uuid.UUID
	OccurredAt    time.Time
}

// EventName implements eventbus.Event.
func (CertificateReinstated) EventName() string { return EventCertificateReinstated }
